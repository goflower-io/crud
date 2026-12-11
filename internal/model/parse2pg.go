package model

import (
	"errors"
	"log"
	"os"
	"strings"

	// pg_query_go supplies the protobuf parse-tree types (ParseResult,
	// CreateStmt, ConstrType...). Only its types are used, never its cgo
	// entry points.
	pg_query "github.com/pganalyze/pg_query_go/v6"
	// go-pgquery is the pure-Go (WebAssembly/wazero) build of libpg_query and a
	// drop-in replacement for pg_query_go's Parse. Using it instead of the cgo
	// implementation keeps the generator buildable on Windows and any other
	// platform without a C toolchain.
	pgquery "github.com/wasilibs/go-pgquery"
)

// PostgresTable parses a PostgreSQL CREATE TABLE DDL file into a *Table.
// Parse failures are fatal; use PostgresTableE when the caller needs to handle
// errors programmatically (for example in tests).
func PostgresTable(db, path, relative string, dialect string) *Table {
	tbl, err := PostgresTableE(db, path, relative, dialect)
	if err != nil {
		log.Fatal(err)
	}
	return tbl
}

// PostgresTableE is the error-returning variant of PostgresTable.
func PostgresTableE(db, path, relative string, dialect string) (*Table, error) {
	sqlstr, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p, err := pgquery.Parse(string(sqlstr))
	if err != nil {
		return nil, err
	}
	if len(p.GetStmts()) < 1 {
		return nil, errors.New("not have a table stmt")
	}
	st := p.GetStmts()[0].GetStmt().GetCreateStmt()
	if st == nil {
		return nil, errors.New("not have a create table stmt")
	}

	tableName := st.GetRelation().GetRelname()
	schemaName := st.GetRelation().GetSchemaname()
	gotableName := GoCamelCase(tableName)
	mytable := &Table{
		Database:    db,
		SchemaName:  schemaName,
		TableName:   tableName,
		GoTableName: gotableName,
		PackageName: strings.ToLower(gotableName),
		Dialect:     dialect,
	}
	annotations := GetColumnAnnotations(string(sqlstr))
	columns, err := PostgresColumn(st, annotations)
	if err != nil {
		return nil, err
	}
	if len(columns) <= 0 {
		return nil, errNoColumns
	}
	mytable.Fields = columns
	for _, v := range columns {
		if v.IsPrimaryKey && mytable.PrimaryKey == nil {
			mytable.PrimaryKey = v
		}
		if v.GoColumnType == "time.Time" {
			mytable.ImportTime = true
		}
		if v.IsPostgresArray {
			mytable.HasPostgresArray = true
		}
		v.ProtoType = GoTypeToProtoType(v.GoColumnType)
	}

	mytable.GenerateWhereCol = mytable.Fields
	mytable.RelativePath = relative

	return mytable, nil
}

