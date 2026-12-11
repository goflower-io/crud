package model

import (
	"os"
	"path/filepath"
	"testing"
)

// writeDDL writes a DDL statement to a temp file and returns its path.
// Helpers return paths because the parser entry points take a file path.
func writeDDL(t *testing.T, ddl string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "table.sql")
	if err := os.WriteFile(p, []byte(ddl), 0o644); err != nil {
		t.Fatalf("write temp DDL: %v", err)
	}
	return p
}

// colNames returns the column names of a table in declaration order.
func colNames(tbl *Table) []string {
	names := make([]string, 0, len(tbl.Fields))
	for _, f := range tbl.Fields {
		names = append(names, f.ColumnName)
	}
	return names
}

// fieldByName returns the column with the given name, or nil.
func fieldByName(tbl *Table, name string) *Column {
	for _, f := range tbl.Fields {
		if f.ColumnName == name {
			return f
		}
	}
	return nil
}

// assertColumn fails the test when the column is missing or a mapped value
// differs from the expectation. Empty want values are skipped.
func assertColumn(t *testing.T, tbl *Table, name string, wantGoType, wantProto string, wantNotNull bool) {
	t.Helper()
	f := fieldByName(tbl, name)
	if f == nil {
		t.Fatalf("column %q not found, have %v", name, colNames(tbl))
	}
	if wantGoType != "" && f.GoColumnType != wantGoType {
		t.Errorf("column %q: GoColumnType = %q, want %q", name, f.GoColumnType, wantGoType)
	}
	if wantProto != "" && f.ProtoType != wantProto {
		t.Errorf("column %q: ProtoType = %q, want %q", name, f.ProtoType, wantProto)
	}
	if f.NotNull != wantNotNull {
		t.Errorf("column %q: NotNull = %v, want %v", name, f.NotNull, wantNotNull)
	}
}

// assertNoPrimaryKey verifies that a table without a primary key is handled
// gracefully rather than panicking or inventing one.
func assertNoPrimaryKey(t *testing.T, tbl *Table) {
	t.Helper()
	if tbl.PrimaryKey != nil {
		t.Fatalf("PrimaryKey = %q, want nil for a table without a primary key", tbl.PrimaryKey.ColumnName)
	}
	for _, f := range tbl.Fields {
		if f.IsPrimaryKey {
			t.Errorf("column %q marked IsPrimaryKey, but the table declares no primary key", f.ColumnName)
		}
	}
}

// assertPrimaryKey verifies which column is reported as the primary key and
// whether it is auto-incrementing.
func assertPrimaryKey(t *testing.T, tbl *Table, wantName string, wantAuto bool) {
	t.Helper()
	if tbl.PrimaryKey == nil {
		t.Fatalf("PrimaryKey is nil, want %q", wantName)
	}
	if tbl.PrimaryKey.ColumnName != wantName {
		t.Fatalf("PrimaryKey = %q, want %q", tbl.PrimaryKey.ColumnName, wantName)
	}
	if tbl.PrimaryKey.IsAutoIncrment != wantAuto {
		t.Errorf("PrimaryKey %q: IsAutoIncrment = %v, want %v",
			wantName, tbl.PrimaryKey.IsAutoIncrment, wantAuto)
	}
}

// equalStrings reports whether two string slices are identical in order.
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
