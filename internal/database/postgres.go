package database

import (
	"context"
	"database/sql"
	"net/url"
	"strings"
	"time"

	_ "github.com/lib/pq"
)

// withBinaryParameters turns on lib/pq's binary_parameters option, which sends
// each query's parse, bind and execute messages together. Without it, behind a
// transaction-mode pooler such as Neon's -pooler endpoint (PgBouncer), the
// steps can reach different server connections and fail at random with
// "bind message supplies N parameters, but prepared statement requires M".
func withBinaryParameters(connStr string) string {
	if strings.Contains(connStr, "binary_parameters=") {
		return connStr
	}
	if u, err := url.Parse(connStr); err == nil && (u.Scheme == "postgres" || u.Scheme == "postgresql") {
		q := u.Query()
		q.Set("binary_parameters", "yes")
		u.RawQuery = q.Encode()
		return u.String()
	}
	// key=value form.
	return connStr + " binary_parameters=yes"
}

func NewPostgresDB(connStr string) (*sql.DB, error) {
	db, err := sql.Open("postgres", withBinaryParameters(connStr))
	if err != nil {
		return nil, err
	}

	// Keep the pool well under the server's max_connections (often 97–100 on
	// small managed Postgres plans), leaving room for migrations, psql and a
	// second instance during deploys. Raise it only with the plan's limit.
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	db.SetConnMaxIdleTime(5 * time.Minute)
	db.SetConnMaxLifetime(30 * time.Minute)

	pingCtx, cancel := context.WithTimeout(context.Background(), time.Second*5)
	defer cancel()

	if err := db.PingContext(pingCtx); err != nil {
		return nil, err
	}

	return db, nil
}

func Migrate(db *sql.DB) error {
	return nil
}
