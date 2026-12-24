package dbclient

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
)

func (m *Manager) PgOverview(ctx context.Context, connID string) (SQLOverview, error) {
	db, _, err := m.getPGDB(ctx, connID, "")
	if err != nil {
		return SQLOverview{}, err
	}
	ov := SQLOverview{
		Engine:    "postgres",
		Databases: []DBDatabaseSummary{},
		Processes: []DBProcess{},
	}

	_ = db.QueryRowContext(ctx, "SHOW server_version").Scan(&ov.Version)
	var up float64
	if err := db.QueryRowContext(ctx, "SELECT EXTRACT(EPOCH FROM (now() - pg_postmaster_start_time()))").Scan(&up); err == nil {
		ov.UptimeSec = int64(up)
	}
	_ = db.QueryRowContext(ctx, "SELECT count(*) FROM pg_stat_activity").Scan(&ov.Connections)
	var maxC string
	if err := db.QueryRowContext(ctx, "SHOW max_connections").Scan(&maxC); err == nil {
		ov.MaxConns, _ = strconv.Atoi(maxC)
	}

	rows, err := db.QueryContext(ctx, `
		SELECT d.datname, pg_database_size(d.datname), d.datcollate
		FROM pg_database d
		WHERE d.datistemplate = false
		ORDER BY d.datname
	`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var name, coll string
			var sz int64
			if err := rows.Scan(&name, &sz, &coll); err == nil {
				ov.Databases = append(ov.Databases, DBDatabaseSummary{
					Name:      name,
					SizeBytes: sz,
					SizeHuman: humanBytes(sz),
					Collation: coll,
				})
			}
		}
	}

	prows, err := db.QueryContext(ctx, `
		SELECT pid::text, COALESCE(usename,''), COALESCE(client_addr::text,'local'),
		       COALESCE(datname,''), COALESCE(state,''),
		       COALESCE(EXTRACT(EPOCH FROM (now() - query_start))::bigint, 0),
		       COALESCE(wait_event_type,''), COALESCE(query,'')
		FROM pg_stat_activity
		WHERE pid <> pg_backend_pid()
		ORDER BY query_start DESC NULLS LAST
		LIMIT 100
	`)
	if err == nil {
		defer prows.Close()
		for prows.Next() {
			var p DBProcess
			if err := prows.Scan(&p.ID, &p.User, &p.Host, &p.DB, &p.Command, &p.TimeSec, &p.State, &p.Info); err == nil {
				ov.Processes = append(ov.Processes, p)
			}
		}
	}

	return ov, nil
}

func (m *Manager) PgKillProcess(ctx context.Context, connID, pid string) error {
	id, err := strconv.Atoi(strings.TrimSpace(pid))
	if err != nil {
		return apperr.New("dbclient.invalid_backend_pid", "invalid backend PID")
	}
	db, _, err := m.getPGDB(ctx, connID, "")
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, "SELECT pg_terminate_backend($1)", id)
	return err
}

func (m *Manager) PgListSchemas(ctx context.Context, connID, dbName string) ([]string, error) {
	db, _, err := m.getPGDB(ctx, connID, dbName)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT schema_name FROM information_schema.schemata
		WHERE schema_name NOT LIKE 'pg_%' AND schema_name <> 'information_schema'
		ORDER BY CASE WHEN schema_name = 'public' THEN 0 ELSE 1 END, schema_name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err == nil {
			out = append(out, s)
		}
	}
	return out, nil
}

