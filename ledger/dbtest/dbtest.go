package dbtest

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/pressly/goose/v3"

	"ledger/cache"
	"ledger/db"
	"ledger/internal/repository/pg"
	"ledger/internal/service"
	"ledger/migrations"
)

const defaultURL = "postgres://postgres:postgres@localhost:5432/cashapp_test?sslmode=disable"

var (
	once     sync.Once
	setupErr error
	testDB   *sql.DB
)

func Setup(t testing.TB) *sql.DB {
	t.Helper()
	return setup(t, false)
}

func setup(t testing.TB, required bool) *sql.DB {
	t.Helper()

	once.Do(func() { setupErr = connect() })
	if setupErr != nil {
		if required || os.Getenv("TEST_STRICT") == "1" || os.Getenv("TEST_DATABASE_URL") != "" {
			t.Fatal(setupErr)
		}
		t.Skipf("test database is not available: %v", setupErr)
	}
	return testDB
}

func NewService(t testing.TB, c service.Cache) service.Service {
	t.Helper()
	// Cache integration tests must never skip when PostgreSQL is unavailable.
	repo := pg.New(setup(t, c != nil))
	Reset(t, nil)
	t.Cleanup(func() { Reset(t, nil) })
	return service.New(repo, repo, c)
}

func Reset(t testing.TB, client *cache.Store) {
	t.Helper()
	if _, err := Setup(t).ExecContext(context.Background(), "TRUNCATE expenses, budgets, ledger_versions RESTART IDENTITY"); err != nil {
		t.Fatal(err)
	}
	if client != nil {
		ctx := context.Background()
		if err := client.FlushDB(ctx).Err(); err != nil {
			t.Fatal(err)
		}
	}
}

func SetupCache(t testing.TB) *cache.Store {
	t.Helper()

	cfg := cache.Config{Addr: os.Getenv("TEST_REDIS_ADDR"), Password: os.Getenv("TEST_REDIS_PASSWORD"), DB: 15}
	if cfg.Addr == "" {
		cfg.Addr = "localhost:6379"
	}
	if v := os.Getenv("TEST_REDIS_DB"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			t.Fatalf("invalid TEST_REDIS_DB %q", v)
		}
		if n != 14 && n != 15 {
			t.Fatal("use dedicated test Redis DB 14 or 15")
		}
		cfg.DB = n
	}

	client, err := cache.Connect(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Redis integration tests require a dedicated Redis: %v", err)
	}
	if err := client.FlushDB(context.Background()).Err(); err != nil {
		t.Fatalf("flush test redis: %v", err)
	}

	t.Cleanup(func() {
		client.FlushDB(context.Background())
		client.Close()
	})
	return client
}

func DSN() string {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = defaultURL
	}
	return dsn
}

func connect() error {
	dsn := DSN()
	if err := ensureDatabase(dsn); err != nil {
		return err
	}

	conn, err := db.Connect(context.Background(), dsn)
	if err != nil {
		return err
	}

	var name string
	if err := conn.QueryRow("SELECT current_database()").Scan(&name); err != nil || !(strings.HasSuffix(name, "_test") || strings.HasSuffix(name, "_test_race")) {
		conn.Close()
		return fmt.Errorf("unsafe test database")
	}
	goose.SetBaseFS(migrations.FS)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	if err := goose.UpContext(context.Background(), conn, "."); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	testDB = conn
	return nil
}

func ensureDatabase(dsn string) error {
	u, err := url.Parse(dsn)
	if err != nil {
		return fmt.Errorf("parse TEST_DATABASE_URL: %w", err)
	}
	name := strings.TrimPrefix(u.Path, "/")
	if !(strings.HasSuffix(name, "_test") || strings.HasSuffix(name, "_test_race")) || u.Query().Has("dbname") {
		return fmt.Errorf("use a dedicated database ending in _test or _test_race")
	}

	admin := *u
	admin.Path = "/postgres"
	conn, err := sql.Open("pgx", admin.String())
	if err != nil {
		return err
	}
	defer conn.Close()

	var exists bool
	if err := conn.QueryRowContext(context.Background(), `SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`, name).Scan(&exists); err != nil {
		return fmt.Errorf("check database %q: %w", name, err)
	}
	if exists {
		return nil
	}
	if _, err := conn.ExecContext(context.Background(), `CREATE DATABASE `+quoteIdent(name)); err != nil {
		return fmt.Errorf("create database %q: %w", name, err)
	}
	return nil
}

func quoteIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}
