package model

import "testing"

// TestSqliteBasicTable covers a conventional SQLite table with a table-level
// primary key on an integer column.
func TestSqliteBasicTable(t *testing.T) {
	ddl := `
CREATE TABLE "user" (
    "id" integer NOT NULL,
    "name" text NOT NULL,
    "age" integer NOT NULL,
    "ctime" integer NOT NULL,
    PRIMARY KEY ("id")
);`

	tbl := mustSqlite(t, ddl)
	if tbl.TableName != "user" {
		t.Errorf("TableName = %q, want user", tbl.TableName)
	}
	if tbl.GoTableName != "User" {
		t.Errorf("GoTableName = %q, want User", tbl.GoTableName)
	}
	if got, want := colNames(tbl), []string{"id", "name", "age", "ctime"}; !equalStrings(got, want) {
		t.Fatalf("columns = %v, want %v", got, want)
	}
	// An INTEGER PRIMARY KEY is an alias for rowid and auto-increments.
	assertPrimaryKey(t, tbl, "id", true)
	assertColumn(t, tbl, "name", "string", "string", true)
	assertColumn(t, tbl, "age", "int64", "int64", true)
}

// TestSqliteWithoutPrimaryKey covers the "no primary key" case.
func TestSqliteWithoutPrimaryKey(t *testing.T) {
	cases := map[string]string{
		"plain":            `CREATE TABLE t (a integer NOT NULL, b text);`,
		"nullable":         `CREATE TABLE t (a integer, b text);`,
		"unique but no pk": `CREATE TABLE t (a integer NOT NULL, b text, UNIQUE (a));`,
		"defaults only":    `CREATE TABLE t (a integer DEFAULT 0, b text DEFAULT 'x');`,
	}
	for name, ddl := range cases {
		t.Run(name, func(t *testing.T) {
			tbl := mustSqlite(t, ddl)
			assertNoPrimaryKey(t, tbl)
			if len(tbl.GenerateWhereCol) != len(tbl.Fields) {
				t.Errorf("GenerateWhereCol = %d, want %d", len(tbl.GenerateWhereCol), len(tbl.Fields))
			}
		})
	}
}

// TestSqliteAutoincrementKeyword verifies that every valid spelling of a rowid
// alias primary key is recognised as auto-incrementing.
//
// SQLite type names are case-insensitive, so `INTEGER PRIMARY KEY` must behave
// exactly like `integer PRIMARY KEY`. INT is also a rowid alias. This test
// guards against case-sensitive substring matching, which previously left
// `INTEGER PRIMARY KEY AUTOINCREMENT` (the form produced by most schema dumps)
// marked as non-auto-increment.
func TestSqliteAutoincrementKeyword(t *testing.T) {
	cases := map[string]string{
		"lowercase inline":      `CREATE TABLE t (id integer NOT NULL PRIMARY KEY AUTOINCREMENT, n text);`,
		"uppercase inline":      `CREATE TABLE t (id INTEGER PRIMARY KEY AUTOINCREMENT, n text);`,
		"mixed case inline":     `CREATE TABLE t (id Integer NOT NULL PRIMARY KEY, n text);`,
		"uppercase table pk":    `CREATE TABLE t (id INTEGER NOT NULL, n text, PRIMARY KEY (id));`,
		"uppercase no not null": `CREATE TABLE t (id INTEGER PRIMARY KEY, n text);`,
		"int alias":             `CREATE TABLE t (id int PRIMARY KEY AUTOINCREMENT, n text);`,
		"extra spaces":          `CREATE TABLE t (id   INTEGER   PRIMARY KEY   AUTOINCREMENT , n text);`,
	}
	for name, ddl := range cases {
		t.Run(name, func(t *testing.T) {
			tbl := mustSqlite(t, ddl)
			assertPrimaryKey(t, tbl, "id", true)
			if tbl.PrimaryKey.GoColumnType != "int64" {
				t.Errorf("GoColumnType = %q, want int64", tbl.PrimaryKey.GoColumnType)
			}
		})
	}
}