func (m *Manager) PgListTables(ctx context.Context, connID, dbName, schema string) ([]TableSummary, error) {
	if schema == "" {
		schema = "public"
	}
	db, _, err := m.getPGDB(ctx, connID, dbName)
	if err != nil {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `
		SELECT c.relname,
		       COALESCE(c.reltuples::bigint, 0),
		       COALESCE(pg_total_relation_size(c.oid), 0),
		       COALESCE(obj_description(c.oid, 'pg_class'), '')
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relkind IN ('r', 'p', 'v', 'm')
		ORDER BY c.relname
	`, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []TableSummary{}
	for rows.Next() {
		var t TableSummary
		t.Schema = schema
		if err := rows.Scan(&t.Name, &t.Rows, &t.SizeBytes, &t.Comment); err == nil {
			if t.Rows < 0 {
				t.Rows = 0
			}
			t.SizeHuman = humanBytes(t.SizeBytes)
			out = append(out, t)
		}
	}
	return out, nil
}

func (m *Manager) PgTableSchema(ctx context.Context, connID, dbName, schema, table string) (TableSchema, error) {
	if schema == "" {
		schema = "public"
	}
	db, _, err := m.getPGDB(ctx, connID, dbName)
	if err != nil {
		return TableSchema{}, err
	}

	ts := TableSchema{
		Database:    dbName,
		Schema:      schema,
		Table:       table,
		Columns:     []TableColumn{},
		Indexes:     []TableIndex{},
		PrimaryKeys: []string{},
	}

	// Primary key columns
	pkSet := map[string]bool{}
	pkRows, err := db.QueryContext(ctx, `
		SELECT a.attname
		FROM pg_index i
		JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey)
		JOIN pg_class c ON c.oid = i.indrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname = $2 AND i.indisprimary
		ORDER BY array_position(i.indkey, a.attnum)
	`, schema, table)
	if err == nil {
		defer pkRows.Close()
		for pkRows.Next() {
			var k string
			if err := pkRows.Scan(&k); err == nil {
				pkSet[k] = true
				ts.PrimaryKeys = append(ts.PrimaryKeys, k)
			}
		}
	}

	// Columns
	cRows, err := db.QueryContext(ctx, `
		SELECT a.attname,
		       pg_catalog.format_type(a.atttypid, a.atttypmod),
		       NOT a.attnotnull,
		       pg_get_expr(ad.adbin, ad.adrelid),
		       COALESCE(col_description(c.oid, a.attnum), '')
		FROM pg_attribute a
		JOIN pg_class c ON c.oid = a.attrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		LEFT JOIN pg_attrdef ad ON ad.adrelid = a.attrelid AND ad.adnum = a.attnum
		WHERE n.nspname = $1 AND c.relname = $2 AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY a.attnum
	`, schema, table)
	if err != nil {
		return TableSchema{}, err
	}
	defer cRows.Close()
	for cRows.Next() {
		var name, typ, comment string
		var nullable bool
		var def sql.NullString
		if err := cRows.Scan(&name, &typ, &nullable, &def, &comment); err == nil {
			col := TableColumn{
				Name:     name,
				Type:     typ,
				Nullable: nullable,
				Comment:  comment,
			}
			if pkSet[name] {
				col.Key = "PRI"
			}
			if def.Valid {
				v := def.String
				col.Default = &v
				if strings.HasPrefix(v, "nextval(") {
					col.Extra = "serial"
				}
			}
			ts.Columns = append(ts.Columns, col)
		}
	}

	// Indexes
	iRows, err := db.QueryContext(ctx, `
		SELECT idx.relname, i.indisunique, i.indisprimary,
		       ARRAY(
		         SELECT a.attname FROM unnest(i.indkey) WITH ORDINALITY AS k(attnum, ord)
		         JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = k.attnum
		         ORDER BY k.ord
		       ),
		       pg_get_indexdef(i.indexrelid)
		FROM pg_index i
		JOIN pg_class c ON c.oid = i.indrelid
		JOIN pg_class idx ON idx.oid = i.indexrelid
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname = $2
		ORDER BY i.indisprimary DESC, idx.relname
	`, schema, table)
	var indexDefs []string
	if err == nil {
		defer iRows.Close()
		for iRows.Next() {
			var name, def string
			var uniq, pri bool
			var colsRaw any
			if err := iRows.Scan(&name, &uniq, &pri, &colsRaw, &def); err == nil {
				cols := parsePGStringArray(colsRaw)
				ts.Indexes = append(ts.Indexes, TableIndex{
					Name:    name,
					Unique:  uniq,
					Primary: pri,
					Columns: cols,
				})
				if !pri {
					indexDefs = append(indexDefs, def+";")
				}
			}
		}
	}

	// Build clean CREATE TABLE DDL representation
	var ddlLines []string
	for _, c := range ts.Columns {
		line := fmt.Sprintf("  %s %s", quotePGIdent(c.Name), c.Type)
		if !c.Nullable {
			line += " NOT NULL"
		}
		if c.Default != nil {
			line += " DEFAULT " + *c.Default
		}
		ddlLines = append(ddlLines, line)
	}
	if len(ts.PrimaryKeys) > 0 {
		var qpks []string
		for _, pk := range ts.PrimaryKeys {
			qpks = append(qpks, quotePGIdent(pk))
		}
		ddlLines = append(ddlLines, fmt.Sprintf("  PRIMARY KEY (%s)", strings.Join(qpks, ", ")))
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "CREATE TABLE %s.%s (\n%s\n);", quotePGIdent(schema), quotePGIdent(table), strings.Join(ddlLines, ",\n"))
	for _, idx := range indexDefs {
		sb.WriteString("\n")
		sb.WriteString(idx)
	}
	ts.DDL = sb.String()
	return ts, nil
}

func parsePGStringArray(v any) []string {
	if v == nil {
		return []string{}
	}
	switch x := v.(type) {
	case []string:
		return x
	case string:
		s := strings.TrimSpace(x)
		s = strings.TrimPrefix(s, "{")
		s = strings.TrimSuffix(s, "}")
		if s == "" {
			return []string{}
		}
		parts := strings.Split(s, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			out = append(out, strings.Trim(strings.TrimSpace(p), `"`))
		}
		return out
	case []byte:
		return parsePGStringArray(string(x))
	default:
		return []string{fmt.Sprint(v)}
	}
}

func BuildPGCreateTableDDL(spec DDLTableSpec) (string, error) {
	table := strings.TrimSpace(spec.Table)
	if table == "" {
		return "", apperr.New("dbclient.table_name_required", "table name cannot be empty")
	}
	schema := spec.Schema
	if schema == "" {
		schema = "public"
	}
	if len(spec.Columns) == 0 {
		return "", apperr.New("dbclient.column_required", "define at least one column")
	}

	var lines []string
	var pks []string
	var comments []string
	fullTable := quotePGIdent(schema) + "." + quotePGIdent(table)

	for _, col := range spec.Columns {
		if col.Drop {
			continue
		}
		name := strings.TrimSpace(col.Name)
		typ := strings.TrimSpace(col.Type)
		if name == "" || typ == "" {
			return "", apperr.New("dbclient.column_name_type_required", "column name and type cannot be empty")
		}
		if col.AutoIncrement {
			low := strings.ToLower(typ)
			if strings.HasPrefix(low, "bigint") {
				typ = "BIGSERIAL"
			} else if strings.HasPrefix(low, "int") || low == "integer" {
				typ = "SERIAL"
			}
		}
		var b strings.Builder
		fmt.Fprintf(&b, "  %s %s", quotePGIdent(name), typ)
		if !col.Nullable {
			b.WriteString(" NOT NULL")
		}
		if col.Default != nil && *col.Default != "" && !col.AutoIncrement {
			b.WriteString(" DEFAULT " + formatPGDefault(*col.Default))
		}
		lines = append(lines, b.String())
		if col.PrimaryKey {
			pks = append(pks, quotePGIdent(name))
		}
		if strings.TrimSpace(col.Comment) != "" {
			comments = append(comments, fmt.Sprintf("COMMENT ON COLUMN %s.%s IS %s;", fullTable, quotePGIdent(name), quotePGString(col.Comment)))
		}
	}
	if len(pks) > 0 {
		lines = append(lines, fmt.Sprintf("  PRIMARY KEY (%s)", strings.Join(pks, ", ")))
	}

	var stmts []string
	stmts = append(stmts, fmt.Sprintf("CREATE TABLE %s (\n%s\n);", fullTable, strings.Join(lines, ",\n")))
	if strings.TrimSpace(spec.Comment) != "" {
		stmts = append(stmts, fmt.Sprintf("COMMENT ON TABLE %s IS %s;", fullTable, quotePGString(spec.Comment)))
	}
	stmts = append(stmts, comments...)
	for _, idx := range spec.Indexes {
		if idx.Drop || len(idx.Columns) == 0 {
			continue
		}
		idxName := strings.TrimSpace(idx.Name)
		if idxName == "" {
			idxName = "idx_" + table + "_" + strings.Join(idx.Columns, "_")
		}
		var qCols []string
		for _, c := range idx.Columns {
			qCols = append(qCols, quotePGIdent(c))
		}
		uniq := ""
		if idx.Unique {
			uniq = "UNIQUE "
		}
		stmts = append(stmts, fmt.Sprintf("CREATE %sINDEX %s ON %s (%s);", uniq, quotePGIdent(idxName), fullTable, strings.Join(qCols, ", ")))
	}
	return strings.Join(stmts, "\n"), nil
}

func BuildPGAlterTableDDL(spec DDLTableSpec) (string, error) {
	table := strings.TrimSpace(spec.Table)
	if table == "" {
		return "", apperr.New("dbclient.table_name_required", "table name cannot be empty")
	}
	schema := spec.Schema
	if schema == "" {
		schema = "public"
	}
	fullTable := quotePGIdent(schema) + "." + quotePGIdent(table)
	var stmts []string

	for _, col := range spec.Columns {
		if col.Drop {
			target := col.OriginalName
			if target == "" {
				target = col.Name
			}
			if target != "" {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s DROP COLUMN %s;", fullTable, quotePGIdent(target)))
			}
			continue
		}
		if col.Unchanged && !col.Drop {
			continue
		}
		name := strings.TrimSpace(col.Name)
		typ := strings.TrimSpace(col.Type)
		if name == "" || typ == "" {
			return "", apperr.New("dbclient.column_name_type_required", "column name and type cannot be empty")
		}
		if col.OriginalName == "" {
			var b strings.Builder
			fmt.Fprintf(&b, "ALTER TABLE %s ADD COLUMN %s %s", fullTable, quotePGIdent(name), typ)
			if !col.Nullable {
				b.WriteString(" NOT NULL")
			}
			if col.Default != nil && *col.Default != "" {
				b.WriteString(" DEFAULT " + formatPGDefault(*col.Default))
			}
			b.WriteString(";")
			stmts = append(stmts, b.String())
		} else {
			curName := col.OriginalName
			if col.OriginalName != name {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s RENAME COLUMN %s TO %s;", fullTable, quotePGIdent(col.OriginalName), quotePGIdent(name)))
				curName = name
			}
			stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s TYPE %s;", fullTable, quotePGIdent(curName), typ))
			if col.Nullable {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP NOT NULL;", fullTable, quotePGIdent(curName)))
			} else {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET NOT NULL;", fullTable, quotePGIdent(curName)))
			}
			if col.DropDefault {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s DROP DEFAULT;", fullTable, quotePGIdent(curName)))
			} else if col.Default != nil && *col.Default != "" {
				stmts = append(stmts, fmt.Sprintf("ALTER TABLE %s ALTER COLUMN %s SET DEFAULT %s;", fullTable, quotePGIdent(curName), formatPGDefault(*col.Default)))
			}
		}
	}
	for _, idx := range spec.Indexes {
		if idx.Unchanged && !idx.Drop {
			continue
		}
		idxName := strings.TrimSpace(idx.Name)
		origIdx := strings.TrimSpace(idx.OriginalName)
		if idx.Drop {
			targetIdx := origIdx
			if targetIdx == "" {
				targetIdx = idxName
			}
			if targetIdx != "" {
				stmts = append(stmts, fmt.Sprintf("DROP INDEX IF EXISTS %s.%s;", quotePGIdent(schema), quotePGIdent(targetIdx)))
			}
		} else if len(idx.Columns) > 0 {
			if origIdx != "" {
				stmts = append(stmts, fmt.Sprintf("DROP INDEX IF EXISTS %s.%s;", quotePGIdent(schema), quotePGIdent(origIdx)))
			}
			if idxName == "" {
				idxName = "idx_" + table + "_" + strings.Join(idx.Columns, "_")
			}
			var qCols []string
			for _, c := range idx.Columns {
				qCols = append(qCols, quotePGIdent(c))
			}
			uniq := ""
			if idx.Unique {
				uniq = "UNIQUE "
			}
			stmts = append(stmts, fmt.Sprintf("CREATE %sINDEX %s ON %s (%s);", uniq, quotePGIdent(idxName), fullTable, strings.Join(qCols, ", ")))
		}
	}
	if len(stmts) == 0 {
		return "", apperr.New("dbclient.no_schema_changes", "no table structure changes detected")
	}
	return strings.Join(stmts, "\n"), nil
}

func (m *Manager) PgDropTable(ctx context.Context, connID, dbName, schema, table string, truncate bool) error {
	if schema == "" {
		schema = "public"
	}
	db, _, err := m.getPGDB(ctx, connID, dbName)
	if err != nil {
		return err
	}
	verb := "DROP TABLE"
	if truncate {
		verb = "TRUNCATE TABLE"
	}
	_, err = db.ExecContext(ctx, fmt.Sprintf("%s %s.%s", verb, quotePGIdent(schema), quotePGIdent(table)))
	return err
}

func (m *Manager) PgQueryTableRows(ctx context.Context, connID, dbName, schema, table string, page, pageSize int, orderBy, orderDir, whereSQL string) (QueryResult, error) {
	if schema == "" {
		schema = "public"
	}
	limit, offset := normalizeTablePagination(page, pageSize)
	db, _, err := m.getPGDB(ctx, connID, dbName)
	if err != nil {
		return QueryResult{}, err
	}

	fullTable := quotePGIdent(schema) + "." + quotePGIdent(table)
	whereClause := ""
	if w := strings.TrimSpace(whereSQL); w != "" {
		whereClause = " WHERE " + w
	}
	orderClause := ""
	if col := strings.TrimSpace(orderBy); col != "" {
		dir := "ASC"
		if strings.EqualFold(orderDir, "desc") {
			dir = "DESC"
		}
		orderClause = fmt.Sprintf(" ORDER BY %s %s", quotePGIdent(col), dir)
	}

	q := fmt.Sprintf("SELECT * FROM %s%s%s LIMIT %d OFFSET %d", fullTable, whereClause, orderClause, limit, offset)

	t0 := time.Now()
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return QueryResult{}, err
	}
	defer rows.Close()

	res, err := scanSQLRows(rows, limit)
	if err != nil {
		return QueryResult{}, err
	}
	res.DurationMs = time.Since(t0).Milliseconds()

	var total int64
	if err := db.QueryRowContext(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s%s", fullTable, whereClause)).Scan(&total); err == nil {
		res.TotalCount = total
	}
	return res, nil
}

