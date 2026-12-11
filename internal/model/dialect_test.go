package model

import "testing"

// dialectCase describes the same logical table expressed in each dialect.
type dialectCase struct {
	name     string
	ddl      string
	parse    func(t *testing.T, ddl string) *Table
	wantPK   string
	wantAuto bool
}

var dialects = []struct {
	name  string
	parse func(t *testing.T, ddl string) *Table
}{
	{"mysql", func(t *testing.T, ddl string) *Table { return mustMysql(t, ddl) }},
	{"postgres", func(t *testing.T, ddl string) *Table { return mustPostgres(t, ddl) }},
	{"sqlite3", func(t *testing.T, ddl string) *Table { return mustSqlite(t, ddl) }},
}

// TestDialectConsistencyNoPrimaryKey verifies every dialect copes with a table
// that has no primary key: no panic, PrimaryKey nil, columns parsed.
func TestDialectConsistencyNoPrimaryKey(t *testing.T) {
	ddls := map[string]string{
		"mysql":    "CREATE TABLE t (a int NOT NULL, b varchar(64) NOT NULL, c text);",
		"postgres": `CREATE TABLE t (a int NOT NULL, b varchar(64) NOT NULL, c text);`,
		"sqlite3":  `CREATE TABLE t (a integer NOT NULL, b text NOT NULL, c text);`,
	}
	for _, d := range dialects {
		t.Run(d.name, func(t *testing.T) {
			tbl := d.parse(t, ddls[d.name])
			assertNoPrimaryKey(t, tbl)
			if len(tbl.Fields) != 3 {
				t.Fatalf("got %d columns, want 3", len(tbl.Fields))
			}
			// Common contract shared by all dialacts.
			if tbl.TableName != "t" {
				t.Errorf("TableName = %q, want t", tbl.TableName)
			}
			if tbl.PackageName != "t" {
				t.Errorf("PackageName = %q, want t", tbl.PackageName)
			}
			if len(tbl.GenerateWhereCol) != len(tbl.Fields) {
				t.Errorf("GenerateWhereCol = %d, want %d", len(tbl.GenerateWhereCol), len(tbl.Fields))
			}
			for _, f := range tbl.Fields {
				if f.ProtoType == "" {
					t.Errorf("column %q has empty ProtoType", f.ColumnName)
				}
				if f.GoColumnName == "" {
					t.Errorf("column %q has empty GoColumnName", f.ColumnName)
				}
			}
		})
	}
}

// TestDialectConsistencyStringAndIntTypes verifies the same logical column
// types map to the same Go types across dialects.
func TestDialectConsistencyStringAndIntTypes(t *testing.T) {
	ddls := map[string]string{
		// text/varchar -> string, integer -> int64 everywhere.
		"mysql":    "CREATE TABLE t (id int NOT NULL PRIMARY KEY, s varchar(32) NOT NULL, n int NOT NULL);",
		"postgres": `CREATE TABLE t (id int NOT NULL PRIMARY KEY, s varchar(32) NOT NULL, n int NOT NULL);`,
		"sqlite3":  `CREATE TABLE t (id integer NOT NULL PRIMARY KEY, s text NOT NULL, n integer NOT NULL);`,
	}
	for _, d := range dialects {
		t.Run(d.name, func(t *testing.T) {
			tbl := d.parse(t, ddls[d.name])
			assertColumn(t, tbl, "s", "string", "string", true)
			assertColumn(t, tbl, "n", "int64", "int64", true)
			assertColumn(t, tbl, "id", "int64", "int64", true)
		})
	}
}

// TestDialectPrimaryKeyDetection verifies each dialect detects an
// auto-increment primary key and marks it as such.
func TestDialectPrimaryKeyDetection(t *testing.T) {
	cases := []struct {
		dialect string
		ddl     string
	}{
		{"mysql", "CREATE TABLE t (id int NOT NULL AUTO_INCREMENT, PRIMARY KEY (id));"},
		{"postgres", `CREATE TABLE t (id serial NOT NULL, PRIMARY KEY (id));`},
		{"sqlite3", `CREATE TABLE t (id integer NOT NULL, PRIMARY KEY (id));`},
	}
	for _, c := range cases {
		t.Run(c.dialect, func(t *testing.T) {
			var tbl *Table
			switch c.dialect {
			case "mysql":
				tbl = mustMysql(t, c.ddl)
			case "postgres":
				tbl = mustPostgres(t, c.ddl)
			case "sqlite3":
				tbl = mustSqlite(t, c.ddl)
			}
			assertPrimaryKey(t, tbl, "id", true)
		})
	}
}

// TestDialectCompositePrimaryKeyRejectedAll verifies composite primary keys are
// rejected uniformly across all three dialects.
func TestDialectCompositePrimaryKeyRejectedAll(t *testing.T) {
	ddls := map[string]string{
		"mysql":    "CREATE TABLE t (a int NOT NULL, b int NOT NULL, PRIMARY KEY (a, b));",
		"postgres": `CREATE TABLE t (a int NOT NULL, b int NOT NULL, PRIMARY KEY (a, b));`,
		"sqlite3":  `CREATE TABLE t (a integer NOT NULL, b integer NOT NULL, PRIMARY KEY (a, b));`,
	}
	parsers := map[string]func(db, path, rel, dialect string) (*Table, error){
		"mysql":    MysqlTableE,
		"postgres": PostgresTableE,
		"sqlite3":  Sqlite3TableE,
	}
	for name, parse := range parsers {
		t.Run(name, func(t *testing.T) {
			if _, err := parse("db", writeDDL(t, ddls[name]), "", name); err == nil {
				t.Fatal("expected an error for a composite primary key, got nil")
			}
		})
	}
}

// TestDialectRelativePathAndDatabase verifies bookkeeping fields are carried
// through by every dialect.
func TestDialectRelativePathAndDatabase(t *testing.T) {
	parsers := map[string]struct {
		ddl  string
		call func(db, path, rel, dialect string) (*Table, error)
	}{
		"mysql":    {"CREATE TABLE t (a int PRIMARY KEY);", MysqlTableE},
		"postgres": {`CREATE TABLE t (a int PRIMARY KEY);`, PostgresTableE},
		"sqlite3":  {`CREATE TABLE t (a integer PRIMARY KEY);`, Sqlite3TableE},
	}
	for name, c := range parsers {
		t.Run(name, func(t *testing.T) {
			tbl, err := c.call("mydb", writeDDL(t, c.ddl), "svc/model", name)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if tbl.Database != "mydb" {
				t.Errorf("Database = %q, want mydb", tbl.Database)
			}
			if tbl.RelativePath != "svc/model" {
				t.Errorf("RelativePath = %q, want svc/model", tbl.RelativePath)
			}
			if tbl.Dialect != name {
				t.Errorf("Dialect = %q, want %q", tbl.Dialect, name)
			}
		})
	}
}
