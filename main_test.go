package main

import (
	"bytes"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	"github.com/goflower-io/crud/internal/model"
)

// renderService executes the embedded service template for a parsed table.
func renderService(t *testing.T, tbl *model.Table) string {
	t.Helper()
	tpl, err := template.New("service").Funcs(f).Parse(string(serviceTmpl))
	if err != nil {
		t.Fatalf("parse service template: %v", err)
	}
	var buf bytes.Buffer
	if err := tpl.Execute(&buf, tbl); err != nil {
		t.Fatalf("execute service template: %v", err)
	}
	return buf.String()
}

// writeTableSQL writes ddl to a temp .sql file and parses it.
func writeTableSQL(t *testing.T, dialect, ddl string) *model.Table {
	t.Helper()
	p := filepath.Join(t.TempDir(), "table.sql")
	if err := os.WriteFile(p, []byte(ddl), 0o644); err != nil {
		t.Fatalf("write ddl: %v", err)
	}
	var (
		tbl *model.Table
		err error
	)
	switch dialect {
	case "mysql":
		tbl, err = model.MysqlTableE("db", p, "example.com/proj", dialect)
	case "postgres":
		tbl, err = model.PostgresTableE("db", p, "example.com/proj", dialect)
	case "sqlite3":
		tbl, err = model.Sqlite3TableE("db", p, "example.com/proj", dialect)
	default:
		t.Fatalf("unknown dialect %q", dialect)
	}
	if err != nil {
		t.Fatalf("parse %s ddl: %v", dialect, err)
	}
	return tbl
}

// TestServiceTemplateWithoutPrimaryKey guards the no-primary-key code paths:
// the generated service must not reference the Delete RPC (and therefore must
// not import emptypb) and must still be syntactically valid Go.
func TestServiceTemplateWithoutPrimaryKey(t *testing.T) {
	tbl := writeTableSQL(t, "mysql", "CREATE TABLE t (a int NOT NULL, b varchar(10));")
	if tbl.PrimaryKey != nil {
		t.Fatalf("PrimaryKey = %v, want nil", tbl.PrimaryKey)
	}
	out := renderService(t, tbl)

	if _, err := format.Source([]byte(out)); err != nil {
		t.Fatalf("generated service is not valid Go: %v\n%s", err, out)
	}
	if strings.Contains(out, "emptypb") {
		t.Error("generated service imports/uses emptypb without a primary key (Delete is not generated)")
	}
	if strings.Contains(out, "func (s *TServiceImpl) DeleteT(") {
		t.Error("generated service contains DeleteT although the table has no primary key")
	}
	if !strings.Contains(out, "FailedPrecondition") {
		t.Error("generated Update should reject updates for tables without a primary key")
	}
}

// TestServiceTemplateWithPrimaryKey keeps Delete (and emptypb) when a primary
// key exists.
func TestServiceTemplateWithPrimaryKey(t *testing.T) {
	tbl := writeTableSQL(t, "mysql",
		"CREATE TABLE t (id int NOT NULL AUTO_INCREMENT, PRIMARY KEY (id));")
	if tbl.PrimaryKey == nil {
		t.Fatal("PrimaryKey = nil, want a primary key")
	}
	out := renderService(t, tbl)

	if _, err := format.Source([]byte(out)); err != nil {
		t.Fatalf("generated service is not valid Go: %v\n%s", err, out)
	}
	if !strings.Contains(out, "emptypb") {
		t.Error("generated service is missing emptypb although Delete is generated")
	}
	if strings.Contains(out, "FailedPrecondition") {
		t.Error("generated Update should not reject updates when a primary key exists")
	}
}

// TestServiceTemplateTimeImport verifies "time" is only imported when a column
// default actually needs it. PostgreSQL timestamps have no
// IsDefaultCurrentTimestamp, so importing "time" there would be unused and
// break compilation.
func TestServiceTemplateTimeImport(t *testing.T) {
	// ImportTime is true (timestamp column) but no DEFAULT current_timestamp.
	pg := writeTableSQL(t, "postgres", `CREATE TABLE t (
		id serial NOT NULL PRIMARY KEY,
		ctime timestamp NOT NULL DEFAULT now()
	);`)
	if !pg.ImportTime {
		t.Fatal("ImportTime = false, want true for a timestamp column")
	}
	if out := renderService(t, pg); strings.Contains(out, `"time"`) {
		t.Error(`generated service imports "time" although it is never used`)
	}

	// MySQL CURRENT_TIMESTAMP default does need the current time.
	mysql := writeTableSQL(t, "mysql", "CREATE TABLE t (\n"+
		"  id int NOT NULL PRIMARY KEY,\n"+
		"  ctime datetime NOT NULL DEFAULT CURRENT_TIMESTAMP\n"+
		");")
	out := renderService(t, mysql)
	if !strings.Contains(out, "timestamppb.") {
		t.Error("generated Create does not fill a DEFAULT CURRENT_TIMESTAMP column")
	}
	if _, err := format.Source([]byte(out)); err != nil {
		t.Fatalf("generated service is not valid Go: %v\n%s", err, out)
	}
}
