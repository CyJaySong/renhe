package rdb

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestMaskDSN(t *testing.T) {
	in := "postgres://user:secret@127.0.0.1:5432/db?sslmode=disable"
	out := maskDSN(in)
	if strings.Contains(out, "secret") {
		t.Fatalf("password leaked: %s", out)
	}
	if !strings.Contains(out, "user") || !strings.Contains(out, "127.0.0.1") {
		t.Fatalf("unexpected: %s", out)
	}
}

func TestSoftPing_Unreachable_DoesNotClose(t *testing.T) {
	// Open 通常成功；Ping 失败时连接仍可用（未 Close）
	db, err := sql.Open("pgx", "postgres://u:p@127.0.0.1:1/db?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	pingErr := softPing(ctx, db)
	if pingErr == nil {
		t.Fatal("expected ping error on unreachable port")
	}
	// 软失败：库对象仍在，可再次 Close（若已被关会返回 err）
	if err := db.PingContext(context.Background()); err == nil {
		// 极少数环境若 1 端口可达则跳过
		t.Skip("port 1 unexpectedly reachable")
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close after soft ping: %v", err)
	}
}

func TestOpenSqlDB_SoftPingKeepsInstance(t *testing.T) {
	// 替换告警，避免 rcfg 未初始化导致 Fatal
	var warned bool
	old := pingWarn
	pingWarn = func(ctx context.Context, logLabel, dsn string, pingErr error) {
		warned = true
	}
	defer func() { pingWarn = old }()

	db, err := openSqlDB(
		"postgres://u:p@127.0.0.1:1/db?sslmode=disable&connect_timeout=1",
		poolConfig{},
		"test/master",
		500*time.Millisecond,
	)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if db == nil {
		t.Fatal("db nil")
	}
	if !warned {
		t.Fatal("expected pingWarn on soft fail")
	}
	_ = db.Close()
}

func TestEnsureDefaultQueryExecMode(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		wantMode pgx.QueryExecMode
		wantSub  string
	}{
		{
			name:     "uri without query",
			in:       "postgres://u:p@127.0.0.1:5432/db",
			wantMode: pgx.QueryExecModeExec,
			wantSub:  "?default_query_exec_mode=exec",
		},
		{
			name:     "uri with existing query",
			in:       "postgres://u:p@127.0.0.1:5432/db?sslmode=disable&timezone=Asia/Shanghai",
			wantMode: pgx.QueryExecModeExec,
			wantSub:  "&default_query_exec_mode=exec",
		},
		{
			name:     "postgresql scheme",
			in:       "postgresql://u:p@127.0.0.1:5432/db?sslmode=disable",
			wantMode: pgx.QueryExecModeExec,
			wantSub:  "&default_query_exec_mode=exec",
		},
		{
			name:     "uri already specifies cache_statement",
			in:       "postgres://u:p@127.0.0.1:5432/db?default_query_exec_mode=cache_statement",
			wantMode: pgx.QueryExecModeCacheStatement,
		},
		{
			name:     "uri already specifies exec",
			in:       "postgres://u:p@127.0.0.1:5432/db?sslmode=disable&default_query_exec_mode=exec",
			wantMode: pgx.QueryExecModeExec,
		},
		{
			name:     "kv without mode",
			in:       "host=127.0.0.1 port=5432 user=postgres dbname=test sslmode=disable",
			wantMode: pgx.QueryExecModeExec,
			wantSub:  " default_query_exec_mode=exec",
		},
		{
			name:     "kv already specifies describe_exec",
			in:       "host=127.0.0.1 port=5432 user=postgres dbname=test default_query_exec_mode=describe_exec",
			wantMode: pgx.QueryExecModeDescribeExec,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ensureDefaultQueryExecMode(tc.in)
			if tc.wantSub != "" && !strings.Contains(got, tc.wantSub) {
				t.Fatalf("got %q, want substring %q", got, tc.wantSub)
			}
			// 幂等性验证：重复调用结果完全一致
			if got2 := ensureDefaultQueryExecMode(got); got2 != got {
				t.Fatalf("not idempotent: first=%q second=%q", got, got2)
			}
			cfg, err := pgx.ParseConfig(got)
			if err != nil {
				t.Fatalf("pgx.ParseConfig(%q) failed: %v", got, err)
			}
			if cfg.DefaultQueryExecMode != tc.wantMode {
				t.Fatalf("DefaultQueryExecMode=%v, want %v (dsn=%q)", cfg.DefaultQueryExecMode, tc.wantMode, got)
			}
		})
	}

	if got := ensureDefaultQueryExecMode(""); got != "" {
		t.Fatalf("empty dsn mutated to %q", got)
	}
}