// TestSqliteRowIDTypeNotAutoIncrement documents that non-rowid integer
// spellings do not auto-increment in SQLite.
func TestSqliteRowIDTypeNotAutoIncrement(t *testing.T) {
	cases := map[string]string{
		"bigint pk":  `CREATE TABLE t (id bigint NOT NULL, n text, PRIMARY KEY (id));`,
		"int(11) pk": `CREATE TABLE t (id int(11) NOT NULL, n text, PRIMARY KEY (id));`,
	}
	for name, ddl := range cases {
		t.Run(name, func(t *testing.T) {
			tbl := mustSqlite(t, ddl)
			if tbl.PrimaryKey == nil {
				t.Fatal("PrimaryKey is nil, want a primary key")
			}
			if tbl.PrimaryKey.IsAutoIncrment {
				t.Errorf("IsAutoIncrment = true, want false for %q", tbl.PrimaryKey.DataType)
			}
		})
	}
}

// TestSqliteAlertChannelRealWorld reproduces the alert_channel schema that
// exposed the uppercase INTEGER bug end to end.
func TestSqliteAlertChannelRealWorld(t *testing.T) {
	ddl := `CREATE TABLE IF NOT EXISTS alert_channel (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,          -- 主键
    name        TEXT    NOT NULL,
    type        TEXT    NOT NULL DEFAULT 'webhook',
    url         TEXT    NOT NULL,
    method      TEXT    DEFAULT 'POST',
    headers     TEXT    DEFAULT '{}',
    secret      TEXT    DEFAULT '',
    enabled     INTEGER DEFAULT 1,
    description TEXT    DEFAULT '',
    last_used_at INTEGER DEFAULT 0,
    created_by  TEXT    DEFAULT '',
    created_at  INTEGER DEFAULT (CAST(strftime('%s', 'now') AS INTEGER)),
    updated_at  INTEGER DEFAULT (CAST(strftime('%s', 'now') AS INTEGER)),
    UNIQUE (name)
);`

	tbl := mustSqlite(t, ddl)
	if tbl.TableName != "alert_channel" {
		t.Errorf("TableName = %q, want alert_channel", tbl.TableName)
	}
	if tbl.GoTableName != "AlertChannel" {
		t.Errorf("GoTableName = %q, want AlertChannel", tbl.GoTableName)
	}
	assertPrimaryKey(t, tbl, "id", true)
	if got := tbl.PrimaryKey.GoColumnType; got != "int64" {
		t.Errorf("primary key GoColumnType = %q, want int64", got)
	}

	// Non-primary-key INTEGER columns must not be auto-increment.
	for _, name := range []string{"enabled", "last_used_at", "created_at", "updated_at"} {
		f := fieldByName(tbl, name)
		if f == nil {
			t.Fatalf("column %q not found", name)
		}
		if f.GoColumnType != "int64" {
			t.Errorf("column %q: GoColumnType = %q, want int64", name, f.GoColumnType)
		}
		if f.IsAutoIncrment {
			t.Errorf("column %q: IsAutoIncrment = true, want false", name)
		}
	}
	if len(tbl.Fields) != 13 {
		t.Fatalf("got %d columns, want 13", len(tbl.Fields))
	}
}

// TestSqliteNonAutoIncrementPrimaryKey covers primary keys that do not
// auto-increment (TEXT keys, or INTEGER keys that are not rowid aliases).
func TestSqliteNonAutoIncrementPrimaryKey(t *testing.T) {
	cases := map[string]string{
		"text pk": `CREATE TABLE t (code text NOT NULL, n text, PRIMARY KEY (code));`,
		"real pk": `CREATE TABLE t (code real NOT NULL, n text, PRIMARY KEY (code));`,
	}
	for name, ddl := range cases {
		t.Run(name, func(t *testing.T) {
			tbl := mustSqlite(t, ddl)
			if tbl.PrimaryKey == nil {
				t.Fatal("PrimaryKey is nil, want a primary key")
			}
			if tbl.PrimaryKey.IsAutoIncrment {
				t.Error("IsAutoIncrment = true, want false")
			}
		})
	}
}

