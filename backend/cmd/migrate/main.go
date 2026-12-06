package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	_ "github.com/lib/pq"

	"github.com/rpicx-open/backend/internal/envload"
)

func main() {
	// Auto-load .env (and .env.dev override) before reading DATABASE_URL.
	envload.LoadDotEnv(".env", ".env.dev")

	if len(os.Args) != 2 || (os.Args[1] != "up" && os.Args[1] != "down") {
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/migrate [up|down]")
		os.Exit(2)
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		os.Exit(2)
	}

	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		fail(err)
	}
	defer db.Close()

	ctx := context.Background()
	if err := db.PingContext(ctx); err != nil {
		fail(err)
	}

	if err := ensureVersionTable(ctx, db); err != nil {
		fail(err)
	}

	root, err := migrationRoot()
	if err != nil {
		fail(err)
	}
	migrations, err := loadMigrations(root)
	if err != nil {
		fail(err)
	}

	switch os.Args[1] {
	case "up":
		err = migrateUp(ctx, db, migrations)
	case "down":
		err = migrateDown(ctx, db, migrations)
	}
	if err != nil {
		fail(err)
	}
}

func ensureVersionTable(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version BIGINT PRIMARY KEY,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`)
	return err
}

type migration struct {
	version int64
	up      string
	down    string
}

func loadMigrations(root string) ([]migration, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	migrations := make([]migration, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") || strings.HasSuffix(entry.Name(), ".down.sql") {
			continue
		}
		parts := strings.SplitN(entry.Name(), "_", 2)
		if len(parts) != 2 {
			continue
		}
		version, err := strconv.ParseInt(parts[0], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid migration filename %q: %w", entry.Name(), err)
		}
		up, err := os.ReadFile(filepath.Join(root, entry.Name()))
		if err != nil {
			return nil, err
		}
		downPath := filepath.Join(root, strings.TrimSuffix(entry.Name(), ".sql")+".down.sql")
		down, err := os.ReadFile(downPath)
		if err != nil {
			return nil, fmt.Errorf("missing down migration for %q: %w", entry.Name(), err)
		}
		migrations = append(migrations, migration{version: version, up: string(up), down: string(down)})
	}
	sort.Slice(migrations, func(i, j int) bool { return migrations[i].version < migrations[j].version })
	return migrations, nil
}

func migrateUp(ctx context.Context, db *sql.DB, migrations []migration) error {
	for _, migration := range migrations {
		var exists bool
		if err := db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)", migration.version).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, migration.up); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("apply migration %d: %w", migration.version, err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations(version) VALUES ($1)", migration.version); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func migrateDown(ctx context.Context, db *sql.DB, migrations []migration) error {
	var version int64
	err := db.QueryRowContext(ctx, "SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1").Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var current migration
	for _, migration := range migrations {
		if migration.version == version {
			current = migration
			break
		}
	}
	if current.version == 0 {
		return fmt.Errorf("migration %d is not present on disk", version)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, current.down); err != nil {
		_ = tx.Rollback()
		return fmt.Errorf("rollback migration %d: %w", version, err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM schema_migrations WHERE version = $1", version); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func migrationRoot() (string, error) {
	if root := os.Getenv("MIGRATIONS_DIR"); root != "" {
		return root, nil
	}
	return filepath.Abs(filepath.Join("..", "migrations"))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
