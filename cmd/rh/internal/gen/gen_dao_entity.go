package gen

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
	"text/template"
)

type entityData struct {
	Pkg          string
	StructName   string
	TableName    string
	NeedsTime    bool
	NeedsBun     bool
	NeedsJSON    bool
	ExtraImports []entityImport // 自定义 import（来自 typeMapping/fieldMapping）
	Fields       []entityField
}

type entityImport struct {
	Alias string
	Path  string
}

type entityField struct {
	Name    string
	Type    string
	BunTag  string
	JsonTag string
	Comment string
}

func generateEntityCode(table string, columns []columnInfo, pkg, jsonCase string, typeMapping, fieldMapping map[string]TypeMappingItem, entityFieldEx string) string {
	data := entityData{
		Pkg:        pkg,
		StructName: ToPascalCase(table),
		TableName:  table,
		NeedsBun:   true,
	}

	extraImportSet := make(map[string]entityImport)
	excludedFields := parseEntityFieldEx(entityFieldEx)

	for _, c := range columns {
		if isFieldExcluded(table, c.Name, excludedFields) {
			continue
		}
		goType, importPath, importAlias := resolveGoType(table, c, typeMapping, fieldMapping)
		if importPath == "" {
			if goType == "time.Time" || goType == "*time.Time" {
				data.NeedsTime = true
			}
			if goType == "json.RawMessage" {
				data.NeedsJSON = true
			}
		} else {
			switch {
			case importPath == "time" && importAlias == "":
				data.NeedsTime = true
			case importPath == "encoding/json" && importAlias == "":
				data.NeedsJSON = true
			case importPath == "github.com/uptrace/bun" && importAlias == "":
				// 模板中已固定导入 github.com/uptrace/bun，无需重复添加。
			default:
				// 同一路径重复出现时，优先保留带别名的导入配置。
				importItem := entityImport{Alias: importAlias, Path: importPath}
				if exists, ok := extraImportSet[importPath]; !ok || (exists.Alias == "" && importAlias != "") {
					extraImportSet[importPath] = importItem
				}
			}
		}

		bunTag := buildBunTag(c)

		comment := ""
		if c.Comment != "" {
			comment = fmt.Sprintf(" // %s", c.Comment)
		}

		data.Fields = append(data.Fields, entityField{
			Name:    ToPascalCase(c.Name),
			Type:    goType,
			BunTag:  bunTag,
			JsonTag: toJsonCase(c.Name, jsonCase),
			Comment: comment,
		})
	}

	importPaths := make([]string, 0, len(extraImportSet))
	for imp := range extraImportSet {
		importPaths = append(importPaths, imp)
	}
	sort.Strings(importPaths)
	for _, imp := range importPaths {
		data.ExtraImports = append(data.ExtraImports, extraImportSet[imp])
	}

	var buf bytes.Buffer
	t := template.Must(template.New("entity").Parse(entityTpl))
	_ = t.Execute(&buf, data)
	return buf.String()
}

// resolveGoType 解析字段的 Go 类型，优先级：fieldMapping > typeMapping > 默认推导。
func resolveGoType(table string, c columnInfo, typeMapping, fieldMapping map[string]TypeMappingItem) (goType, importPath, importAlias string) {
	// 1. fieldMapping: 表名.字段名 精确匹配
	if fieldMapping != nil {
		key := table + "." + c.Name
		if m, ok := fieldMapping[key]; ok {
			return applyNullablePtr(m.Type, m.NullablePtr, c.IsNullable == "YES"), m.Import, m.PkgAs
		}
	}
	// 2. typeMapping: 按数据库类型名匹配（同时检查 data_type 和 udt_name）
	if typeMapping != nil {
		for _, typeName := range []string{strings.ToLower(c.DataType), strings.ToLower(c.UdtName)} {
			if m, ok := typeMapping[typeName]; ok {
				return applyNullablePtr(m.Type, m.NullablePtr, c.IsNullable == "YES"), m.Import, m.PkgAs
			}
		}
	}
	// 3. 默认推导
	return pgTypeToGo(c), "", ""
}

