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
	timezoneKey          = "timezone"
)

var kvQueryExecModeRe = regexp.MustCompile(`(?i)(?:^|\s)default_query_exec_mode\s*=`)

func isURIDSN(trimmed string) bool {
	lower := strings.ToLower(trimmed)
	return strings.HasPrefix(lower, "postgres://") || strings.HasPrefix(lower, "postgresql://")
}

// ensureDefaultQueryExecMode 确保 pgx DSN 包含 default_query_exec_mode 参数。
// go-bun 默认内联字面量 SQL（0 绑定参数），若沿用 pgx 默认的 cache_statement 会导致每条 SELECT/RETURNING
// 产生额外的 Parse+Describe 往返与后端 prepared statement 驱逐；默认补齐 exec 模式（兼容 $1..$n 与 PgBouncer）。
// 若调用方已在 DSN 中显式指定 default_query_exec_mode，则保持原值不覆盖。
func ensureDefaultQueryExecMode(dsn string) string {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" {
		return dsn
	}
	if isURIDSN(trimmed) {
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

// extractDSNTimezone 从 pgx URI 或 libpq KV 格式 DSN 中提取 timezone 参数（不区分键名大小写，重名时后值覆盖前值）。
func extractDSNTimezone(dsn string) string {
	trimmed := strings.TrimSpace(dsn)
	if trimmed == "" {
		return ""
	}
	if isURIDSN(trimmed) {
		u, err := url.Parse(trimmed)
		if err != nil || u.RawQuery == "" {
			return ""
		}
		var found string
		for _, part := range strings.Split(u.RawQuery, "&") {
			if part == "" {
				continue
			}
			rawKey, rawVal, hasEq := strings.Cut(part, "=")
			if !hasEq {
				continue
			}
			k, err := url.QueryUnescape(rawKey)
			if err != nil || !strings.EqualFold(k, timezoneKey) {
				continue
			}
			v, err := url.QueryUnescape(rawVal)
			if err != nil {
				continue
			}
			found = strings.TrimSpace(v)
		}
		return found
	}
	tokens, ok := parseKVDSNTokens(trimmed)
	if !ok {
		return ""
	}
	var found string
	for _, tok := range tokens {
		if strings.EqualFold(tok.key, timezoneKey) {
			found = strings.TrimSpace(tok.val)
		}
	}
	return found
}

// applyDSNTimezone 强制在 pgx URI 或 libpq KV 格式 DSN 上设置 timezone 参数，
// 并移除原有任意大小写形式的 timezone/TimeZone 参数，避免 RuntimeParams 并发遍历时出现非确定性覆盖。
func applyDSNTimezone(dsn, tz string) string {
	trimmed := strings.TrimSpace(dsn)
	tz = strings.TrimSpace(tz)
	if trimmed == "" || tz == "" {
		return dsn
	}
	if isURIDSN(trimmed) {
		u, err := url.Parse(trimmed)
		if err != nil {
			return dsn
		}
		var kept []string
		if u.RawQuery != "" {
			for _, part := range strings.Split(u.RawQuery, "&") {
				if part == "" {
					continue
				}
				rawKey, _, _ := strings.Cut(part, "=")
				if k, unescErr := url.QueryUnescape(rawKey); unescErr == nil && strings.EqualFold(k, timezoneKey) {
					continue
				}
				kept = append(kept, part)
			}
		}
		kept = append(kept, timezoneKey+"="+encodeTimezoneQueryValue(tz))
		u.RawQuery = strings.Join(kept, "&")
		return u.String()
	}
	tokens, ok := parseKVDSNTokens(trimmed)
	if !ok {
		return trimmed + " " + timezoneKey + "=" + formatKVValue(tz)
	}
	var parts []string
	for _, tok := range tokens {
		if strings.EqualFold(tok.key, timezoneKey) {
			continue
		}
		parts = append(parts, tok.raw)
	}
	parts = append(parts, timezoneKey+"="+formatKVValue(tz))
	return strings.Join(parts, " ")
}

// encodeTimezoneQueryValue 编码 URI 查询中的 timezone 值：保留 '/' 提升可读性，同时转义 '+' 等保留字符避免被解码为空格。
func encodeTimezoneQueryValue(tz string) string {
	return strings.ReplaceAll(url.QueryEscape(tz), "%2F", "/")
}

type kvDSNToken struct {
	key string
	val string
	raw string
}

func isASCIISpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\v' || b == '\f'
}

// parseKVDSNTokens 按 libpq 关键字/值连接串语法拆分 token（支持单引号包裹与反斜杠转义）。
func parseKVDSNTokens(s string) ([]kvDSNToken, bool) {
	var tokens []kvDSNToken
	i := 0
	n := len(s)
	for i < n {
		for i < n && isASCIISpace(s[i]) {
			i++
		}
		if i >= n {
			break
		}
		start := i
		for i < n && s[i] != '=' && !isASCIISpace(s[i]) {
			i++
		}
		key := s[start:i]
		for i < n && isASCIISpace(s[i]) {
			i++
		}
		if key == "" || i >= n || s[i] != '=' {
			return nil, false
		}
		i++ // 跳过 '='
		for i < n && isASCIISpace(s[i]) {
			i++
		}
		var valBuf strings.Builder
		if i < n && s[i] == '\'' {
			i++ // 跳过开头单引号
			closed := false
			for i < n {
				if s[i] == '\\' && i+1 < n {
					i++
					valBuf.WriteByte(s[i])
					i++
					continue
				}
				if s[i] == '\'' {
					i++
					closed = true
					break
				}
				valBuf.WriteByte(s[i])
				i++
			}
			if !closed {
				return nil, false
			}
		} else {
			for i < n && !isASCIISpace(s[i]) {
				if s[i] == '\\' {
					i++
					if i >= n {
						break
					}
				}
				valBuf.WriteByte(s[i])
				i++
			}
		}
		tokens = append(tokens, kvDSNToken{
			key: key,
			val: valBuf.String(),
			raw: s[start:i],
		})
	}
	return tokens, true
}

func formatKVValue(v string) string {
	needQuote := false
	for i := 0; i < len(v); i++ {
		if isASCIISpace(v[i]) || v[i] == '\'' || v[i] == '\\' {
			needQuote = true
			break
		}
	}
	if !needQuote {
		return v
	}
	escaped := strings.ReplaceAll(v, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `'`, `\'`)
	return "'" + escaped + "'"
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
