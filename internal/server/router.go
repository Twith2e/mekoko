package server

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"mekoko/internal/config"
	"mekoko/internal/database"
	"mekoko/internal/middleware"
	"mekoko/internal/modules/auth"
	"mekoko/internal/modules/cart"
	"mekoko/internal/modules/order"
	"mekoko/internal/modules/payment"
	"mekoko/internal/modules/product"
	"mekoko/internal/modules/report"
	"mekoko/internal/modules/user"
	"mekoko/internal/modules/waitlist"
	"mekoko/internal/orderemail"
	"mekoko/internal/outbox"
	"mekoko/internal/providers/email"
	paystackProvider "mekoko/internal/providers/payment"
	tokenGenerator "mekoko/internal/providers/tokens"
	"mekoko/internal/providers/upload"
	"net/http"
	"strings"
	"time"

	_ "mekoko/docs"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func NewRouter(ctx context.Context, cfg config.Config) (*gin.Engine, error) {
	db, err := connectPostgresWithRetries(cfg.DBUrl, 5, time.Second)
	if err != nil {
		return nil, err
	}
	r := gin.New()

	// c.ClientIP() feeds the rate limiter. Behind a proxy, name the header the
	// platform sets to the real client IP (and that clients cannot set
	// themselves). Otherwise gin falls back to X-Forwarded-For, which a
	// client can forge to dodge the limits.
	if cfg.ClientIPHeader != "" {
		r.TrustedPlatform = cfg.ClientIPHeader
	}

	r.Use(requestBodyLimit())
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{cfg.AllowedOrigin},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization", "Cookie"},
		AllowCredentials: true,
	}))
	r.Use(middleware.RequestContextLogger())
	r.Use(gin.Recovery())

	r.HEAD("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	// Swagger UI at /swagger/index.html, off in production so the full API
	// surface (admin endpoints included) is not published there. Regenerate
	// the docs package with the swag command in internal/response/docs.go.
	if !stringToBool(cfg.IsProd) {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	api := r.Group("/api")
	apiV1 := api.Group("/v1")

	generator := tokenGenerator.NewJWT(cfg.AccessSecret, cfg.RefreshSecret)

	isProd := cfg.IsProd

	// resend := email.NewResend(cfg.ResendApiKey)
	brevo := email.NewBrevo(cfg.BrevoApiKey)
	cloudinary, err := upload.NewCloudinary(cfg.CloudinaryApiKey, cfg.CloudinaryApiSecret, cfg.CloudinaryCloudName)
	if err != nil {
		log.Printf("failed to create cloudinary: %v", err)
		return nil, fmt.Errorf("failed to create cloudinary: %w", err)
	}

	// Per-IP limits. Each limiter keeps its own counts.
	authLimiter := middleware.RateLimit(10, time.Minute)
	checkoutLimiter := middleware.RateLimit(20, time.Minute)
	paymentLimiter := middleware.RateLimit(30, time.Minute)

	// Emails are queued in the database and sent by this worker, which
	// retries failures with exponential backoff.
	if cfg.EmailSender == "" {
		log.Printf("warning: EMAIL_SENDER is not set; emails will fail to send")
	}
	emailWorker := outbox.NewWorker(db, brevo)
	go emailWorker.Run(ctx)
	orderMailer := orderemail.New(cfg.EmailSender, cfg.AppName, emailWorker)

	authRepository := auth.NewRepository(db)
	authGuard := middleware.AuthGuard(generator, authRepository)
	adminGuard := middleware.AdminGuard()
	authService := auth.NewService(authRepository, db, generator, cfg.EmailSender, emailWorker, cfg.MekokoClientBaseURL, cfg.AppName)
	authHandler := auth.NewHandler(authService, stringToBool(isProd))
	adminHandler := auth.NewAdminHandler(authService, stringToBool(isProd))
	auth.RegisterRoutes(apiV1, authGuard, adminGuard, authLimiter, authHandler, adminHandler)

	userRepository := user.NewRepository(db)
	userService := user.NewService(userRepository)
	userHandler := user.NewHandler(userService)
	user.RegisterRoutes(apiV1, authGuard, userHandler)

	productRepository := product.NewRepository(db)
	productService := product.NewService(productRepository, db)
	productHandler := product.NewHandler(productService)
	adminProductHandler := product.NewAdminHandler(productService, cloudinary)
	product.RegisterRoutes(apiV1, authGuard, adminGuard, productHandler, adminProductHandler)

	cartRepository := cart.NewRepository(db)
	cartService := cart.NewService(cartRepository, db, userService)
	cartHandler := cart.NewHandler(cartService)
	cart.RegisterRoutes(apiV1, authGuard, cartHandler)

	orderRepository := order.NewRepository(db)
	orderService := order.NewService(orderRepository, db, orderMailer)
	orderHandler := order.NewHandler(orderService)
	order.RegisterRoutes(apiV1, authGuard, checkoutLimiter, orderHandler)
	order.RegisterAdminRoutes(apiV1, authGuard, adminGuard, order.NewAdminHandler(orderService))
	go order.StartOrderExpiryJob(ctx, orderService)

	paystackClient := paystackProvider.NewPaystack(cfg.PaystackSecretKey, cfg.PaystackBaseURL)
	paymentRepository := payment.NewRepository(db)
	paymentService := payment.NewService(paymentRepository, db, userService, orderService, paystackClient, cfg.MekokoClientBaseURL, orderMailer)
	paymentHandler := payment.NewHandler(paymentService)
	payment.RegisterRoutes(apiV1, authGuard, paymentLimiter, paymentHandler)
	payment.RegisterAdminRoutes(apiV1, authGuard, adminGuard, payment.NewAdminHandler(paymentService))
	go payment.StartReconciliationJob(ctx, paymentService)

	report.RegisterRoutes(apiV1, authGuard, adminGuard, report.NewHandler(report.NewService(report.NewRepository(db))))

	waitlistRepository := waitlist.NewRepository(db)
	waitlistService := waitlist.NewService(waitlistRepository, brevo, cfg.AppName, cfg.EmailSender)
	waitlistHandler := waitlist.NewHandler(waitlistService)
	waitlist.AddRoute(apiV1, authGuard, adminGuard, waitlistHandler)

	return r, nil
}

func connectPostgresWithRetries(dsn string, attempts int, baseDelay time.Duration) (*sql.DB, error) {
	if attempts <= 0 {
		attempts = 1
	}

	if baseDelay <= 0 {
		baseDelay = time.Second
	}

	var lastErr error

	for attempt := 1; attempt < attempts; attempt++ {
		db, err := database.NewPostgresDB(dsn)
		if err == nil {
			return db, nil
		}

		lastErr = err
		if attempt == attempts {
			break
		}

		delay := baseDelay * time.Duration(attempt)
		log.Printf("database connection attempt %d/%d failed: %v (retrying in %s)", attempt, attempts, err, delay)
		time.Sleep(delay)
	}

	return nil, fmt.Errorf("database connection failed after %d attempts: %w", attempts, lastErr)

}

const (
	defaultMaxBodyBytes = 1 << 20  // 1 MiB: every JSON endpoint
	uploadMaxBodyBytes  = 20 << 20 // 20 MiB: admin product writes, which take images
)

// adminProductsPath prefixes the admin product endpoints that take images.
// They sit behind the admin guard, so the larger limit is only open to admins.
const adminProductsPath = "/api/v1/admin/products/"

// requestBodyLimit caps request bodies. It is one middleware choosing the
// limit by path because http.MaxBytesReader limits can only be tightened,
// not loosened, by a later middleware.
func requestBodyLimit() gin.HandlerFunc {
	small := middleware.BodyLimit(defaultMaxBodyBytes)
	large := middleware.BodyLimit(uploadMaxBodyBytes)

	return func(c *gin.Context) {
		isWrite := c.Request.Method == http.MethodPost || c.Request.Method == http.MethodPatch
		if isWrite && strings.HasPrefix(c.Request.URL.Path, adminProductsPath) {
			large(c)
			return
		}
		small(c)
	}
}

func stringToBool(isProd string) bool {
	switch strings.ToLower(isProd) {
	case "false":
		return false
	case "true":
		return true
	default:
		return false
	}
}
