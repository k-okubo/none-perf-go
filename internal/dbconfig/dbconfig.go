// Package dbconfig builds PostgreSQL connection settings from environment
// variables, shared by cmd/dbsetup, cmd/seed and cmd/server.
package dbconfig

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
)

// Config holds the PostgreSQL connection parameters.
type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
	SSLMode  string

	// MaxOpenConns bounds the database/sql connection pool used by
	// cmd/server (also used as MaxIdleConns, see cmd/server/main.go).
	MaxOpenConns int
}

// FromEnv reads connection settings from the standard libpq environment
// variable names, falling back to defaults that match the local dev
// PostgreSQL instance (127.0.0.1, postgres/postgres).
func FromEnv() Config {
	return Config{
		Host:         getenv("PGHOST", "127.0.0.1"),
		Port:         getenv("PGPORT", "5432"),
		User:         getenv("PGUSER", "postgres"),
		Password:     getenv("PGPASSWORD", "postgres"),
		DBName:       getenv("PGDATABASE", "none_perf"),
		SSLMode:      getenv("PGSSLMODE", "disable"),
		MaxOpenConns: getenvInt("DB_MAX_OPEN_CONNS", 20),
	}
}

// DSN returns a connection string for the configured database.
func (c Config) DSN() string {
	return c.dsnForDB(c.DBName)
}

// DSNWithDB returns a connection string identical to DSN except that it
// targets dbname instead of c.DBName. Used to reach the maintenance
// database (typically "postgres") to create/inspect the target database.
func (c Config) DSNWithDB(dbname string) string {
	return c.dsnForDB(dbname)
}

func (c Config) dsnForDB(dbname string) string {
	u := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.User, c.Password),
		Host:   fmt.Sprintf("%s:%s", c.Host, c.Port),
		Path:   "/" + dbname,
	}
	q := url.Values{}
	q.Set("sslmode", c.SSLMode)
	u.RawQuery = q.Encode()
	return u.String()
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getenvInt(key string, fallback int) int {
	v, err := strconv.Atoi(os.Getenv(key))
	if err != nil {
		return fallback
	}
	return v
}
