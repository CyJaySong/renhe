package gen

import (
	"strings"
	"testing"
)

func TestBuildBunTag(t *testing.T) {
	tests := []struct {
		name string
		col  columnInfo
		want string
	}{
		{
			name: "主键自增列生成pk和autoincrement",
			col: columnInfo{
				Name:          "id",
				DataType:      "bigint",
				UdtName:       "int8",
				IsNullable:    "NO",
				IsPrimary:     true,
				AutoIncrement: true,
			},
			want: "id,pk,autoincrement",
		},
		{
			name: "非主键IDENTITY自增列生成autoincrement",
			col: columnInfo{
				Name:          "id",
				DataType:      "bigint",
				UdtName:       "int8",
				IsNullable:    "NO",
				IsPrimary:     false,
				AutoIncrement: true,
			},
			want: "id,autoincrement",
		},
		{
			name: "非主键SERIAL自增列生成autoincrement且不带nextval默认",
			col: columnInfo{
				Name:          "seq_no",
				DataType:      "integer",
				UdtName:       "int4",
				IsNullable:    "NO",
				IsPrimary:     false,
				HasDefault:    true,
				DefaultValue:  "nextval('im_account_seq_no_seq'::regclass)",
				AutoIncrement: true,
			},
			want: "seq_no,autoincrement",
		},
		{
			name: "非自增主键保留type标注",
			col: columnInfo{
				Name:       "uuid",
				DataType:   "text",
				UdtName:    "text",
				IsNullable: "NO",
				IsPrimary:  true,
			},
			want: "uuid,pk,type:text",
		},
		{
			name: "普通非空整型列保留type和notnull",
			col: columnInfo{
				Name:       "account_id",
				DataType:   "bigint",
				UdtName:    "int8",
				IsNullable: "NO",
			},
			want: "account_id,type:bigint,notnull",
		},
		{
			name: "created_at带notnull、nullzero和skipupdate",
			col: columnInfo{
				Name:       "created_at",
				DataType:   "timestamp with time zone",
				UdtName:    "timestamptz",
				IsNullable: "NO",
			},
			want: "created_at,type:timestamptz,notnull,nullzero,skipupdate",
		},
		{
			name: "updated_at带notnull和nullzero不带skipupdate",
			col: columnInfo{
				Name:       "updated_at",
				DataType:   "timestamp with time zone",
				UdtName:    "timestamptz",
				IsNullable: "NO",
			},
			want: "updated_at,type:timestamptz,notnull,nullzero",
		},
		{
			name: "deleted_at仅带soft_delete不带nullzero且忽略DEFAULT NULL",
			col: columnInfo{
				Name:         "deleted_at",
				DataType:     "timestamp with time zone",
				UdtName:      "timestamptz",
				IsNullable:   "YES",
				HasDefault:   true,
				DefaultValue: "NULL::timestamp with time zone",
			},
			want: "deleted_at,type:timestamptz,soft_delete",
		},
		{
			name: "非审计可空timestamptz不带nullzero",
			col: columnInfo{
				Name:       "paid_at",
				DataType:   "timestamp with time zone",
				UdtName:    "timestamptz",
				IsNullable: "YES",
			},
			want: "paid_at,type:timestamptz",
		},
		{
			name: "非审计非空timestamptz不带nullzero",
			col: columnInfo{
				Name:       "start_at",
				DataType:   "timestamp with time zone",
				UdtName:    "timestamptz",
				IsNullable: "NO",
			},
			want: "start_at,type:timestamptz,notnull",
		},
		{
			name: "日期列不带nullzero",
			col: columnInfo{
				Name:       "birthday",
				DataType:   "date",
				UdtName:    "date",
				IsNullable: "YES",
			},
			want: "birthday,type:date",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := buildBunTag(tc.col); got != tc.want {
				t.Fatalf("buildBunTag(%+v) = %q, want %q", tc.col, got, tc.want)
			}
		})
	}
}

