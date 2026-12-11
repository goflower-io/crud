package model

import (
	"testing"
)

// TestMysqlBasicTable covers a conventional MySQL table with an
// auto-increment primary key declared inline.
func TestMysqlBasicTable(t *testing.T) {
	ddl := "CREATE TABLE `user` (\n" +
		"  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT COMMENT '主键',\n" +
		"  `name` varchar(64) NOT NULL COMMENT '名称',\n" +
		"  `age` int(11) DEFAULT NULL,\n" +
		"  PRIMARY KEY (`id`)\n" +
		") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='用户表';"

	tbl := mustMysql(t, ddl)
	if tbl.TableName != "user" {
		t.Errorf("TableName = %q, want user", tbl.TableName)
	}
	if tbl.GoTableName != "User" {
		t.Errorf("GoTableName = %q, want User", tbl.GoTableName)
	}
	if tbl.PackageName != "user" {
		t.Errorf("PackageName = %q, want user", tbl.PackageName)
	}
	if got, want := colNames(tbl), []string{"id", "name", "age"}; !equalStrings(got, want) {
		t.Fatalf("columns = %v, want %v", got, want)
	}
	assertPrimaryKey(t, tbl, "id", true)

	// unsigned bigint maps to uint64 before the int-normalisation step.
	assertColumn(t, tbl, "id", "int64", "int64", true)
	assertColumn(t, tbl, "name", "string", "string", true)
	assertColumn(t, tbl, "age", "int64", "int64", false)

	if got := fieldByName(tbl, "id").ColumnComment; got != "主键" {
		t.Errorf("id comment = %q, want 主键", got)
	}
	if got := fieldByName(tbl, "name").ColumnComment; got != "名称" {
		t.Errorf("name comment = %q, want 名称", got)
	}
}

// TestMysqlWithoutPrimaryKey covers the "no auto-increment primary key" case:
// the table must parse and leave PrimaryKey nil instead of failing.
func TestMysqlWithoutPrimaryKey(t *testing.T) {
	cases := map[string]string{
		"plain columns":      "CREATE TABLE t (a int NOT NULL, b varchar(10));",
		"nullable no pk":     "CREATE TABLE t (a int, b text);",
		"unique but no pk":   "CREATE TABLE t (a int NOT NULL, b varchar(10), UNIQUE KEY uk_a (a));",
		"index but no pk":    "CREATE TABLE t (a int, b int, KEY ix_a (a));",
		"only default value": "CREATE TABLE t (a int NOT NULL DEFAULT 0, b datetime DEFAULT CURRENT_TIMESTAMP);",
	}
	for name, ddl := range cases {
		t.Run(name, func(t *testing.T) {
			tbl := mustMysql(t, ddl)
			assertNoPrimaryKey(t, tbl)
			if len(tbl.Fields) == 0 {
				t.Fatal("no columns parsed")
			}
			// GenerateWhereCol must stay usable (templates iterate it).
			if len(tbl.GenerateWhereCol) != len(tbl.Fields) {
				t.Errorf("GenerateWhereCol = %d cols, want %d", len(tbl.GenerateWhereCol), len(tbl.Fields))
			}
		})
	}
}

// TestMysqlNoPrimaryKeyKeepsTypes ensures the "no pk" path does not degrade
// column type mapping.
func TestMysqlNoPrimaryKeyKeepsTypes(t *testing.T) {
	tbl := mustMysql(t, "CREATE TABLE t (a int NOT NULL, b varchar(10) NOT NULL, c text);")
	assertColumn(t, tbl, "a", "int64", "int64", true)
	assertColumn(t, tbl, "b", "string", "string", true)
	assertColumn(t, tbl, "c", "string", "string", false)
	assertNoPrimaryKey(t, tbl)
}

// TestMysqlInlinePrimaryKey verifies a primary key declared on the column
// itself (no table-level PRIMARY KEY clause) is detected.
func TestMysqlInlinePrimaryKey(t *testing.T) {
	tbl := mustMysql(t, "CREATE TABLE t (id int NOT NULL AUTO_INCREMENT PRIMARY KEY, n varchar(10));")
	assertPrimaryKey(t, tbl, "id", true)
}