func (m *Manager) PgMutateRow(ctx context.Context, connID, dbName, schema, table string, mut RowMutation) (int64, error) {
	if schema == "" {
		schema = "public"
	}
	db, _, err := m.getPGDB(ctx, connID, dbName)
	if err != nil {
		return 0, err
	}
	fullTable := quotePGIdent(schema) + "." + quotePGIdent(table)

	switch mut.Op {
	case "insert":
		if len(mut.Values) == 0 {
			return 0, apperr.New("dbclient.insert_empty", "no data to insert")
		}
		cols := sortedKeys(mut.Values)
		var qCols, placeholders []string
		var args []any
		for i, c := range cols {
			qCols = append(qCols, quotePGIdent(c))
			placeholders = append(placeholders, fmt.Sprintf("$%d", i+1))
			if mut.Values[c] == nil {
				args = append(args, nil)
			} else {
				args = append(args, *mut.Values[c])
			}
		}
		q := fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", fullTable, strings.Join(qCols, ", "), strings.Join(placeholders, ", "))
		r, err := db.ExecContext(ctx, q, args...)
		if err != nil {
			return 0, err
		}
		n, _ := r.RowsAffected()
		return n, nil

	case "update":
		if len(mut.Keys) == 0 {
			return 0, apperr.New("dbclient.update_pk_required", "updating a row needs primary key values to locate it")
		}
		if len(mut.Values) == 0 {
			return 0, apperr.New("dbclient.no_fields_to_update", "no fields to update")
		}
		var sets, wheres []string
		var args []any
		idx := 1
		for _, c := range sortedKeys(mut.Values) {
			sets = append(sets, fmt.Sprintf("%s = $%d", quotePGIdent(c), idx))
			idx++
			if mut.Values[c] == nil {
				args = append(args, nil)
			} else {
				args = append(args, *mut.Values[c])
			}
		}
		for _, k := range sortedKeys(mut.Keys) {
			if mut.Keys[k] == nil {
				wheres = append(wheres, quotePGIdent(k)+" IS NULL")
			} else {
				wheres = append(wheres, fmt.Sprintf("%s = $%d", quotePGIdent(k), idx))
				idx++
				args = append(args, *mut.Keys[k])
			}
		}
		// Restrict mutation to a single physical row via ctid so tables without primary keys never mass-update duplicates.
		q := fmt.Sprintf("UPDATE %s SET %s WHERE ctid = (SELECT ctid FROM %s WHERE %s LIMIT 1)", fullTable, strings.Join(sets, ", "), fullTable, strings.Join(wheres, " AND "))
		r, err := db.ExecContext(ctx, q, args...)
		if err != nil {
			return 0, err
		}
		n, _ := r.RowsAffected()
		return n, nil

	case "delete":
		if len(mut.Keys) == 0 {
			return 0, apperr.New("dbclient.delete_pk_required", "deleting a row needs primary key values to locate it")
		}
		var wheres []string
		var args []any
		idx := 1
		for _, k := range sortedKeys(mut.Keys) {
			if mut.Keys[k] == nil {
				wheres = append(wheres, quotePGIdent(k)+" IS NULL")
			} else {
				wheres = append(wheres, fmt.Sprintf("%s = $%d", quotePGIdent(k), idx))
				idx++
				args = append(args, *mut.Keys[k])
			}
		}
		q := fmt.Sprintf("DELETE FROM %s WHERE ctid = (SELECT ctid FROM %s WHERE %s LIMIT 1)", fullTable, fullTable, strings.Join(wheres, " AND "))
		r, err := db.ExecContext(ctx, q, args...)
		if err != nil {
			return 0, err
		}
		n, _ := r.RowsAffected()
		return n, nil

	default:
		return 0, apperr.New("dbclient.mutation_unsupported", "unsupported operation: {op}", "op", mut.Op)
	}
}

