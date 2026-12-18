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

func assertPGXTimezone(t *testing.T, dsn, wantTZ string) {
	t.Helper()
	t.Setenv("PGTZ", "")
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("pgx.ParseConfig(%q) failed: %v", dsn, err)
	}
	var matchedKeys []string
	var gotVal string
	for k, v := range cfg.RuntimeParams {
		if strings.EqualFold(k, "timezone") {
			matchedKeys = append(matchedKeys, k)
			gotVal = v
		}
	}
	if wantTZ == "" {
		if len(matchedKeys) != 0 {
			t.Fatalf("expected no timezone param in %q, got keys=%v val=%q", dsn, matchedKeys, gotVal)
		}
		return
	}
	if len(matchedKeys) != 1 || matchedKeys[0] != "timezone" {
		t.Fatalf("expected single canonical key \"timezone\" in %q, got keys=%v", dsn, matchedKeys)
	}
	if gotVal != wantTZ {
		t.Fatalf("pgx RuntimeParams[timezone]=%q, want %q (dsn=%q)", gotVal, wantTZ, dsn)
	}
}

func TestExtractDSNTimezone(t *testing.T) {
	tests := []struct {
		name string
		dsn  string
		want string
	}{
		{
			name: "uri lowercase timezone",
			dsn:  "postgres://u:p@127.0.0.1:5432/db?sslmode=disable&timezone=Asia/Shanghai",
			want: "Asia/Shanghai",
		},
		{
			name: "uri mixed-case TimeZone",
			dsn:  "postgresql://u:p@127.0.0.1:5432/db?TimeZone=Asia%2FShanghai",
			want: "Asia/Shanghai",
		},
		{
			name: "uri offset timezone",
			dsn:  "postgres://u:p@127.0.0.1:5432/db?timezone=%2B08%3A00",
			want: "+08:00",
		},
		{
			name: "uri duplicate timezone last wins",
			dsn:  "postgres://u:p@127.0.0.1:5432/db?timezone=UTC&TimeZone=Asia/Shanghai",
			want: "Asia/Shanghai",
		},
		{
			name: "uri without timezone",
			dsn:  "postgres://u:p@127.0.0.1:5432/db?sslmode=disable",
			want: "",
		},
		{
			name: "kv unquoted timezone",
			dsn:  "host=127.0.0.1 port=5432 user=postgres dbname=test timezone=Asia/Shanghai",
			want: "Asia/Shanghai",
		},
		{
			name: "kv quoted mixed-case TimeZone",
			dsn:  "host=127.0.0.1 port=5432 TimeZone='Asia/Shanghai' sslmode=disable",
			want: "Asia/Shanghai",
		},
		{
			name: "empty dsn",
			dsn:  "",
			want: "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractDSNTimezone(tc.dsn); got != tc.want {
				t.Fatalf("extractDSNTimezone(%q) = %q, want %q", tc.dsn, got, tc.want)
			}
		})
	}
}

func TestApplyDSNTimezone(t *testing.T) {
	tests := []struct {
		name   string
		dsn    string
		tz     string
		wantTZ string
	}{
		{
			name:   "uri without query",
			dsn:    "postgres://u:p@127.0.0.1:5432/db",
			tz:     "Asia/Shanghai",
			wantTZ: "Asia/Shanghai",
		},
		{
			name:   "uri overrides existing mixed-case TimeZone",
			dsn:    "postgres://u:p@127.0.0.1:5432/db?sslmode=disable&TimeZone=UTC&timezone=America/New_York",
			tz:     "Asia/Shanghai",
			wantTZ: "Asia/Shanghai",
		},
		{
			name:   "uri offset timezone preserves plus sign",
			dsn:    "postgres://u:p@127.0.0.1:5432/db?sslmode=disable",
			tz:     "+08:00",
			wantTZ: "+08:00",
		},
		{
			name:   "kv adds timezone",
			dsn:    "host=127.0.0.1 port=5432 user=postgres dbname=test sslmode=disable",
			tz:     "Asia/Shanghai",
			wantTZ: "Asia/Shanghai",
		},
		{
			name:   "kv overrides quoted TimeZone",
			dsn:    "host=127.0.0.1 port=5432 TimeZone='UTC' dbname=test timezone=America/New_York",
			tz:     "Asia/Shanghai",
			wantTZ: "Asia/Shanghai",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := applyDSNTimezone(tc.dsn, tc.tz)
			if got2 := applyDSNTimezone(got, tc.tz); got2 != got {
				t.Fatalf("not idempotent: first=%q second=%q", got, got2)
			}
			assertPGXTimezone(t, got, tc.wantTZ)
		})
	}
}