func TestResolveGoTypeNullablePtr(t *testing.T) {
	typeMapping := map[string]TypeMappingItem{
		"date": {Type: "xtime.DATE", Import: "app/xtime", NullablePtr: true},
		"time": {Type: "xtime.TIME", Import: "app/xtime", NullablePtr: true},
		"int4": {Type: "int", NullablePtr: false},
	}
	fieldMapping := map[string]TypeMappingItem{
		"shop.geo_location": {Type: "*geo.GeoPoint", Import: "app/geo", NullablePtr: true},
	}

	tests := []struct {
		name     string
		table    string
		col      columnInfo
		wantType string
		wantImp  string
	}{
		{
			name:     "非空DATE保持值类型",
			table:    "user",
			col:      columnInfo{Name: "active_date", DataType: "date", UdtName: "date", IsNullable: "NO"},
			wantType: "xtime.DATE",
			wantImp:  "app/xtime",
		},
		{
			name:     "可空DATE自动转为指针",
			table:    "user",
			col:      columnInfo{Name: "birthday", DataType: "date", UdtName: "date", IsNullable: "YES"},
			wantType: "*xtime.DATE",
			wantImp:  "app/xtime",
		},
		{
			name:     "可空TIME自动转为指针",
			table:    "commend_shop_group",
			col:      columnInfo{Name: "commend_start", DataType: "time without time zone", UdtName: "time", IsNullable: "YES"},
			wantType: "*xtime.TIME",
			wantImp:  "app/xtime",
		},
		{
			name:     "未开启nullablePtr的可空int4保持值类型",
			table:    "order",
			col:      columnInfo{Name: "days", DataType: "integer", UdtName: "int4", IsNullable: "YES"},
			wantType: "int",
			wantImp:  "",
		},
		{
			name:     "已是指针类型不重复加星号",
			table:    "shop",
			col:      columnInfo{Name: "geo_location", DataType: "USER-DEFINED", UdtName: "geography", IsNullable: "YES"},
			wantType: "*geo.GeoPoint",
			wantImp:  "app/geo",
		},
		{
			name:     "非空TIMESTAMPTZ默认映射为time.Time",
			table:    "order",
			col:      columnInfo{Name: "created_at", DataType: "timestamp with time zone", UdtName: "timestamptz", IsNullable: "NO"},
			wantType: "time.Time",
			wantImp:  "",
		},
		{
			name:     "可空TIMESTAMPTZ默认映射为*time.Time",
			table:    "order",
			col:      columnInfo{Name: "deleted_at", DataType: "timestamp with time zone", UdtName: "timestamptz", IsNullable: "YES"},
			wantType: "*time.Time",
			wantImp:  "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotType, gotImp, _ := resolveGoType(tc.table, tc.col, typeMapping, fieldMapping)
			if gotType != tc.wantType || gotImp != tc.wantImp {
				t.Fatalf("resolveGoType() = (%q, %q), want (%q, %q)", gotType, gotImp, tc.wantType, tc.wantImp)
			}
		})
	}
}

func TestGenerateEntityCodeTemporalRules(t *testing.T) {
	cols := []columnInfo{
		{Name: "id", DataType: "bigint", UdtName: "int8", IsNullable: "NO", IsPrimary: true, AutoIncrement: true},
		{Name: "birthday", DataType: "date", UdtName: "date", IsNullable: "YES"},
		{Name: "active_date", DataType: "date", UdtName: "date", IsNullable: "NO"},
		{Name: "open_at", DataType: "time without time zone", UdtName: "time", IsNullable: "YES"},
		{Name: "paid_at", DataType: "timestamp with time zone", UdtName: "timestamptz", IsNullable: "YES"},
		{Name: "created_at", DataType: "timestamp with time zone", UdtName: "timestamptz", IsNullable: "NO"},
		{Name: "updated_at", DataType: "timestamp with time zone", UdtName: "timestamptz", IsNullable: "NO"},
		{Name: "deleted_at", DataType: "timestamp with time zone", UdtName: "timestamptz", IsNullable: "YES"},
	}
	typeMapping := map[string]TypeMappingItem{
		"date": {Type: "xtime.DATE", Import: "app/xtime", NullablePtr: true},
		"time": {Type: "xtime.TIME", Import: "app/xtime", NullablePtr: true},
	}

	code := generateEntityCode("demo_order", cols, "ent", "Disable", typeMapping, nil, "")
	expects := []string{
		`Birthday *xtime.DATE ` + "`bun:\"birthday,type:date\"`",
		`ActiveDate xtime.DATE ` + "`bun:\"active_date,type:date,notnull\"`",
		`OpenAt *xtime.TIME ` + "`bun:\"open_at,type:time\"`",
		`PaidAt *time.Time ` + "`bun:\"paid_at,type:timestamptz\"`",
		`CreatedAt time.Time ` + "`bun:\"created_at,type:timestamptz,notnull,nullzero,skipupdate\"`",
		`UpdatedAt time.Time ` + "`bun:\"updated_at,type:timestamptz,notnull,nullzero\"`",
		`DeletedAt *time.Time ` + "`bun:\"deleted_at,type:timestamptz,soft_delete\"`",
	}
	for _, want := range expects {
		if !strings.Contains(code, want) {
			t.Fatalf("generated code missing %q\n---full code---\n%s", want, code)
		}
	}
}
