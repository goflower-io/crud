package model

import "testing"

// TestNormalizeIntType verifies integer widening, including slice element types.
func TestNormalizeIntType(t *testing.T) {
	cases := map[string]string{
		"int":       "int64",
		"int8":      "int64",
		"int16":     "int64",
		"int32":     "int64",
		"int64":     "int64",
		"uint":      "uint64",
		"uint8":     "uint64",
		"uint16":    "uint64",
		"uint32":    "uint64",
		"uint64":    "uint64",
		"[]int":     "[]int64",
		"[]int32":   "[]int64",
		"[]int64":   "[]int64",
		"string":    "string",
		"[]string":  "[]string",
		"float64":   "float64",
		"bool":      "bool",
		"[]byte":    "[]byte",
		"time.Time": "time.Time",
		"[]bool":    "[]bool",
	}
	for in, want := range cases {
		if got := normalizeIntType(in); got != want {
			t.Errorf("normalizeIntType(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestGoTypeToProtoType verifies Go types map to their protobuf counterparts.
func TestGoTypeToProtoType(t *testing.T) {
	cases := map[string]string{
		"int64":       "int64",
		"int32":       "int32",
		"uint64":      "uint64",
		"uint32":      "uint32",
		"float32":     "float",
		"float64":     "double",
		"string":      "string",
		"bool":        "bool",
		"[]byte":      "bytes",
		"time.Time":   "google.protobuf.Timestamp",
		"[]string":    "string",
		"[]int64":     "int64",
		"[]bool":      "bool",
		"[]float64":   "double",
		"[]time.Time": "google.protobuf.Timestamp",
	}
	for in, want := range cases {
		if got := GoTypeToProtoType(in); got != want {
			t.Errorf("GoTypeToProtoType(%q) = %q, want %q", in, got, want)
		}
	}
	// Unknown types yield an empty proto type rather than a bogus one.
	if got := GoTypeToProtoType("UNKNOWN"); got != "" {
		t.Errorf("GoTypeToProtoType(UNKNOWN) = %q, want empty", got)
	}
}

// TestGoCamelCase verifies identifier conversion used for Go type/field names.
func TestGoCamelCase(t *testing.T) {
	cases := map[string]string{
		"user":      "User",
		"user_info": "UserInfo",
		"t1":        "T1",
		"orders":    "Orders",
		"_private":  "XPrivate",
		"a_b_c":     "ABC",
	}
	for in, want := range cases {
		if got := GoCamelCase(in); got != want {
			t.Errorf("GoCamelCase(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestGetColumnAnnotations verifies annotation comment parsing.
func TestGetColumnAnnotations(t *testing.T) {
	text := `
	--id:'ID|number|validate:"gt 0"'
	--status:'状态|select|validate:"oneof=1 2"|1:启用 2:禁用'
	--plain:'名称|text'
	`
	got := GetColumnAnnotations(text)
	if len(got) != 3 {
		t.Fatalf("got %d annotations, want 3", len(got))
	}
	if a := got["id"]; a == nil {
		t.Error("missing annotation for id")
	} else {
		if a.HTMLName != "ID" {
			t.Errorf("id HTMLName = %q, want ID", a.HTMLName)
		}
		if a.HTMLInputType != "number" {
			t.Errorf("id HTMLInputType = %q, want number", a.HTMLInputType)
		}
		if a.GoTags == "" {
			t.Error("id GoTags is empty")
		}
	}
	if a := got["status"]; a == nil {
		t.Error("missing annotation for status")
	} else {
		if a.HTMLInputType != "select" {
			t.Errorf("status HTMLInputType = %q, want select", a.HTMLInputType)
		}
		if len(a.SelectEnum) != 2 {
			t.Errorf("status SelectEnum = %v, want 2 entries", a.SelectEnum)
		}
	}
}

// TestGetColumnAnnotationsEmpty verifies a DDL without annotations yields an
// empty (non-nil) map.
func TestGetColumnAnnotationsEmpty(t *testing.T) {
	got := GetColumnAnnotations("CREATE TABLE t (a int);")
	if got == nil {
		t.Fatal("got nil map, want empty map")
	}
	if len(got) != 0 {
		t.Errorf("got %d annotations, want 0", len(got))
	}
}

// TestIsNumber verifies numeric Go types are recognised.
func TestIsNumber(t *testing.T) {
	for _, s := range []string{"int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64", "float32", "float64"} {
		if !IsNumber(s) {
			t.Errorf("IsNumber(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"string", "bool", "[]byte", "time.Time", ""} {
		if IsNumber(s) {
			t.Errorf("IsNumber(%q) = true, want false", s)
		}
	}
}

// TestPostgresToGoFieldType covers the PostgreSQL type mapping function
// directly, including array dimensions.
func TestPostgresToGoFieldType(t *testing.T) {
	cases := []struct {
		dt     string
		dime   int
		wantGo string
	}{
		{"int4", 0, "int32"},
		{"int8", 0, "int64"},
		{"text", 0, "string"},
		{"bpchar", 0, "string"},
		{"float4", 0, "float32"},
		{"float8", 0, "float64"},
		{"numeric", 0, "float64"},
		{"bool", 0, "bool"},
		{"bytea", 0, "[]byte"},
		{"timestamptz", 0, "time.Time"},
		{"uuid", 0, "string"},
		{"jsonb", 0, "string"},
		{"int4", 1, "[]int32"},
		{"text", 1, "[]string"},
		// Multi-dimensional arrays degrade to a single-dimensional slice.
		{"int4", 2, "[]int32"},
		{"text", 3, "[]string"},
	}
	for _, c := range cases {
		got, _ := PostgresToGoFieldType(c.dt, c.dime)
		if got != c.wantGo {
			t.Errorf("PostgresToGoFieldType(%q, %d) = %q, want %q", c.dt, c.dime, got, c.wantGo)
		}
	}
}

// TestMysqlToGoFieldType covers the MySQL type mapping function directly.
func TestMysqlToGoFieldType(t *testing.T) {
	cases := []struct {
		dt, ct string
		wantGo string
	}{
		{"int", "", "int32"},
		{"int", "unsigned", "uint32"},
		{"bigint", "", "int64"},
		{"bigint", "unsigned", "uint64"},
		{"varchar", "", "string"},
		{"text", "", "string"},
		{"json", "", "string"},
		{"float", "", "float32"},
		{"double", "", "float64"},
		{"decimal", "", "float64"},
		{"datetime", "", "time.Time"},
		{"date", "", "time.Time"},
		{"varbinary", "", "[]byte"},
		{"blob", "", "[]byte"},
		{"bit", "", "[]byte"},
		{"bool", "", "bool"},
	}
	for _, c := range cases {
		got, _ := MysqlToGoFieldType(c.dt, c.ct)
		if got != c.wantGo {
			t.Errorf("MysqlToGoFieldType(%q, %q) = %q, want %q", c.dt, c.ct, got, c.wantGo)
		}
	}
}

// TestSqlite3ToGoFieldType covers the SQLite type mapping function directly.
func TestSqlite3ToGoFieldType(t *testing.T) {
	cases := map[string]string{
		"integer": "int64",
		"text":    "string",
		"real":    "float32",
		"blob":    "[]byte",
		// Case-insensitivity: SQLite type names are matched lowercased.
		"INTEGER": "int64",
		"TEXT":    "string",
	}
	for in, want := range cases {
		got, _ := Sqlite3ToGoFieldType(in)
		if got != want {
			t.Errorf("Sqlite3ToGoFieldType(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestIsSqliteRowIDType verifies rowid-alias detection is case-insensitive and
// restricted to the exact INTEGER/INT spellings SQLite treats as rowid aliases.
func TestIsSqliteRowIDType(t *testing.T) {
	yes := []string{"INTEGER", "integer", "Integer", "INT", "int", "  INTEGER  "}
	for _, s := range yes {
		if !isSqliteRowIDType(s) {
			t.Errorf("isSqliteRowIDType(%q) = false, want true", s)
		}
	}
	no := []string{"BIGINT", "SMALLINT", "TINYINT", "INT(11)", "INTEGER(8)", "MEDIUMINT", "TEXT", "REAL", ""}
	for _, s := range no {
		if isSqliteRowIDType(s) {
			t.Errorf("isSqliteRowIDType(%q) = true, want false", s)
		}
	}
}