// TestMysqlNonAutoIncrementPrimaryKey covers a primary key without
// AUTO_INCREMENT (the "no auto-increment pk" case where a pk does exist).
func TestMysqlNonAutoIncrementPrimaryKey(t *testing.T) {
	cases := map[string]string{
		"varchar pk": "CREATE TABLE t (code varchar(32) NOT NULL, n text, PRIMARY KEY (code));",
		"int pk":     "CREATE TABLE t (id int NOT NULL, n text, PRIMARY KEY (id));",
		"uuid pk":    "CREATE TABLE t (id char(36) NOT NULL, n text, PRIMARY KEY (id));",
	}
	for name, ddl := range cases {
		t.Run(name, func(t *testing.T) {
			tbl := mustMysql(t, ddl)
			if tbl.PrimaryKey == nil {
				t.Fatal("PrimaryKey is nil, want a primary key")
			}
			if tbl.PrimaryKey.IsAutoIncrment {
				t.Errorf("IsAutoIncrment = true, want false")
			}
		})
	}
}

// TestMysqlCompositePrimaryKeyRejected documents that a composite primary key
// is rejected (the generator only supports single-column keys).
func TestMysqlCompositePrimaryKeyRejected(t *testing.T) {
	ddl := "CREATE TABLE t (a int NOT NULL, b int NOT NULL, PRIMARY KEY (a, b));"
	if _, err := MysqlTableE("db", writeDDL(t, ddl), "", "mysql"); err == nil {
		t.Fatal("expected an error for a composite primary key, got nil")
	}
}

// TestMysqlColumnTypes exercises the MySQL type mapping table.
func TestMysqlColumnTypes(t *testing.T) {
	cases := []struct {
		colType  string
		wantGo   string
		wantProt string
	}{
		{"int", "int64", "int64"},
		{"tinyint(4)", "int64", "int64"},
		{"tinyint(1)", "bool", "bool"},
		{"smallint", "int64", "int64"},
		{"mediumint", "int64", "int64"},
		{"bigint", "int64", "int64"},
		{"varchar(64)", "string", "string"},
		{"char(4)", "string", "string"},
		{"text", "string", "string"},
		{"longtext", "string", "string"},
		{"json", "string", "string"},
		{"float", "float32", "float"},
		{"double", "float64", "double"},
		{"decimal(10,2)", "float64", "double"},
		{"datetime", "time.Time", "google.protobuf.Timestamp"},
		{"timestamp", "time.Time", "google.protobuf.Timestamp"},
		{"date", "time.Time", "google.protobuf.Timestamp"},
		{"time", "string", "string"},
		{"year", "string", "string"},
		{"varbinary(16)", "[]byte", "bytes"},
		{"blob", "[]byte", "bytes"},
		{"bit(1)", "[]byte", "bytes"},
		{"bool", "bool", "bool"},
	}
	for _, c := range cases {
		t.Run(c.colType, func(t *testing.T) {
			ddl := "CREATE TABLE t (id int NOT NULL PRIMARY KEY, c " + c.colType + ");"
			tbl := mustMysql(t, ddl)
			assertColumn(t, tbl, "c", c.wantGo, c.wantProt, false)
		})
	}
}

// TestMysqlTimeColumnsSetImportTime verifies ImportTime is derived from the
// presence of time.Time columns.
func TestMysqlTimeColumnsSetImportTime(t *testing.T) {
	withTime := mustMysql(t, "CREATE TABLE t (id int NOT NULL PRIMARY KEY, c datetime);")
	if !withTime.ImportTime {
		t.Error("ImportTime = false, want true when a datetime column exists")
	}
	withoutTime := mustMysql(t, "CREATE TABLE t (id int NOT NULL PRIMARY KEY, c int);")
	if withoutTime.ImportTime {
		t.Error("ImportTime = true, want false when no time column exists")
	}
}