func (m *Manager) PgExecSQL(ctx context.Context, connID, dbName, sqlText string, maxRows int) (QueryResult, error) {
	sqlText = strings.TrimSpace(sqlText)
	if sqlText == "" {
		return QueryResult{}, apperr.New("dbclient.sql_empty", "SQL statement is empty")
	}
	if maxRows <= 0 || maxRows > 2000 {
		maxRows = defaultConsoleMaxRows
	}
	db, _, err := m.getPGDB(ctx, connID, dbName)
	if err != nil {
		return QueryResult{}, err
	}
	stmts := splitSQLStatementsDialect(sqlText, true)
	if len(stmts) == 0 {
		return QueryResult{}, apperr.New("dbclient.no_executable_sql", "no executable SQL found")
	}

	// Pin all statements in a single session connection so BEGIN/COMMIT, SET, and temp tables stay consistent.
	conn, err := db.Conn(ctx)
	if err != nil {
		return QueryResult{}, err
	}
	defer func() {
		// Ensure no dangling uncommitted transaction is ever returned to the connection pool.
		rbCtx, rbCancel := context.WithTimeout(context.Background(), 2*time.Second)
		_, _ = conn.ExecContext(rbCtx, "ROLLBACK")
		rbCancel()
		_ = conn.Close()
	}()

	t0 := time.Now()
	var lastRes QueryResult
	var totalAffected int64

	for _, stmt := range stmts {
		if looksLikeQuery(stmt) {
			rows, err := conn.QueryContext(ctx, stmt)
			if err != nil {
				return QueryResult{}, err
			}
			res, scanErr := scanSQLRows(rows, maxRows)
			_ = rows.Close()
			if scanErr != nil {
				return QueryResult{}, scanErr
			}
			lastRes = res
		} else {
			r, err := conn.ExecContext(ctx, stmt)
			if err != nil {
				return QueryResult{}, err
			}
			aff, _ := r.RowsAffected()
			totalAffected += aff
			lastRes = QueryResult{
				Columns:      []QueryColumn{},
				Rows:         [][]QueryCell{},
				AffectedRows: totalAffected,
				Message:      i18n.T("dbclient.exec_ok_affected", "count", totalAffected),
			}
		}
	}
	lastRes.DurationMs = time.Since(t0).Milliseconds()
	if lastRes.Columns == nil {
		lastRes.Columns = []QueryColumn{}
	}
	if lastRes.Rows == nil {
		lastRes.Rows = [][]QueryCell{}
	}
	return lastRes, nil
}

