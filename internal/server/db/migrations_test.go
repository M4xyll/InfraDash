package db

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io/fs"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// scratchDB creates an empty database dropped at the end of the test (the
// authtest helper cannot be used here: it imports this package).
func scratchDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv("INFRADASH_TEST_DATABASE_URL")
	if base == "" {
		t.Skip("INFRADASH_TEST_DATABASE_URL not set: skipping database integration test")
	}
	ctx := context.Background()
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	name := "infradash_test_" + hex.EncodeToString(b)
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(base)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		cctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if conn, err := pgx.Connect(cctx, base); err == nil {
			_, _ = conn.Exec(cctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
			_ = conn.Close(cctx)
		}
	})
	return pool
}

// TestMigrationsDiscoveryScopingAndBackupTargets upgrades a database holding
// pre-existing data through migrations 8-9 and back.
func TestMigrationsDiscoveryScopingAndBackupTargets(t *testing.T) {
	pool := scratchDB(t)
	ctx := context.Background()
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, sub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.UpTo(ctx, 7); err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	ref := func(id string) string {
		t.Helper()
		var r string
		if err := pool.QueryRow(ctx, `SELECT external_ref FROM assets WHERE id = $1`, id).Scan(&r); err != nil {
			t.Fatal(err)
		}
		return r
	}
	var host, ctr, vm string
	if err := pool.QueryRow(ctx, `INSERT INTO assets (kind, name) VALUES ('server', 'h') RETURNING id`).Scan(&host); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO assets (kind, name, parent_id, source, external_ref)
		VALUES ('container', 'c', $1, 'agent', 'docker:abc') RETURNING id`, host).Scan(&ctr); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO assets (kind, name, parent_id, source, external_ref)
		VALUES ('vm', 'v', $1, 'proxmox', 'pve:lab:qemu:1') RETURNING id`, host).Scan(&vm); err != nil {
		t.Fatal(err)
	}

	if _, err := provider.UpTo(ctx, 9); err != nil {
		t.Fatal(err)
	}
	if got, want := ref(ctr), "agent:"+host+":docker:abc"; got != want {
		t.Fatalf("container ref = %q, want %q", got, want)
	}
	if ref(vm) != "pve:lab:qemu:1" {
		t.Fatal("guest reference rewritten")
	}
	exec(`UPDATE assets SET absent_since = now() WHERE id = $1`, vm)
	exec(`INSERT INTO backup_targets (name, type, asset_id, capacity_source, mountpoint, total_bytes)
		VALUES ('t', 'server', $1, 'agent', '/b', 7)`, host)
	exec(`DELETE FROM assets WHERE id = $1`, host)
	var source string
	if err := pool.QueryRow(ctx, `SELECT capacity_source FROM backup_targets`).Scan(&source); err != nil || source != "manual" {
		t.Fatalf("backup target after its server's deletion: %q %v", source, err)
	}

	// Down again: container references go back to the global form.
	if err := pool.QueryRow(ctx, `INSERT INTO assets (kind, name) VALUES ('server', 'h2') RETURNING id`).Scan(&host); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO assets (kind, name, parent_id, source, external_ref)
		VALUES ('container', 'c', $1, 'agent', $2) RETURNING id`, host, "agent:"+host+":docker:def").Scan(&ctr); err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 7); err != nil {
		t.Fatal(err)
	}
	if ref(ctr) != "docker:def" {
		t.Fatalf("container ref after down = %q", ref(ctr))
	}
}
