package auth

import (
	"log"
	appErr "mekoko/internal/errors"
	"mekoko/internal/middleware"
	"mekoko/internal/response"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
	isProd  bool
}

func NewHandler(service *Service, isProd bool) *Handler {
	return &Handler{service: service, isProd: isProd}
}

// Register handles POST /auth/register.
//
//	@Summary		Register a customer
//	@Description	Creates a customer account and logs it in. The refresh token is set as the mekoko_refresh_token cookie (HttpOnly, path /api/v1/auth).
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		RegistrationRequest	true	"New account"
//	@Success		200		{object}	response.SuccessResponse{data=auth.RegistrationResponse}
//	@Failure		400		{object}	response.ErrorResponse	"Invalid body"
//	@Failure		409		{object}	response.ErrorResponse	"Email already registered"
//	@Failure		422		{object}	response.ErrorResponse	"Password too short, too weak or confirmation does not match"
//	@Failure		429		{object}	response.ErrorResponse	"Rate limit exceeded"
//	@Failure		500		{object}	response.ErrorResponse
//	@Router			/auth/register [post]
func (h *Handler) Register(c *gin.Context) {
	var req RegistrationRequest
	if err := c.ShouldBind(&req); err != nil {
		mapped := response.MapError(appErr.ErrInvalidRequestBody)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	uat, err := h.service.Register(c.Request.Context(), req, UserRole)
	if err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	c.SetCookie(CookieName, uat.Tokens.RefreshToken, int(time.Until(uat.Tokens.ExpiresAt).Seconds()), "/api/v1/auth", "", h.isProd, true)

	dto := RegistrationResponse{
		ID:          uat.User.UUID,
		FirstName:   uat.User.FirstName,
		Email:       uat.User.Email,
		AccessToken: uat.Tokens.AccessToken,
	}

	c.JSON(http.StatusOK, response.APIResponse[RegistrationResponse]{
		Status:  "success",
		Message: "Registration was successful",
		Data:    &dto,
	})
}

// Login handles POST /auth/login.
//
//	@Summary		Log in
//	@Description	Returns an access token and sets the refresh token as the mekoko_refresh_token cookie (HttpOnly, path /api/v1/auth). Admins log in here or at /admin/auth/login; the role comes from the account.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		LoginRequest	true	"Credentials"
//	@Success		200		{object}	response.SuccessResponse{data=auth.LoginResponse}
//	@Failure		400		{object}	response.ErrorResponse	"Invalid body"
//	@Failure		401		{object}	response.ErrorResponse	"Wrong email or password"
//	@Failure		429		{object}	response.ErrorResponse	"Rate limit exceeded"
//	@Failure		500		{object}	response.ErrorResponse
//	@Router			/auth/login [post]
func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBind(&req); err != nil {
		mapped := response.MapError(appErr.ErrInvalidRequestBody)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	tokens, err := h.service.Login(c.Request.Context(), req)
	if err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	c.SetCookie(CookieName, tokens.RefreshToken, int(time.Until(tokens.ExpiresAt).Seconds()), "/api/v1/auth", "", h.isProd, true)

	c.JSON(http.StatusOK, response.APIResponse[LoginResponse]{
		Status:  "success",
		Message: "Logged in",
		Data: &LoginResponse{
			AccessToken: tokens.AccessToken,
		},
	})
}

// ChangePassword handles PATCH /auth/password/change.
//
//	@Summary	Change password
//	@Tags		Auth
//	@Accept		json
//	@Produce	json
//	@Param		body	body		PasswordChangeRequest	true	"Current and new password"
//	@Success	200		{object}	response.MessageResponse
//	@Failure	400		{object}	response.ErrorResponse	"Invalid body"
//	@Security	BearerAuth
//	@Failure	401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure	422	{object}	response.ErrorResponse	"New password too short, too weak or confirmation does not match"
//	@Failure	429	{object}	response.ErrorResponse	"Rate limit exceeded"
//	@Failure	500	{object}	response.ErrorResponse
//	@Router		/auth/password/change [patch]
func (h *Handler) ChangePassword(c *gin.Context) {
	pid := strings.TrimSpace(c.GetString(middleware.PublicIDContextKey))
	if pid == "" {
		mapped := response.MapError(appErr.ErrUnauthorized)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	var payload PasswordChangeRequest
	if err := c.ShouldBindJSON(&payload); err != nil {
		mapped := response.MapError(appErr.ErrInvalidRequestBody)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	if err := h.service.ChangePassword(c.Request.Context(), pid, payload); err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[any]{
		Status:  "success",
		Message: "Password change was successful",
	})
}

// ForgotPassword handles POST /auth/password/forgot.
//
//	@Summary		Request a password reset email
//	@Description	Sends a reset link if the email belongs to an account.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		ForgotPasswordRequest	true	"Account email"
//	@Success		200		{object}	response.MessageResponse
//	@Failure		400		{object}	response.ErrorResponse	"Invalid body"
//	@Failure		429		{object}	response.ErrorResponse	"Rate limit exceeded"
//	@Failure		500		{object}	response.ErrorResponse
//	@Router			/auth/password/forgot [post]
func (h *Handler) ForgotPassword(c *gin.Context) {
	var payload ForgotPasswordRequest
	if err := c.ShouldBindJSON(&payload); err != nil {
		mapped := response.MapError(appErr.ErrInvalidRequestBody)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	if err := h.service.ForgotPassword(c.Request.Context(), payload); err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[any]{
		Status:  "success",
		Message: "If that email exists, you'll receive a reset link",
	})
}

// ResetPassword handles PATCH /auth/password/reset.
//
//	@Summary		Reset password with a token
//	@Description	Uses the token from the reset email.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			body	body		ResetPasswordRequest	true	"Token and new password"
//	@Success		200		{object}	response.MessageResponse
//	@Failure		400		{object}	response.ErrorResponse	"Invalid body"
//	@Failure		401		{object}	response.ErrorResponse	"Invalid or expired token"
//	@Failure		422		{object}	response.ErrorResponse	"Password too short, too weak or confirmation does not match"
//	@Failure		429		{object}	response.ErrorResponse	"Rate limit exceeded"
//	@Failure		500		{object}	response.ErrorResponse
//	@Router			/auth/password/reset [patch]
func (h *Handler) ResetPassword(c *gin.Context) {
	var payload ResetPasswordRequest
	if err := c.ShouldBindJSON(&payload); err != nil {
		mapped := response.MapError(appErr.ErrInvalidRequestBody)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	if err := h.service.ResetPassword(c.Request.Context(), payload); err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[any]{
		Status:  "success",
		Message: "Password reset was successful",
	})
}

// RefreshAccessToken handles POST /auth/refresh.
//
//	@Summary		Refresh the access token
//	@Description	Reads the mekoko_refresh_token cookie (sent automatically by the browser; Swagger 2 cannot model cookie parameters). Rotates the refresh cookie and returns a new access token.
//	@Tags			Auth
//	@Produce		json
//	@Success		200	{object}	response.SuccessResponse{data=auth.LoginResponse}
//	@Failure		401	{object}	response.ErrorResponse	"Missing, invalid or expired session"
//	@Failure		429	{object}	response.ErrorResponse	"Rate limit exceeded"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/auth/refresh [post]
func (h *Handler) RefreshAccessToken(c *gin.Context) {
	cookie, err := (c.Request.Cookie(CookieName))
	if err != nil {
		log.Printf("refresh handler: %v", err)
		mapped := response.MapError(appErr.ErrInvalidSession)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	rToken := strings.TrimSpace(cookie.Value)
	if rToken == "" {
		log.Printf("refresh handler: empty refresh token")
		mapped := response.MapError(appErr.ErrInvalidSession)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	tokens, err := h.service.RefreshAccessToken(c.Request.Context(), rToken)
	if err != nil {
		log.Printf("refresh handler: %v", err)
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	c.SetCookie(CookieName, tokens.RefreshToken, int(time.Until(tokens.ExpiresAt).Seconds()), "/api/v1/auth", "", h.isProd, true)

	dto := LoginResponse{
		AccessToken: tokens.AccessToken,
	}

	c.JSON(http.StatusOK, response.APIResponse[LoginResponse]{
		Status:  "success",
		Message: "Access token refreshed successfully",
		Data:    &dto,
	})
}

// Logout handles POST /auth/logout.
//
//	@Summary		Log out
//	@Description	Ends the current session and clears the refresh cookie.
//	@Tags			Auth
//	@Produce		json
//	@Success		200	{object}	response.MessageResponse
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/auth/logout [post]
func (h *Handler) Logout(c *gin.Context) {
	pid := strings.TrimSpace(c.GetString(middleware.PublicIDContextKey))
	if pid == "" {
		mapped := response.MapError(appErr.ErrUnauthorized)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	sid := strings.TrimSpace(c.GetString(middleware.SessionIDContextKey))
	if sid == "" {
		mapped := response.MapError(appErr.ErrInvalidSession)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	if err := h.service.Logout(c.Request.Context(), sid); err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	c.SetCookie(CookieName, "", -1, "/api/v1/auth", "", h.isProd, true)

	c.JSON(http.StatusOK, response.APIResponse[any]{
		Status:  "success",
		Message: "Logged out",
	})
}