// PgBackup streams `pg_dump | gzip` directly to localPath using a 0600 PGPASSFILE.
func (m *Manager) PgBackup(ctx context.Context, connID, dbName, localPath string, onProgress func(BackupProgress)) (int64, error) {
	meta, pwd, err := m.getConnAndPassword(connID)
	if err != nil {
		return 0, err
	}
	if dbName == "" {
		dbName = meta.DefaultDB
		if dbName == "" {
			dbName = "postgres"
		}
	}
	m.vault.BeginActiveOp()
	defer m.vault.EndActiveOp()

	taskID := store.NewID("bak")
	var remoteCmd string
	if meta.Source == "docker" && meta.ContainerName != "" {
		inner := fmt.Sprintf(
			`f="$(mktemp /tmp/.sp_pg_XXXXXX)"; trap 'rm -f "$f"' EXIT; chmod 600 "$f"; cat > "$f"; PGPASSFILE="$f" pg_dump -U %s -d %s`,
			sshpool.ShellQuote(meta.Username),
			sshpool.ShellQuote(dbName),
		)
		remoteCmd = fmt.Sprintf(
			`rcf="$(mktemp /tmp/.sp_rc_XXXXXX)"; trap 'rm -f "$rcf"' EXIT; (docker exec -i %s sh -c %s; echo $? > "$rcf") | gzip -c; exit "$(cat "$rcf" 2>/dev/null || echo 1)"`,
			sshpool.ShellQuote(meta.ContainerName),
			sshpool.ShellQuote(inner),
		)
	} else {
		remoteCmd = fmt.Sprintf(
			`f="$(mktemp /tmp/.sp_pg_XXXXXX)"; trap 'rm -f "$f" "$f.rc"' EXIT; chmod 600 "$f"; cat > "$f"; (PGPASSFILE="$f" pg_dump -h %s -p %d -U %s -d %s; echo $? > "$f.rc") | gzip -c; exit "$(cat "$f.rc" 2>/dev/null || echo 1)"`,
			sshpool.ShellQuote(meta.Addr),
			meta.Port,
			sshpool.ShellQuote(meta.Username),
			sshpool.ShellQuote(dbName),
		)
	}

	pcmd, err := m.pool.StartPipeCommand(ctx, meta.HostID, remoteCmd)
	if err != nil {
		return 0, err
	}
	defer pcmd.Close()

	// PGPASSFILE format: hostname:port:database:username:password
	esc := func(s string) string {
		s = strings.ReplaceAll(s, `\`, `\\`)
		return strings.ReplaceAll(s, `:`, `\:`)
	}
	pgpassLine := fmt.Sprintf("*:*:*:%s:%s\n", esc(meta.Username), esc(pwd))
	go func() {
		_, _ = io.WriteString(pcmd.Stdin, pgpassLine)
		_ = pcmd.Stdin.Close()
	}()

	tmpPath := localPath + ".part"
	outFile, err := os.Create(tmpPath)
	if err != nil {
		return 0, err
	}
	var written int64
	buf := make([]byte, 32*1024)
	lastEmit := time.Now()
	for {
		n, rerr := pcmd.Stdout.Read(buf)
		if n > 0 {
			if _, werr := outFile.Write(buf[:n]); werr != nil {
				_ = outFile.Close()
				_ = os.Remove(tmpPath)
				return written, werr
			}
			written += int64(n)
			if onProgress != nil && time.Since(lastEmit) > 250*time.Millisecond {
				lastEmit = time.Now()
				onProgress(BackupProgress{TaskID: taskID, ConnID: connID, Database: dbName, Bytes: written})
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = outFile.Close()
			_ = os.Remove(tmpPath)
			return written, rerr
		}
	}
	_ = outFile.Close()

	if err := pcmd.Wait(); err != nil {
		_ = os.Remove(tmpPath)
		errMsg := strings.TrimSpace(pcmd.Stderr.String())
		if errMsg == "" {
			errMsg = err.Error()
		}
		if onProgress != nil {
			onProgress(BackupProgress{TaskID: taskID, ConnID: connID, Database: dbName, Bytes: written, Done: true, Error: errMsg})
		}
		return 0, apperr.New("dbclient.backup_failed", "{tool} backup failed: {output}", "tool", "pg_dump", "output", errMsg)
	}
	if err := os.Rename(tmpPath, localPath); err != nil {
		return written, err
	}
	if onProgress != nil {
		onProgress(BackupProgress{TaskID: taskID, ConnID: connID, Database: dbName, Bytes: written, Done: true, LocalPath: localPath})
	}
	return written, nil
}

func quotePGString(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func isPGDefaultExpression(dv string) bool {
	if isRawSQLDefaultExpr(dv) || strings.EqualFold(dv, "true") || strings.EqualFold(dv, "false") || strings.EqualFold(dv, "null") {
		return true
	}
	// Already a PG type-cast expression from pg_get_expr (e.g. 'active'::character varying, '{}'::jsonb, 0::bigint)
	if strings.Contains(dv, "::") {
		return true
	}
	// Already a single-quoted SQL string literal (e.g. 'active')
	if len(dv) >= 2 && dv[0] == '\'' && dv[len(dv)-1] == '\'' {
		return true
	}
	// PG function call expression (e.g. nextval(...), gen_random_uuid(), now(), timezone(...))
	low := strings.ToLower(dv)
	if strings.HasSuffix(dv, ")") && strings.Contains(dv, "(") {
		for _, fn := range []string{"nextval(", "gen_random_uuid(", "uuid_generate_", "now(", "clock_timestamp(", "statement_timestamp(", "transaction_timestamp(", "timezone(", "array[", "coalesce("} {
			if strings.HasPrefix(low, fn) {
				return true
			}
		}
	}
	return false
}

func formatPGDefault(v string) string {
	dv := strings.TrimSpace(v)
	if isPGDefaultExpression(dv) {
		return dv
	}
	if _, err := strconv.ParseFloat(dv, 64); err == nil {
		return dv
	}
	return quotePGString(v)
}
