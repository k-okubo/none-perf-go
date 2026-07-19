// Command dbsetup creates the target database if it doesn't exist yet, and
// (re)creates the users/follows tables and the index needed by the
// /simple and /joined query patterns.
package main

import (
	"context"
	"database/sql"
	"log"
	"strings"

	_ "github.com/go-sql-driver/mysql"

	"none-perf-go/internal/dbconfig"
)

// schemaStatements holds one statement per element: the mysql driver
// rejects multiple statements per Exec unless multiStatements is enabled.
var schemaStatements = []string{
	`DROP TABLE IF EXISTS follows`,
	`DROP TABLE IF EXISTS users`,

	`CREATE TABLE users (
	    id          BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
	    name        TEXT NOT NULL,
	    created_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	    updated_at  TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
	) ENGINE=InnoDB`,

	// FKs must be table-level constraints: MySQL silently ignores
	// column-level REFERENCES clauses. The followee FK reuses
	// idx_follows_followee_user_id; MySQL auto-creates an index for the
	// follower FK.
	`CREATE TABLE follows (
	    id                 BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
	    followee_user_id   BIGINT NOT NULL,
	    follower_user_id   BIGINT NOT NULL,
	    created_at         TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
	    updated_at         TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
	    INDEX idx_follows_followee_user_id (followee_user_id),
	    CONSTRAINT fk_follows_followee FOREIGN KEY (followee_user_id) REFERENCES users (id),
	    CONSTRAINT fk_follows_follower FOREIGN KEY (follower_user_id) REFERENCES users (id)
	) ENGINE=InnoDB`,
}

func main() {
	ctx := context.Background()
	cfg := dbconfig.FromEnv()

	if err := createDatabaseIfNotExists(ctx, cfg); err != nil {
		log.Fatalf("create database: %v", err)
	}

	db, err := sql.Open("mysql", cfg.DSN())
	if err != nil {
		log.Fatalf("open %s: %v", cfg.DBName, err)
	}
	defer db.Close()

	for _, stmt := range schemaStatements {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			log.Fatalf("create schema: %v (statement: %.40s...)", err, stmt)
		}
	}

	log.Printf("database %q ready: users, follows tables created", cfg.DBName)
}

func createDatabaseIfNotExists(ctx context.Context, cfg dbconfig.Config) error {
	admin, err := sql.Open("mysql", cfg.DSNNoDB())
	if err != nil {
		return err
	}
	defer admin.Close()

	// Database names can't be passed as bound parameters; quote the
	// identifier ourselves since it cannot be parameterized in DDL.
	quoted := "`" + strings.ReplaceAll(cfg.DBName, "`", "``") + "`"
	_, err = admin.ExecContext(ctx, "CREATE DATABASE IF NOT EXISTS "+quoted)
	return err
}