// applyNullablePtr 在配置开启 NullablePtr 且列可空时，自动将值类型包装为指针类型；
// 已经是指针/切片/map/接口或 json.RawMessage 的类型保持原样。
func applyNullablePtr(goType string, nullablePtr, isNullable bool) string {
	if !nullablePtr || !isNullable || goType == "" {
		return goType
	}
	if strings.HasPrefix(goType, "*") ||
		strings.HasPrefix(goType, "[]") ||
		strings.HasPrefix(goType, "map[") ||
		goType == "any" ||
		goType == "interface{}" ||
		goType == "json.RawMessage" {
		return goType
	}
	return "*" + goType
}

// isTimestampColumn 判断数据库列是否为时间戳类型（timestamp / timestamptz）。
func isTimestampColumn(c columnInfo) bool {
	switch strings.ToLower(c.DataType) {
	case "timestamp without time zone", "timestamp with time zone", "timestamp", "timestamptz":
		return true
	}
	switch strings.ToLower(c.UdtName) {
	case "timestamp", "timestamptz":
		return true
	}
	return false
}

// buildBunTag 根据列元信息生成 bun struct tag 值。
func buildBunTag(c columnInfo) string {
	parts := []string{c.Name}

	// 主键
	if c.IsPrimary {
		parts = append(parts, "pk")
	}

	// 自增列
	if c.AutoIncrement {
		parts = append(parts, "autoincrement")
	}

	// SQL 类型标注：全量输出规范化后的列类型；
	// 自增列除外——显式 type 会覆盖 bun 的 serial/identity 处理
	if dbType := columnDBType(c); dbType != "" && !c.AutoIncrement {
		parts = append(parts, "type:"+dbType)
	}

	// NOT NULL（pk 与 autoincrement 在 bun 内已隐含 notnull）
	if c.IsNullable == "NO" && !c.IsPrimary && !c.AutoIncrement {
		parts = append(parts, "notnull")
	}

	// unique（从约束查询更好，这里先跳过，用户可手动加）

	// 审计时间列：仅 created_at 与 updated_at 带 nullzero（配合无表默认值实现漏赋值 fail-fast）；
	// created_at 额外带 skipupdate，避免整 struct UPDATE 时误覆写创建时间。
	isTS := isTimestampColumn(c)
	if isTS {
		switch c.Name {
		case "created_at":
			parts = append(parts, "nullzero", "skipupdate")
		case "updated_at":
			parts = append(parts, "nullzero")
		}
	}

	// default（bun tag 按逗号切分，值内含逗号会破坏解析，跳过）
	if c.HasDefault && !c.IsPrimary && !c.AutoIncrement {
		defVal := cleanDefault(c.DefaultValue)
		if defVal != "" && !strings.Contains(defVal, ",") {
			parts = append(parts, "default:"+defVal)
		}
	}

	// soft_delete: 名为 deleted_at 的时间戳列（可空指针本身由 go-bun 按 nil 处理，无需 nullzero）
	if c.Name == "deleted_at" && isTS {
		parts = append(parts, "soft_delete")
	}

	// array
	if strings.EqualFold(c.DataType, "array") || strings.EqualFold(c.DataType, "ARRAY") {
		parts = append(parts, "array")
	}

	return strings.Join(parts, ",")
}

// sqlTypeAlias 把 information_schema 的 data_type 短语与常见引擎内部 udt_name
// 统一规范化为短类型名。未收录的名字原样返回，因此不绑定具体数据库。
var sqlTypeAlias = map[string]string{
	// SQL 标准 data_type 短语
	"character varying":           "varchar",
	"character":                   "char",
	"bit varying":                 "varbit",
	"double precision":            "float8",
	"timestamp without time zone": "timestamp",
	"timestamp with time zone":    "timestamptz",
	"time without time zone":      "time",
	"time with time zone":         "timetz",
	// 引擎内部 udt_name（如 pg 的 int8/bool/bpchar）
	"int2":   "smallint",
	"int4":   "integer",
	"int8":   "bigint",
	"float4": "real",
	"bool":   "boolean",
	"bpchar": "char",
}