// TestMysqlDateTimeDefaultsToCurrentTimestamp verifies CURRENT_TIMESTAMP
// defaults are flagged.
func TestMysqlDateTimeDefaultsToCurrentTimestamp(t *testing.T) {
	ddl := "CREATE TABLE t (\n" +
		"  id int NOT NULL PRIMARY KEY,\n" +
		"  ctime datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,\n" +
		"  mtime datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP\n" +
		");"
	tbl := mustMysql(t, ddl)
	for _, name := range []string{"ctime", "mtime"} {
		if f := fieldByName(tbl, name); f == nil || !f.IsDefaultCurrentTimestamp {
			t.Errorf("%s: IsDefaultCurrentTimestamp = false, want true", name)
		}
	}
}

// TestMysqlTableNameVariants covers quoting and IF NOT EXISTS.
func TestMysqlTableNameVariants(t *testing.T) {
	cases := map[string]struct{ ddl, wantTable, wantGo string }{
		"backtick":       {"CREATE TABLE `user_info` (`id` int NOT NULL PRIMARY KEY);", "user_info", "UserInfo"},
		"if not exists":  {"CREATE TABLE IF NOT EXISTS t1 (id int NOT NULL PRIMARY KEY);", "t1", "T1"},
		"plain":          {"CREATE TABLE orders (id int NOT NULL PRIMARY KEY);", "orders", "Orders"},
		"with db prefix": {"CREATE TABLE `mydb`.`t2` (id int NOT NULL PRIMARY KEY);", "t2", "T2"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			tbl := mustMysql(t, c.ddl)
			if tbl.TableName != c.wantTable {
				t.Errorf("TableName = %q, want %q", tbl.TableName, c.wantTable)
			}
			if tbl.GoTableName != c.wantGo {
				t.Errorf("GoTableName = %q, want %q", tbl.GoTableName, c.wantGo)
			}
		})
	}
}

// TestMysqlColumnAnnotations verifies the "--col:'...'" annotation comments are
// applied to generated columns.
func TestMysqlColumnAnnotations(t *testing.T) {
	ddl := "-- --id:'ID|number|validate:\"gt 0\"'\n" +
		"-- --status:'状态|select|validate:\"oneof=1 2\"|1:启用 2:禁用'\n" +
		"CREATE TABLE t (\n" +
		"  id int NOT NULL PRIMARY KEY,\n" +
		"  status int NOT NULL\n" +
		");"
	tbl := mustMysql(t, ddl)

	id := fieldByName(tbl, "id")
	if id == nil {
		t.Fatal("column id not found")
	}
	if id.GoTags == "" {
		t.Error("id GoTags is empty, want annotation tags")
	}
	if id.HTMLInputType != "number" {
		t.Errorf("id HTMLInputType = %q, want number", id.HTMLInputType)
	}

	status := fieldByName(tbl, "status")
	if status == nil {
		t.Fatal("column status not found")
	}
	if len(status.EnumValues) != 2 || status.EnumValues[1] != "启用" || status.EnumValues[2] != "禁用" {
		t.Errorf("status EnumValues = %v, want map[1:启用 2:禁用]", status.EnumValues)
	}
}

// TestMysqlErrors verifies invalid input returns errors instead of exiting.
func TestMysqlErrors(t *testing.T) {
	cases := map[string]string{
		"not ddl":        "SELECT 1;",
		"empty":          "",
		"syntax error":   "CREATE TABLE (;",
		"no parentheses": "CREATE TABLE t;",
	}
	for name, ddl := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := MysqlTableE("db", writeDDL(t, ddl), "", "mysql"); err == nil {
				t.Fatal("expected an error, got nil")
			}
		})
	}
}

// TestMysqlMissingFile verifies a missing file is reported as an error.
func TestMysqlMissingFile(t *testing.T) {
	if _, err := MysqlTableE("db", "/nonexistent/definitely/missing.sql", "", "mysql"); err == nil {
		t.Fatal("expected an error for a missing file, got nil")
	}
}

// mustMysql parses MySQL DDL and fails the test on error.
func mustMysql(t *testing.T, ddl string) *Table {
	t.Helper()
	tbl, err := MysqlTableE("testdb", writeDDL(t, ddl), "rel/path", "mysql")
	if err != nil {
		t.Fatalf("MysqlTableE(%q): %v", ddl, err)
	}
	if tbl == nil {
		t.Fatal("MysqlTableE returned nil table")
	}
	return tbl
}