// TestSqliteCompositePrimaryKeyRejected documents that composite primary keys
// are rejected, matching the MySQL and PostgreSQL behaviour.
func TestSqliteCompositePrimaryKeyRejected(t *testing.T) {
	ddl := `CREATE TABLE t (a integer NOT NULL, b integer NOT NULL, PRIMARY KEY (a, b));`
	if _, err := Sqlite3TableE("db", writeDDL(t, ddl), "", "sqlite3"); err == nil {
		t.Fatal("expected an error for a composite primary key, got nil")
	}
}

// TestSqliteColumnTypes exercises the SQLite type mapping table.
func TestSqliteColumnTypes(t *testing.T) {
	cases := []struct {
		colType  string
		wantGo   string
		wantProt string
	}{
		{"integer", "int64", "int64"},
		{"text", "string", "string"},
		{"real", "float32", "float"},
		{"blob", "[]byte", "bytes"},
	}
	for _, c := range cases {
		t.Run(c.colType, func(t *testing.T) {
			ddl := `CREATE TABLE t (id integer NOT NULL PRIMARY KEY, c ` + c.colType + `);`
			tbl := mustSqlite(t, ddl)
			assertColumn(t, tbl, "c", c.wantGo, c.wantProt, false)
		})
	}
}

// TestSqliteTableNameVariants covers quoting and IF NOT EXISTS.
func TestSqliteTableNameVariants(t *testing.T) {
	cases := map[string]struct{ ddl, wantTable, wantGo string }{
		"quoted":        {`CREATE TABLE "user_info" ("id" integer PRIMARY KEY);`, "user_info", "UserInfo"},
		"unquoted":      {`CREATE TABLE orders (id integer PRIMARY KEY);`, "orders", "Orders"},
		"if not exists": {`CREATE TABLE IF NOT EXISTS t1 (id integer PRIMARY KEY);`, "t1", "T1"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			tbl := mustSqlite(t, c.ddl)
			if tbl.TableName != c.wantTable {
				t.Errorf("TableName = %q, want %q", tbl.TableName, c.wantTable)
			}
			if tbl.GoTableName != c.wantGo {
				t.Errorf("GoTableName = %q, want %q", tbl.GoTableName, c.wantGo)
			}
		})
	}
}

// TestSqliteErrors verifies invalid input returns errors instead of exiting.
func TestSqliteErrors(t *testing.T) {
	cases := map[string]string{
		"not ddl":      `SELECT 1;`,
		"empty":        ``,
		"syntax error": `CREATE TABLE (;`,
	}
	for name, ddl := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Sqlite3TableE("db", writeDDL(t, ddl), "", "sqlite3"); err == nil {
				t.Fatal("expected an error, got nil")
			}
		})
	}
}

// TestSqliteMissingFile verifies a missing file is reported as an error.
func TestSqliteMissingFile(t *testing.T) {
	if _, err := Sqlite3TableE("db", "/nonexistent/definitely/missing.sql", "", "sqlite3"); err == nil {
		t.Fatal("expected an error for a missing file, got nil")
	}
}

// mustSqlite parses SQLite DDL and fails the test on error.
func mustSqlite(t *testing.T, ddl string) *Table {
	t.Helper()
	tbl, err := Sqlite3TableE("testdb", writeDDL(t, ddl), "rel/path", "sqlite3")
	if err != nil {
		t.Fatalf("Sqlite3TableE(%q): %v", ddl, err)
	}
	if tbl == nil {
		t.Fatal("Sqlite3TableE returned nil table")
	}
	return tbl
}