func PostgresColumn(ddl *pg_query.CreateStmt, annotations map[string]*ColumnAnnotation) ([]*Column, error) {
	res := []*Column{}
	for k, vv := range ddl.GetTableElts() {
		v := vv.GetColumnDef()
		if v == nil {
			continue
		}
		var notNull bool
		var autoIncrement bool
		var primaryKey bool
		var comment string
		// libpg_query records NOT NULL as a CONSTR_NOTNULL constraint entry;
		// ColumnDef.IsNotNull is not populated by the parser.
		notNull = v.GetIsNotNull()
		var columnType string
		names := v.GetTypeName().GetNames()
		if len(names) < 1 {
			return nil, errors.New("not type names")
		}
		columnType = names[len(names)-1].GetString_().GetSval()

		if strings.Contains(columnType, "serial") {
			autoIncrement = true
		}
		arrayDime := len(v.GetTypeName().GetArrayBounds())
		for _, v2 := range v.GetConstraints() {
			con := v2.GetConstraint()
			switch con.GetContype() {
			case pg_query.ConstrType_CONSTR_NOTNULL:
				notNull = true
			case pg_query.ConstrType_CONSTR_PRIMARY:
				primaryKey = true
				// PRIMARY KEY implies NOT NULL in PostgreSQL.
				notNull = true
			case pg_query.ConstrType_CONSTR_IDENTITY:
				// GENERATED {ALWAYS|BY DEFAULT} AS IDENTITY behaves like an
				// auto-increment column and is treated as such.
				autoIncrement = true
			}
		}
		c := &Column{
			OrdinalPosition:           k,
			ColumnName:                v.GetColname(),
			DataType:                  columnType,
			ColumnType:                "",
			ColumnComment:             comment,
			NotNull:                   notNull,
			IsPrimaryKey:              primaryKey,
			IsAutoIncrment:            autoIncrement,
			IsDefaultCurrentTimestamp: false,
			GoColumnName:              "",
			GoColumnType:              "",
			BigType:                   0,
			GoConditionType:           "",
			HTMLInputType:             "text",
		}
		if anno, ok := annotations[c.ColumnName]; ok {
			c.GoTags = anno.GoTags
			if anno.HTMLInputType != "" {
				c.HTMLInputType = anno.HTMLInputType
			}
			c.EnumValues = anno.SelectEnum
		}
		if arrayDime == 1 {
			c.IsPostgresArray = true
		}
		c.GoColumnName = GoCamelCase(c.ColumnName)
		c.GoColumnType, c.BigType = PostgresToGoFieldType(c.DataType, arrayDime)
		// Normalise integer widths (including slice element types) to 64-bit.
		c.GoColumnType = normalizeIntType(c.GoColumnType)
		c.GoConditionType = c.GoColumnType
		if c.BigType == bigtypeCompareTime {
			c.GoConditionType = "string"
		}
		res = append(res, c)

	}
	var primaryKey string
	// Table-level PRIMARY KEY clauses live in TableElts as Constraint nodes;
	// CreateStmt.Constraints is empty for CREATE TABLE.
	for _, e := range ddl.GetTableElts() {
		c := e.GetConstraint()
		if c == nil || c.GetContype() != pg_query.ConstrType_CONSTR_PRIMARY {
			continue
		}
		if len(c.GetKeys()) > 1 {
			return nil, errors.New("primary key is not single column")
		}
		if len(c.GetKeys()) == 1 {
			primaryKey = c.GetKeys()[0].GetString_().GetSval()
		}
	}
	for _, v := range res {
		if v.ColumnName == primaryKey {
			v.IsPrimaryKey = true
		}
		v.ProtoType = GoTypeToProtoType(v.GoColumnType)
	}
	return res, nil
}

func PostgresToGoFieldType(dt string, arrayDime int) (string, int) {
	var typ string
	var gtp int
	switch dt {
	case "bit", "bit varying":
		typ = "[]byte"
		gtp = bigtypeCompareBit
	case "bool", "boolean":
		typ = "bool"
	case "char", "bpchar", "varchar", "character", "character varying":
		typ = "string"
		gtp = bigtypeCompareString
	case "text", "json":
		typ = "string"
	case "tinyint":
		typ = "int32"
		gtp = bigtypeCompare
	case "smallint", "int2", "serial2", "smallserial":
		typ = "int32"
		gtp = bigtypeCompare
	case "int4", "int", "integer", "serial4", "serial":
		typ = "int32"
		gtp = bigtypeCompare
	case "bigint", "int8", "bigserial", "bigserial8":
		typ = "int64"
		gtp = bigtypeCompare
	case "float", "real", "float4":
		typ = "float32"
		gtp = bigtypeCompare
	case "decimal", "decimal(10,2)", "double", "double precision", "float8", "numeric", "money":
		typ = "float64"
		gtp = bigtypeCompare
	case "binary", "varbinary", "bytea":
		typ = "[]byte"
		gtp = bigtypeCompare
	case "tinyblob", "blob", "mediumblob", "longblob":
		typ = "[]byte"
	case "timestamp", "timestamp without time zone", "timestamp with time zone",
		"timestamptz", "datetime", "date":
		typ = "time.Time"
		gtp = bigtypeCompareTime
	case "time", "time without time zone", "time with time zone", "timetz",
		"year", "enum", "set":
		typ = "string"
		gtp = bigtypeCompare
	case "jsonb", "uuid", "inet", "cidr", "macaddr", "xml", "interval":
		typ = "string"
	default:
		typ = "UNKNOWN"
	}
	if arrayDime >= 1 {
		// Multi-dimensional PostgreSQL arrays degrade to a single-dimensional Go
		// slice instead of aborting the whole generation run.
		typ = "[]" + typ
	}
	return typ, gtp
}
