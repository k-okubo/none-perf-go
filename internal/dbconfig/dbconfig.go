// Package dbconfig builds MySQL connection settings from environment
// variables, shared by cmd/dbsetup, cmd/seed and cmd/server.
package dbconfig

import (
	"fmt"
	"os"
	"strconv"

	"github.com/go-sql-driver/mysql"
)

// Config holds the MySQL connection parameters.
type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string

	// MaxOpenConns bounds the database/sql connection pool used by
	// cmd/server (also used as MaxIdleConns, see cmd/server/main.go).
	MaxOpenConns int
}

// FromEnv reads connection settings from MYSQL_* environment variables,
// falling back to defaults that match the local dev MySQL instance
// (127.0.0.1:3306, root/password).
func FromEnv() Config {
	return Config{
		Host:         getenv("MYSQL_HOST", "127.0.0.1"),
		Port:         getenv("MYSQL_PORT", "3306"),
		User:         getenv("MYSQL_USER", "root"),
		Password:     getenv("MYSQL_PASSWORD", "password"),
		DBName:       getenv("MYSQL_DATABASE", "none_perf"),
		MaxOpenConns: getenvInt("DB_MAX_OPEN_CONNS", 20),
	}
}

// DSN returns a connection string for the configured database.
func (c Config) DSN() string {
	return c.dsnForDB(c.DBName)
}

// DSNNoDB returns a connection string identical to DSN except that it
// selects no default database. Used for the server-level session that
// creates the target database (MySQL has no maintenance database).
func (c Config) DSNNoDB() string {
	return c.dsnForDB("")
}

func (c Config) dsnForDB(dbname string) string {
	mc := mysql.NewConfig()
	mc.User = c.User
	mc.Passwd = c.Password
	mc.Net = "tcp"
	mc.Addr = fmt.Sprintf("%s:%s", c.Host, c.Port)
	mc.DBName = dbname
	return mc.FormatDSN()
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