func TestNormalizeDBConfig_Timezone(t *testing.T) {
	t.Run("显式配置Timezone同时覆盖主从DSN", func(t *testing.T) {
		in := Config{
			Timezone: "Asia/Shanghai",
			DSN:      "postgres://u:p@127.0.0.1:5432/db?sslmode=disable&timezone=UTC",
			SlaveDSN: []string{
				"postgres://u:p@127.0.0.1:5433/db?sslmode=disable",
				"postgres://u:p@127.0.0.1:5434/db?sslmode=disable&TimeZone=America/New_York",
				"host=127.0.0.1 port=5435 user=u dbname=db timezone=UTC",
			},
		}
		got := normalizeDBConfig(in)
		assertPGXTimezone(t, got.DSN, "Asia/Shanghai")
		for i, s := range got.SlaveDSN {
			assertPGXTimezone(t, s, "Asia/Shanghai")
			if s == in.SlaveDSN[i] {
				t.Fatalf("expected slave[%d] normalized, unchanged: %q", i, s)
			}
		}
		// 幂等性
		got2 := normalizeDBConfig(got)
		if got2.DSN != got.DSN || strings.Join(got2.SlaveDSN, "|") != strings.Join(got.SlaveDSN, "|") {
			t.Fatalf("normalizeDBConfig not idempotent:\nfirst=%+v\nsecond=%+v", got, got2)
		}
	})

	t.Run("未配置Timezone时从库强制复用主库DSN时区", func(t *testing.T) {
		in := Config{
			DSN: "postgres://u:p@127.0.0.1:5432/db?sslmode=disable&timezone=Asia/Shanghai",
			SlaveDSN: []string{
				"postgres://u:p@127.0.0.1:5433/db?sslmode=disable",
				"postgres://u:p@127.0.0.1:5434/db?sslmode=disable&timezone=UTC",
				"host=127.0.0.1 port=5435 user=u dbname=db TimeZone='America/New_York'",
			},
		}
		got := normalizeDBConfig(in)
		assertPGXTimezone(t, got.DSN, "Asia/Shanghai")
		for _, s := range got.SlaveDSN {
			assertPGXTimezone(t, s, "Asia/Shanghai")
		}
	})

	t.Run("未配置Timezone且主库为KV格式时区仍强制同步到URI从库", func(t *testing.T) {
		in := Config{
			DSN: "host=127.0.0.1 port=5432 user=u dbname=db TimeZone='Asia/Shanghai'",
			SlaveDSN: []string{
				"postgres://u:p@127.0.0.1:5433/db?sslmode=disable&timezone=UTC",
			},
		}
		got := normalizeDBConfig(in)
		assertPGXTimezone(t, got.SlaveDSN[0], "Asia/Shanghai")
	})

	t.Run("均未配置时区时不强行注入默认时区", func(t *testing.T) {
		in := Config{
			DSN: "postgres://u:p@127.0.0.1:5432/db?sslmode=disable",
			SlaveDSN: []string{
				"postgres://u:p@127.0.0.1:5433/db?sslmode=disable",
			},
		}
		got := normalizeDBConfig(in)
		assertPGXTimezone(t, got.DSN, "")
		assertPGXTimezone(t, got.SlaveDSN[0], "")
	})
}
