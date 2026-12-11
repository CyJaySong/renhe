package gen

import "testing"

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
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := buildBunTag(tc.col); got != tc.want {
				t.Fatalf("buildBunTag(%+v) = %q, want %q", tc.col, got, tc.want)
			}
		})
	}
}
