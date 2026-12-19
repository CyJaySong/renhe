package rdb

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cyjaysong/renhe/os/rctx"
	"github.com/cyjaysong/renhe/os/rlog"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/stdlib"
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

// resolveConnTimezone 从 DSN 与 pgx 解析后的 RuntimeParams（含 PGTZ）提取有效会话时区名称。
func resolveConnTimezone(dsn string, cfg *pgx.ConnConfig) string {
	if tz := extractDSNTimezone(dsn); tz != "" {
		return tz
	}
	if cfg == nil {
		return ""
	}
	for k, v := range cfg.RuntimeParams {
		if strings.EqualFold(k, timezoneKey) {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// parseScanLocation 将 PostgreSQL 会话 timezone 配置解析为 Go *time.Location，供 pgx Codec ScanLocation 使用。
// 支持空串（返回 nil 表示保持 pgx 默认行为）、IANA 名称（如 Asia/Shanghai、UTC）、localtime 及 ISO 偏移（如 +08:00、-05:30、+08）。
func parseScanLocation(tz string) (*time.Location, error) {
	tz = strings.TrimSpace(tz)
	if tz == "" {
		return nil, nil
	}
	if strings.EqualFold(tz, "localtime") {
		return time.Local, nil
	}
	if strings.EqualFold(tz, "utc") {
		return time.UTC, nil
	}
	if tz[0] == '+' || tz[0] == '-' {
		return parseFixedOffsetLocation(tz)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("rdb: invalid timezone %q: %w", tz, err)
	}
	return loc, nil
}

// parseFixedOffsetLocation 解析 ±HH、±HH:MM 或 ±HH:MM:SS 固定偏移为 *time.Location。
func parseFixedOffsetLocation(tz string) (*time.Location, error) {
	sign := 1
	if tz[0] == '-' {
		sign = -1
	}
	parts := strings.Split(tz[1:], ":")
	if len(parts) < 1 || len(parts) > 3 {
		return nil, fmt.Errorf("rdb: invalid timezone offset %q", tz)
	}
	parseTwoDigits := func(s string) (int, bool) {
		if len(s) != 2 || s[0] < '0' || s[0] > '9' || s[1] < '0' || s[1] > '9' {
			return 0, false
		}
		v, err := strconv.Atoi(s)
		return v, err == nil
	}
	hours, ok := parseTwoDigits(parts[0])
	if !ok || hours > 15 {
		return nil, fmt.Errorf("rdb: invalid timezone offset %q", tz)
	}
	var mins, secs int
	if len(parts) >= 2 {
		if mins, ok = parseTwoDigits(parts[1]); !ok || mins >= 60 {
			return nil, fmt.Errorf("rdb: invalid timezone offset %q", tz)
		}
	}
	if len(parts) == 3 {
		if secs, ok = parseTwoDigits(parts[2]); !ok || secs >= 60 {
			return nil, fmt.Errorf("rdb: invalid timezone offset %q", tz)
		}
	}
	return time.FixedZone(tz, sign*(hours*3600+mins*60+secs)), nil
}

// registerTimestampScanLocation 在单连接的 pgtype.Map 上统一绑定 timestamp/timestamptz 及衍生数组/范围类型的 ScanLocation，
// 确保无时区 TIMESTAMP 按会话时区墙钟解码（不误作 UTC），TIMESTAMPTZ 解码时区亦与会话时区严格一致（不依赖进程 time.Local）。
func registerTimestampScanLocation(m *pgtype.Map, loc *time.Location) {
	if m == nil || loc == nil {
		return
	}
	tsType := &pgtype.Type{
		Name:  "timestamp",
		OID:   pgtype.TimestampOID,
		Codec: &pgtype.TimestampCodec{ScanLocation: loc},
	}
	tstzType := &pgtype.Type{
		Name:  "timestamptz",
		OID:   pgtype.TimestamptzOID,
		Codec: &pgtype.TimestamptzCodec{ScanLocation: loc},
	}
	tsRangeType := &pgtype.Type{
		Name:  "tsrange",
		OID:   pgtype.TsrangeOID,
		Codec: &pgtype.RangeCodec{ElementType: tsType},
	}
	tstzRangeType := &pgtype.Type{
		Name:  "tstzrange",
		OID:   pgtype.TstzrangeOID,
		Codec: &pgtype.RangeCodec{ElementType: tstzType},
	}
	tsMultiRangeType := &pgtype.Type{
		Name:  "tsmultirange",
		OID:   pgtype.TsmultirangeOID,
		Codec: &pgtype.MultirangeCodec{ElementType: tsRangeType},
	}
	tstzMultiRangeType := &pgtype.Type{
		Name:  "tstzmultirange",
		OID:   pgtype.TstzmultirangeOID,
		Codec: &pgtype.MultirangeCodec{ElementType: tstzRangeType},
	}
	m.RegisterTypes([]*pgtype.Type{
		tsType,
		tstzType,
		tsRangeType,
		tstzRangeType,
		tsMultiRangeType,
		tstzMultiRangeType,
		{Name: "_timestamp", OID: pgtype.TimestampArrayOID, Codec: &pgtype.ArrayCodec{ElementType: tsType}},
		{Name: "_timestamptz", OID: pgtype.TimestamptzArrayOID, Codec: &pgtype.ArrayCodec{ElementType: tstzType}},
		{Name: "_tsrange", OID: pgtype.TsrangeArrayOID, Codec: &pgtype.ArrayCodec{ElementType: tsRangeType}},
		{Name: "_tstzrange", OID: pgtype.TstzrangeArrayOID, Codec: &pgtype.ArrayCodec{ElementType: tstzRangeType}},
	})
}

// openSqlDB 使用 pgx 打开连接并应用连接池与时区 ScanLocation。
// DSN/时区配置非法才返回 error；Ping 软失败只告警，仍返回 *sql.DB。
func openSqlDB(dsn string, p poolConfig, logLabel string, pingTimeout time.Duration) (sqlDb *sql.DB, err error) {
	dsn = ensureDefaultQueryExecMode(dsn)
	connConfig, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	scanLoc, err := parseScanLocation(resolveConnTimezone(dsn, connConfig))
	if err != nil {
		return nil, err
	}
	var opts []stdlib.OptionOpenDB
	if scanLoc != nil {
		opts = append(opts, stdlib.OptionAfterConnect(func(_ context.Context, conn *pgx.Conn) error {
			registerTimestampScanLocation(conn.TypeMap(), scanLoc)
			return nil
		}))
	}
	sqlDb = stdlib.OpenDB(*connConfig, opts...)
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