func canonicalSQLType(name string) string {
	if v, ok := sqlTypeAlias[name]; ok {
		return v
	}
	return name
}

// columnDBType 返回规范化后的数据库列类型，如 varchar(255)、numeric(10,2)、integer[]。
// 基于 information_schema 标准字段推导，不限制于特定数据库。
func columnDBType(c columnInfo) string {
	dataType := strings.ToLower(c.DataType)
	udtName := strings.ToLower(c.UdtName)

	// 数组：data_type 为 ARRAY，或内部类型名形如 _int4
	if dataType == "array" || strings.HasPrefix(udtName, "_") {
		elem := strings.ToLower(c.ElementType)
		if elem == "" {
			elem = strings.TrimPrefix(udtName, "_")
		}
		return canonicalSQLType(elem) + "[]"
	}

	// data_type 无法表达实际类型时（枚举等 user-defined）回退到内部类型名
	base := dataType
	if base == "" || base == "user-defined" {
		base = udtName
	}
	base = canonicalSQLType(base)

	if c.MaxLength > 0 {
		return fmt.Sprintf("%s(%d)", base, c.MaxLength)
	}
	// numeric_precision 对整型也有值（位宽），仅 decimal/numeric 族输出精度
	if (base == "numeric" || base == "decimal") && c.NumericPrecision > 0 {
		if c.NumericScale > 0 {
			return fmt.Sprintf("%s(%d,%d)", base, c.NumericPrecision, c.NumericScale)
		}
		return fmt.Sprintf("%s(%d)", base, c.NumericPrecision)
	}
	return base
}

// cleanDefault 清理默认值表达式，去除类型转换后缀。
// 保留字符串字面量引号：'u'::varchar → 'u'，使 bun 生成 DEFAULT 'u' 而非 DEFAULT u。
func cleanDefault(raw string) string {
	v := strings.TrimSpace(raw)
	// 跳过 nextval 序列（已在 autoincrement 处理）
	if strings.Contains(strings.ToLower(v), "nextval(") {
		return ""
	}
	// 去除 PostgreSQL 类型转换后缀，如 'value'::text；
	// 取最后一个 ::，避免字符串字面量内的 :: 被误截
	if idx := strings.LastIndex(v, "::"); idx >= 0 {
		v = v[:idx]
	}
	v = strings.TrimSpace(v)
	// 显式 DEFAULT NULL 与未设置默认值等价，跳过不输出 default:NULL
	if strings.EqualFold(v, "NULL") {
		return ""
	}
	return v
}

// entityFieldExRule 表示一条字段排除规则。
type entityFieldExRule struct {
	Table string // 表名，"*" 表示匹配所有表
	Field string // 字段名
}

// parseEntityFieldEx 解析 entityFieldEx 配置字符串。
// 格式: "表名.字段名, *.字段名"，逗号分隔，支持 * 通配表名。
func parseEntityFieldEx(s string) []entityFieldExRule {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	rules := make([]entityFieldExRule, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		idx := strings.LastIndex(p, ".")
		if idx < 0 {
			continue
		}
		rules = append(rules, entityFieldExRule{
			Table: strings.TrimSpace(p[:idx]),
			Field: strings.TrimSpace(p[idx+1:]),
		})
	}
	return rules
}

// isFieldExcluded 判断指定表的字段是否应被排除。
func isFieldExcluded(table, field string, rules []entityFieldExRule) bool {
	for _, r := range rules {
		if r.Field != field {
			continue
		}
		if r.Table == "*" || r.Table == table {
			return true
		}
	}
	return false
}
