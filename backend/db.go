package main

import (
	"database/sql"
	"embed"
	"errors"
	"log"
	"os"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/lib/pq"
)

// migrationsFS embeds all SQL migration files into the binary at compile time.
// No filesystem path resolution needed at runtime.
//
//go:embed migrations
var migrationsFS embed.FS

// initDB opens the Postgres connection, runs any pending migrations and
// returns the ready-to-use pool.
func initDB(dbURL string) *sql.DB {
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatal("Failed to open DB: ", err)
	}

	// Tune the connection pool for a low-memory environment (512 MB RAM).
	// Supabase Session pooler allows 15 connections per client by default;
	// keeping well below that avoids pool exhaustion and caps memory usage.
	db.SetMaxOpenConns(5)                  // at most 5 concurrent DB connections
	db.SetMaxIdleConns(2)                  // keep 2 warm; release the rest
	db.SetConnMaxLifetime(5 * time.Minute) // recycle connections every 5 min
	db.SetConnMaxIdleTime(2 * time.Minute) // close idle connections after 2 min

	if err = db.Ping(); err != nil {
		log.Fatal("Database unreachable: ", err)
	}

	driver, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		log.Fatal("Failed to create migration driver: ", err)
	}

	// iofs reads directly from the embedded FS — "migrations" is the directory
	// name inside the embed, matching the //go:embed directive above.
	src, err := iofs.New(migrationsFS, "migrations")
	if err != nil {
		log.Fatal("Failed to create migration source: ", err)
	}

	m, err := migrate.NewWithInstance("iofs", src, "postgres", driver)
	if err != nil {
		log.Fatal("Failed to initialise migrations: ", err)
	}
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		log.Fatal("Migration failed: ", err)
	}
	log.Println("✅ Database migrated and connected")
	return db
}

// mustEnv reads an environment variable and calls log.Fatalf if it is unset.
func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("required environment variable %q is not set", key)
	}
	return v
}

// PostgreSQL SQLSTATE codes the handlers react to.
const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

func hasPGCode(err error, code string) bool {
	var pe *pq.Error
	return errors.As(err, &pe) && string(pe.Code) == code
}

// isUniqueViolation reports whether err is a UNIQUE constraint violation.
func isUniqueViolation(err error) bool { return hasPGCode(err, pgUniqueViolation) }

// isForeignKeyViolation reports whether err is a FOREIGN KEY constraint violation.
func isForeignKeyViolation(err error) bool { return hasPGCode(err, pgForeignKeyViolation) }

// isNoRows reports whether a QueryRow found nothing.
func isNoRows(err error) bool { return errors.Is(err, sql.ErrNoRows) }
