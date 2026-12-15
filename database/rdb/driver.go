package rdb

import (
	"context"
	"database/sql"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/cyjaysong/renhe/os/rctx"
	"github.com/cyjaysong/renhe/os/rlog"
	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	queryExecModeKey     = "default_query_exec_mode"
	defaultQueryExecMode = "exec"
)

var kvQueryExecModeRe = regexp.MustCompile(`(?i)(?:^|\s)default_query_exec_mode\s*=`)

// ensureDefaultQueryExecMode 确保 pgx DSN 包含 default_query_exec_mode 参数。
// go-bun 默认内联字面量 SQL（0 绑定参数），若沿用 pgx 默认的 cache_statement 会导致每条 SELECT/RETURNING
// 产生额外的 Parse+Describe 往返与后端 prepared statement 驱逐；默认补齐 exec 模式（兼容 $1..$n 与 PgBouncer）。
// 若调用方已在 DSN 中显式指定 default_query_exec_mode，则保持原值不覆盖。
func ensureDefaultQueryExecMode(dsn string) string {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" {
		return dsn
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://") {
		u, err := url.Parse(trimmed)
		if err != nil {
			return dsn
		}
		if q, parseErr := url.ParseQuery(u.RawQuery); parseErr == nil && q.Has(queryExecModeKey) {
			return dsn
		}
		param := queryExecModeKey + "=" + defaultQueryExecMode
		if u.RawQuery == "" {
			u.RawQuery = param
		} else {
			u.RawQuery += "&" + param
		}
		return u.String()
	}
	if kvQueryExecModeRe.MatchString(trimmed) {
		return dsn
	}
	return trimmed + " " + queryExecModeKey + "=" + defaultQueryExecMode
}

// openSqlDB 使用 pgx 打开连接并应用连接池。
// Open 失败才返回 error；Ping 软失败只告警，仍返回 *sql.DB。
func openSqlDB(dsn string, p poolConfig, logLabel string, pingTimeout time.Duration) (sqlDb *sql.DB, err error) {
	dsn = ensureDefaultQueryExecMode(dsn)
	if sqlDb, err = sql.Open("pgx", dsn); err != nil {
		return
	}
	if p.MaxOpenConns > 0 {
		sqlDb.SetMaxOpenConns(p.MaxOpenConns)
	}
	if p.MaxIdleConns > 0 {
		sqlDb.SetMaxIdleConns(p.MaxIdleConns)
	}
	if p.ConnMaxLifetime > 0 {
		sqlDb.SetConnMaxLifetime(p.ConnMaxLifetime)
	}
	if p.ConnMaxIdleTime > 0 {
		sqlDb.SetConnMaxIdleTime(p.ConnMaxIdleTime)
	}
	if pingTimeout <= 0 {
		pingTimeout = defaultPingTimeout
	}
	// 尽力 Ping：失败不 Close、不阻断创建
	ctx, cancel := context.WithTimeout(rctx.GetInitCtx(), pingTimeout)
	defer cancel()
	if pingErr := softPing(ctx, sqlDb); pingErr != nil {
		// 日志失败不应用影响返回（测路径可替换 pingWarn）
		pingWarn(ctx, logLabel, dsn, pingErr)
	}
	return sqlDb, nil
}

// softPing 仅执行 Ping，不关闭连接。
func softPing(ctx context.Context, sqlDb *sql.DB) error {
	return sqlDb.PingContext(ctx)
}

// pingWarn 启动软 Ping 失败时的告警（测试可替换）。
var pingWarn = func(ctx context.Context, logLabel, dsn string, pingErr error) {
	rlog.Log().Warn(ctx, "rdb: ping failed, keep instance for auto-reconnect",
		"target", logLabel, "dsn", maskDSN(dsn), "err", pingErr)
}
