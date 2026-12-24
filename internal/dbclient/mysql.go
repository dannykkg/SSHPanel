package dbclient

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
)

const defaultConsoleMaxRows = 500

func (m *Manager) MysqlOverview(ctx context.Context, connID string) (SQLOverview, error) {
	db, _, err := m.getMySQLDB(ctx, connID)
	if err != nil {
		return SQLOverview{}, err
	}

	ov := SQLOverview{
		Engine:    "mysql",
		Databases: []DBDatabaseSummary{},
		Processes: []DBProcess{},
	}

	_ = db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&ov.Version)

	if rows, err := db.QueryContext(ctx, "SHOW GLOBAL STATUS WHERE Variable_name IN ('Uptime','Threads_connected','Questions')"); err == nil {
		var questions int64
		for rows.Next() {
			var k, v string
			if rows.Scan(&k, &v) == nil {
				switch k {
				case "Uptime":
					ov.UptimeSec, _ = strconv.ParseInt(v, 10, 64)
				case "Threads_connected":
					ov.Connections, _ = strconv.Atoi(v)
				case "Questions":
					questions, _ = strconv.ParseInt(v, 10, 64)
				}
			}
		}
		_ = rows.Close()
		if ov.UptimeSec > 0 && questions > 0 {
			ov.QPS = float64(questions) / float64(ov.UptimeSec)
		}
	}

	if rows, err := db.QueryContext(ctx, "SHOW VARIABLES LIKE 'max_connections'"); err == nil {
		for rows.Next() {
			var k, v string
			if rows.Scan(&k, &v) == nil {
				ov.MaxConns, _ = strconv.Atoi(v)
			}
		}
		_ = rows.Close()
	}

	dbQuery := `SELECT s.SCHEMA_NAME,
		IFNULL(COUNT(t.TABLE_NAME), 0) AS tbl_cnt,
		IFNULL(SUM(t.DATA_LENGTH + t.INDEX_LENGTH), 0) AS sz,
		IFNULL(s.DEFAULT_COLLATION_NAME, '')
	FROM information_schema.SCHEMATA s
	LEFT JOIN information_schema.TABLES t ON t.TABLE_SCHEMA = s.SCHEMA_NAME
	GROUP BY s.SCHEMA_NAME, s.DEFAULT_COLLATION_NAME
	ORDER BY s.SCHEMA_NAME`
	if rows, err := db.QueryContext(ctx, dbQuery); err == nil {
		for rows.Next() {
			var d DBDatabaseSummary
			if rows.Scan(&d.Name, &d.Tables, &d.SizeBytes, &d.Collation) == nil {
				d.SizeHuman = humanBytes(d.SizeBytes)
				ov.Databases = append(ov.Databases, d)
			}
		}
		_ = rows.Close()
	}

	if rows, err := db.QueryContext(ctx, "SHOW FULL PROCESSLIST"); err == nil {
		cols, _ := rows.Columns()
		raw := make([]sql.RawBytes, len(cols))
		dest := make([]any, len(cols))
		for i := range raw {
			dest[i] = &raw[i]
		}
		for rows.Next() {
			if rows.Scan(dest...) == nil {
				get := func(i int) string {
					if i < len(raw) && raw[i] != nil {
						return string(raw[i])
					}
					return ""
				}
				tSec, _ := strconv.ParseInt(get(5), 10, 64)
				ov.Processes = append(ov.Processes, DBProcess{
					ID:      get(0),
					User:    get(1),
					Host:    get(2),
					DB:      get(3),
					Command: get(4),
					TimeSec: tSec,
					State:   get(6),
					Info:    get(7),
				})
			}
		}
		_ = rows.Close()
	}

	return ov, nil
}

func (m *Manager) MysqlKillProcess(ctx context.Context, connID, processID string) error {
	pid, err := strconv.ParseInt(strings.TrimSpace(processID), 10, 64)
	if err != nil || pid <= 0 {
		return apperr.New("dbclient.invalid_process_id", "invalid process ID")
	}
	db, _, err := m.getMySQLDB(ctx, connID)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, fmt.Sprintf("KILL %d", pid))
	return err
}

func (m *Manager) MysqlListTables(ctx context.Context, connID, dbName string) ([]TableSummary, error) {
	db, _, err := m.getMySQLDB(ctx, connID)
	if err != nil {
		return nil, err
	}
	q := `SELECT TABLE_NAME, IFNULL(ENGINE,''), IFNULL(TABLE_ROWS,0), IFNULL(DATA_LENGTH+INDEX_LENGTH,0), IFNULL(TABLE_COMMENT,'')
		FROM information_schema.TABLES
		WHERE TABLE_SCHEMA = ?
		ORDER BY TABLE_NAME`
	rows, err := db.QueryContext(ctx, q, dbName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []TableSummary{}
	for rows.Next() {
		var t TableSummary
		if err := rows.Scan(&t.Name, &t.Engine, &t.Rows, &t.SizeBytes, &t.Comment); err == nil {
			t.SizeHuman = humanBytes(t.SizeBytes)
			out = append(out, t)
		}
	}
	return out, nil
}

func (m *Manager) MysqlTableSchema(ctx context.Context, connID, dbName, table string) (TableSchema, error) {
	db, _, err := m.getMySQLDB(ctx, connID)
	if err != nil {
		return TableSchema{}, err
	}
	res := TableSchema{
		Database:    dbName,
		Table:       table,
		Columns:     []TableColumn{},
		Indexes:     []TableIndex{},
		PrimaryKeys: []string{},
	}

	colQ := `SELECT COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_KEY, COLUMN_DEFAULT, EXTRA, IFNULL(COLUMN_COMMENT,'')
		FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
		ORDER BY ORDINAL_POSITION`
	rows, err := db.QueryContext(ctx, colQ, dbName, table)
	if err != nil {
		return res, err
	}
	for rows.Next() {
		var c TableColumn
		var isNull string
		var defVal sql.NullString
		if err := rows.Scan(&c.Name, &c.Type, &isNull, &c.Key, &defVal, &c.Extra, &c.Comment); err == nil {
			c.Nullable = strings.EqualFold(isNull, "YES")
			if defVal.Valid {
				v := defVal.String
				c.Default = &v
			}
			if c.Key == "PRI" {
				res.PrimaryKeys = append(res.PrimaryKeys, c.Name)
			}
			res.Columns = append(res.Columns, c)
		}
	}
	_ = rows.Close()

	idxQ := `SELECT INDEX_NAME, NON_UNIQUE, COLUMN_NAME, IFNULL(INDEX_TYPE,'')
		FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA = ? AND TABLE_NAME = ?
		ORDER BY INDEX_NAME, SEQ_IN_INDEX`
	if irows, err := db.QueryContext(ctx, idxQ, dbName, table); err == nil {
		idxMap := make(map[string]*TableIndex)
		var order []string
		for irows.Next() {
			var name, colName, idxType string
			var nonUnique int
			if irows.Scan(&name, &nonUnique, &colName, &idxType) == nil {
				idx, ok := idxMap[name]
				if !ok {
					idx = &TableIndex{
						Name:    name,
						Unique:  nonUnique == 0,
						Primary: name == "PRIMARY",
						Type:    idxType,
					}
					idxMap[name] = idx
					order = append(order, name)
				}
				idx.Columns = append(idx.Columns, colName)
			}
		}
		_ = irows.Close()
		for _, n := range order {
			res.Indexes = append(res.Indexes, *idxMap[n])
		}
	}

	var tName, createSQL string
	if err := db.QueryRowContext(ctx, fmt.Sprintf("SHOW CREATE TABLE %s.%s", quoteMySQLIdent(dbName), quoteMySQLIdent(table))).Scan(&tName, &createSQL); err == nil {
		res.DDL = createSQL
	}
	return res, nil
}

func (m *Manager) MysqlQueryTableRows(ctx context.Context, connID, dbName, table string, page, pageSize int, orderBy, orderDir, filter string) (QueryResult, error) {
	limit, offset := normalizeTablePagination(page, pageSize)
	db, _, err := m.getMySQLDB(ctx, connID)
	if err != nil {
		return QueryResult{}, err
	}

	fullTable := fmt.Sprintf("%s.%s", quoteMySQLIdent(dbName), quoteMySQLIdent(table))
	whereClause := ""
	if f := strings.TrimSpace(filter); f != "" {
		whereClause = " WHERE " + f
	}
	orderClause := ""
	if ob := strings.TrimSpace(orderBy); ob != "" {
		dir := "ASC"
		if strings.EqualFold(strings.TrimSpace(orderDir), "DESC") {
			dir = "DESC"
		}
		orderClause = fmt.Sprintf(" ORDER BY %s %s", quoteMySQLIdent(ob), dir)
	}

	t0 := time.Now()
	q := fmt.Sprintf("SELECT * FROM %s%s%s LIMIT %d OFFSET %d", fullTable, whereClause, orderClause, limit, offset)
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

func (m *Manager) MysqlMutateRow(ctx context.Context, connID, dbName, table string, mut RowMutation) (int64, error) {
	db, _, err := m.getMySQLDB(ctx, connID)
	if err != nil {
		return 0, err
	}
	fullTable := fmt.Sprintf("%s.%s", quoteMySQLIdent(dbName), quoteMySQLIdent(table))

	switch mut.Op {
	case "insert":
		if len(mut.Values) == 0 {
			return 0, apperr.New("dbclient.insert_empty", "no data to insert")
		}
		cols := sortedKeys(mut.Values)
		var qCols, placeholders []string
		var args []any
		for _, c := range cols {
			qCols = append(qCols, quoteMySQLIdent(c))
			placeholders = append(placeholders, "?")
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
		for _, c := range sortedKeys(mut.Values) {
			sets = append(sets, quoteMySQLIdent(c)+" = ?")
			if mut.Values[c] == nil {
				args = append(args, nil)
			} else {
				args = append(args, *mut.Values[c])
			}
		}
		for _, k := range sortedKeys(mut.Keys) {
			if mut.Keys[k] == nil {
				wheres = append(wheres, quoteMySQLIdent(k)+" IS NULL")
			} else {
				wheres = append(wheres, quoteMySQLIdent(k)+" = ?")
				args = append(args, *mut.Keys[k])
			}
		}
		q := fmt.Sprintf("UPDATE %s SET %s WHERE %s LIMIT 1", fullTable, strings.Join(sets, ", "), strings.Join(wheres, " AND "))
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
		for _, k := range sortedKeys(mut.Keys) {
			if mut.Keys[k] == nil {
				wheres = append(wheres, quoteMySQLIdent(k)+" IS NULL")
			} else {
				wheres = append(wheres, quoteMySQLIdent(k)+" = ?")
				args = append(args, *mut.Keys[k])
			}
		}
		q := fmt.Sprintf("DELETE FROM %s WHERE %s LIMIT 1", fullTable, strings.Join(wheres, " AND "))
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

func (m *Manager) MysqlExecSQL(ctx context.Context, connID, dbName, sqlText string, maxRows int) (QueryResult, error) {
	sqlText = strings.TrimSpace(sqlText)
	if sqlText == "" {
		return QueryResult{}, apperr.New("dbclient.sql_empty", "SQL statement is empty")
	}
	if maxRows <= 0 || maxRows > 2000 {
		maxRows = defaultConsoleMaxRows
	}

	db, _, err := m.getMySQLDB(ctx, connID)
	if err != nil {
		return QueryResult{}, err
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return QueryResult{}, err
	}
	defer conn.Close()

	if dbName != "" {
		if _, err := conn.ExecContext(ctx, "USE "+quoteMySQLIdent(dbName)); err != nil {
			return QueryResult{}, err
		}
	}

	stmts := splitSQLStatements(sqlText)
	if len(stmts) == 0 {
		return QueryResult{}, apperr.New("dbclient.no_executable_sql", "no executable SQL found")
	}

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

// MysqlBackup streams `mysqldump | gzip` from the remote server (or Docker container) directly to localPath.
func (m *Manager) MysqlBackup(ctx context.Context, connID, dbName, localPath string, onProgress func(BackupProgress)) (int64, error) {
	meta, pwd, err := m.getConnAndPassword(connID)
	if err != nil {
		return 0, err
	}
	m.vault.BeginActiveOp()
	defer m.vault.EndActiveOp()

	taskID := store.NewID("bak")
	targetArgs := "--all-databases"
	if strings.TrimSpace(dbName) != "" {
		targetArgs = "--databases " + sshpool.ShellQuote(dbName)
	}

	// Build a minimal remote command using a 0600 temp option file (works on MySQL 5.7-9.x & MariaDB, no cmdline password).
	dumpFlags := fmt.Sprintf("--single-transaction --no-tablespaces --routines --triggers %s", targetArgs)
	var remoteCmd string
	if meta.Source == "docker" && meta.ContainerName != "" {
		inner := fmt.Sprintf(
			`f="$(mktemp /tmp/.sp_my_XXXXXX)"; trap 'rm -f "$f"' EXIT; chmod 600 "$f"; cat > "$f"; if command -v mariadb-dump >/dev/null 2>&1; then _D=mariadb-dump; else _D=mysqldump; fi; "$_D" --defaults-extra-file="$f" %s`,
			dumpFlags,
		)
		remoteCmd = fmt.Sprintf(
			`rcf="$(mktemp /tmp/.sp_rc_XXXXXX)"; trap 'rm -f "$rcf"' EXIT; (docker exec -i %s sh -c %s; echo $? > "$rcf") | gzip -c; exit "$(cat "$rcf" 2>/dev/null || echo 1)"`,
			sshpool.ShellQuote(meta.ContainerName),
			sshpool.ShellQuote(inner),
		)
	} else {
		remoteCmd = fmt.Sprintf(
			`f="$(mktemp /tmp/.sp_my_XXXXXX)"; trap 'rm -f "$f"' EXIT; chmod 600 "$f"; cat > "$f"; if command -v mariadb-dump >/dev/null 2>&1; then _D=mariadb-dump; else _D=mysqldump; fi; ("$_D" --defaults-extra-file="$f" -h %s -P %d %s; echo $? > "$f.rc") | gzip -c; rc="$(cat "$f.rc" 2>/dev/null || echo 1)"; rm -f "$f.rc"; exit "$rc"`,
			sshpool.ShellQuote(meta.Addr),
			meta.Port,
			dumpFlags,
		)
	}

	pcmd, err := m.pool.StartPipeCommand(ctx, meta.HostID, remoteCmd)
	if err != nil {
		return 0, err
	}
	defer pcmd.Close()

	// Write [client] config with escaped quotes to stdin.
	var cfgBuf bytes.Buffer
	cfgBuf.WriteString("[client]\n")
	if meta.Username != "" {
		cfgBuf.WriteString("user=" + escapeMySQLOptionVal(meta.Username) + "\n")
	}
	if pwd != "" {
		cfgBuf.WriteString("password=" + escapeMySQLOptionVal(pwd) + "\n")
	}
	_, _ = pcmd.Stdin.Write(cfgBuf.Bytes())
	_ = pcmd.Stdin.Close()
	clear(cfgBuf.Bytes())

	tmpPath := localPath + ".part"
	outFile, err := os.Create(tmpPath)
	if err != nil {
		pcmd.Close()
		return 0, err
	}

	buf := make([]byte, 32*1024)
	var total int64
	lastEmit := time.Time{}
	var copyErr error
	for {
		n, rerr := pcmd.Stdout.Read(buf)
		if n > 0 {
			if _, werr := outFile.Write(buf[:n]); werr != nil {
				copyErr = werr
				break
			}
			total += int64(n)
			if onProgress != nil && time.Since(lastEmit) > 150*time.Millisecond {
				onProgress(BackupProgress{TaskID: taskID, ConnID: connID, Database: dbName, Bytes: total})
				lastEmit = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			copyErr = rerr
			break
		}
	}
	_ = outFile.Close()
	waitErr := pcmd.Wait()

	if copyErr != nil || waitErr != nil {
		_ = os.Remove(tmpPath)
		errMsg := strings.TrimSpace(pcmd.Stderr.String())
		if errMsg == "" && copyErr != nil {
			errMsg = copyErr.Error()
		}
		if errMsg == "" && waitErr != nil {
			errMsg = waitErr.Error()
		}
		if onProgress != nil {
			onProgress(BackupProgress{TaskID: taskID, ConnID: connID, Database: dbName, Bytes: total, Done: true, Error: errMsg})
		}
		return 0, apperr.New("dbclient.backup_failed", "{tool} backup failed: {output}", "tool", "mysqldump", "output", errMsg)
	}
	if err := os.Rename(tmpPath, localPath); err != nil {
		_ = os.Remove(tmpPath)
		return total, err
	}

	if onProgress != nil {
		onProgress(BackupProgress{TaskID: taskID, ConnID: connID, Database: dbName, Bytes: total, Done: true, LocalPath: localPath})
	}
	return total, nil
}

func escapeMySQLOptionVal(s string) string {
	esc := strings.ReplaceAll(s, `\`, `\\`)
	esc = strings.ReplaceAll(esc, `"`, `\"`)
	return `"` + esc + `"`
}

// ExportQueryResult writes a QueryResult to a local CSV or JSON file.
func ExportQueryResult(res QueryResult, format, localPath string) error {
	switch strings.ToLower(format) {
	case "json":
		records := make([]map[string]any, 0, len(res.Rows))
		for _, row := range res.Rows {
			rec := make(map[string]any, len(res.Columns))
			for i, col := range res.Columns {
				if i < len(row) {
					if row[i].Null {
						rec[col.Name] = nil
					} else {
						rec[col.Name] = row[i].Value
					}
				}
			}
			records = append(records, rec)
		}
		data, err := json.MarshalIndent(records, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(localPath, data, 0o644)

	case "csv":
		f, err := os.Create(localPath)
		if err != nil {
			return err
		}
		defer f.Close()
		// UTF-8 BOM for Excel compatibility
		_, _ = f.Write([]byte{0xEF, 0xBB, 0xBF})
		w := csv.NewWriter(f)
		header := make([]string, len(res.Columns))
		for i, c := range res.Columns {
			header[i] = c.Name
		}
		if err := w.Write(header); err != nil {
			return err
		}
		for _, row := range res.Rows {
			rec := make([]string, len(res.Columns))
			for i := range res.Columns {
				if i < len(row) && !row[i].Null {
					rec[i] = row[i].Value
				}
			}
			if err := w.Write(rec); err != nil {
				return err
			}
		}
		w.Flush()
		return w.Error()

	default:
		return apperr.New("dbclient.export_format_unsupported", "unsupported export format: {format}", "format", format)
	}
}

func scanSQLRows(rows *sql.Rows, maxRows int) (QueryResult, error) {
	colTypes, err := rows.ColumnTypes()
	if err != nil {
		return QueryResult{}, err
	}
	cols := make([]QueryColumn, len(colTypes))
	for i, ct := range colTypes {
		dbType := strings.ToUpper(ct.DatabaseTypeName())
		isBlob := strings.Contains(dbType, "BLOB") || strings.Contains(dbType, "BINARY") || dbType == "BYTEA"
		cols[i] = QueryColumn{
			Name:   ct.Name(),
			Type:   dbType,
			IsBlob: isBlob,
		}
	}

	outRows := [][]QueryCell{}
	truncated := false
	rawVals := make([]any, len(cols))
	dest := make([]any, len(cols))
	for i := range rawVals {
		dest[i] = &rawVals[i]
	}

	for rows.Next() {
		if maxRows > 0 && len(outRows) >= maxRows {
			truncated = true
			break
		}
		if err := rows.Scan(dest...); err != nil {
			return QueryResult{}, err
		}
		cells := make([]QueryCell, len(cols))
		for i, v := range rawVals {
			cells[i] = formatSQLCell(v, cols[i].IsBlob)
		}
		outRows = append(outRows, cells)
	}
	if err := rows.Err(); err != nil {
		return QueryResult{}, err
	}
	return QueryResult{
		Columns:   cols,
		Rows:      outRows,
		Truncated: truncated,
	}, nil
}

func formatSQLCell(v any, hintBlob bool) QueryCell {
	if v == nil {
		return QueryCell{Null: true}
	}
	switch x := v.(type) {
	case []byte:
		if hintBlob && !utf8.Valid(x) {
			if len(x) > 64 {
				return QueryCell{Value: "0x" + hex.EncodeToString(x[:64]) + fmt.Sprintf("… (%d B)", len(x)), IsBlob: true}
			}
			return QueryCell{Value: "0x" + hex.EncodeToString(x), IsBlob: true}
		}
		if !utf8.Valid(x) {
			return QueryCell{Value: "0x" + hex.EncodeToString(x), IsBlob: true}
		}
		return QueryCell{Value: string(x)}
	case time.Time:
		return QueryCell{Value: x.Format("2006-01-02 15:04:05")}
	case string:
		return QueryCell{Value: x}
	default:
		return QueryCell{Value: fmt.Sprint(x)}
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// splitSQLStatements splits a multi-statement SQL script by semicolons outside quotes, dollar-quotes, and comments.
func splitSQLStatements(src string) []string {
	return splitSQLStatementsDialect(src, false)
}

func matchDollarQuoteTag(runes []rune, start int) (string, bool) {
	if start >= len(runes) || runes[start] != '$' {
		return "", false
	}
	for j := start + 1; j < len(runes); j++ {
		c := runes[j]
		if c == '$' {
			return string(runes[start : j+1]), true
		}
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
			return "", false
		}
		if j == start+1 && c >= '0' && c <= '9' {
			return "", false
		}
	}
	return "", false
}

func splitSQLStatementsDialect(src string, isPG bool) []string {
	var stmts []string
	var cur strings.Builder
	var quote rune
	pgEscapeStr := false
	dollarTag := ""
	inLineComment := false
	inBlockComment := false

	runes := []rune(src)
	for i := 0; i < len(runes); i++ {
		ch := runes[i]
		next := rune(0)
		if i+1 < len(runes) {
			next = runes[i+1]
		}

		if inLineComment {
			cur.WriteRune(ch)
			if ch == '\n' {
				inLineComment = false
			}
			continue
		}
		if inBlockComment {
			cur.WriteRune(ch)
			if ch == '*' && next == '/' {
				cur.WriteRune(next)
				i++
				inBlockComment = false
			}
			continue
		}
		if dollarTag != "" {
			tagRunes := []rune(dollarTag)
			if i+len(tagRunes) <= len(runes) && string(runes[i:i+len(tagRunes)]) == dollarTag {
				cur.WriteString(dollarTag)
				i += len(tagRunes) - 1
				dollarTag = ""
				continue
			}
			cur.WriteRune(ch)
			continue
		}
		if quote != 0 {
			cur.WriteRune(ch)
			allowBackslash := (!isPG && quote != '`') || (isPG && pgEscapeStr && quote == '\'')
			if ch == '\\' && allowBackslash && next != 0 {
				cur.WriteRune(next)
				i++
				continue
			}
			if ch == quote {
				if next == quote {
					cur.WriteRune(next)
					i++
				} else {
					quote = 0
					pgEscapeStr = false
				}
			}
			continue
		}

		if ch == '-' && next == '-' {
			inLineComment = true
			cur.WriteRune(ch)
			continue
		}
		if !isPG && ch == '#' {
			inLineComment = true
			cur.WriteRune(ch)
			continue
		}
		if ch == '/' && next == '*' {
			inBlockComment = true
			cur.WriteRune(ch)
			cur.WriteRune(next)
			i++
			continue
		}
		if ch == '$' {
			if tag, ok := matchDollarQuoteTag(runes, i); ok {
				dollarTag = tag
				cur.WriteString(tag)
				i += len([]rune(tag)) - 1
				continue
			}
		}
		if isPG && (ch == 'E' || ch == 'e') && next == '\'' {
			prevOK := i == 0 || !((runes[i-1] >= 'a' && runes[i-1] <= 'z') || (runes[i-1] >= 'A' && runes[i-1] <= 'Z') || (runes[i-1] >= '0' && runes[i-1] <= '9') || runes[i-1] == '_')
			if prevOK {
				quote = '\''
				pgEscapeStr = true
				cur.WriteRune(ch)
				cur.WriteRune(next)
				i++
				continue
			}
		}
		if ch == '\'' || ch == '"' || ch == '`' {
			quote = ch
			pgEscapeStr = false
			cur.WriteRune(ch)
			continue
		}
		if ch == ';' {
			if s := strings.TrimSpace(cur.String()); s != "" {
				stmts = append(stmts, s)
			}
			cur.Reset()
			continue
		}
		cur.WriteRune(ch)
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		stmts = append(stmts, s)
	}
	return stmts
}

func looksLikeQuery(stmt string) bool {
	// Skip leading comments and whitespace to inspect the first SQL keyword.
	s := strings.TrimSpace(stmt)
	for {
		if strings.HasPrefix(s, "--") || strings.HasPrefix(s, "#") {
			if nl := strings.IndexByte(s, '\n'); nl >= 0 {
				s = strings.TrimSpace(s[nl+1:])
				continue
			}
			return false
		}
		if strings.HasPrefix(s, "/*") {
			if end := strings.Index(s, "*/"); end >= 0 {
				s = strings.TrimSpace(s[end+2:])
				continue
			}
			return false
		}
		break
	}
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return false
	}
	kw := strings.ToUpper(fields[0])
	switch kw {
	case "SELECT", "SHOW", "DESCRIBE", "DESC", "EXPLAIN", "WITH", "TABLE", "VALUES":
		return true
	case "INSERT", "UPDATE", "DELETE":
		// Support PostgreSQL / MariaDB `INSERT/UPDATE/DELETE ... RETURNING ...`
		if hasTopLevelKeyword(s, "RETURNING") {
			return true
		}
	}
	return false
}

func hasTopLevelKeyword(sqlText, keyword string) bool {
	upper := strings.ToUpper(sqlText)
	kwLen := len(keyword)
	inSingle, inDouble, inLineCmt, inBlockCmt := false, false, false, false
	for i := 0; i < len(upper); i++ {
		c := upper[i]
		if inLineCmt {
			if c == '\n' {
				inLineCmt = false
			}
			continue
		}
		if inBlockCmt {
			if c == '*' && i+1 < len(upper) && upper[i+1] == '/' {
				inBlockCmt = false
				i++
			}
			continue
		}
		if inSingle {
			if c == '\'' {
				if i+1 < len(upper) && upper[i+1] == '\'' {
					i++
				} else {
					inSingle = false
				}
			}
			continue
		}
		if inDouble {
			if c == '"' {
				inDouble = false
			}
			continue
		}
		if c == '-' && i+1 < len(upper) && upper[i+1] == '-' {
			inLineCmt = true
			continue
		}
		if c == '/' && i+1 < len(upper) && upper[i+1] == '*' {
			inBlockCmt = true
			i++
			continue
		}
		if c == '\'' {
			inSingle = true
			continue
		}
		if c == '"' {
			inDouble = true
			continue
		}
		if i+kwLen <= len(upper) && upper[i:i+kwLen] == keyword {
			prevOK := i == 0 || !isIdentByte(upper[i-1])
			nextOK := i+kwLen == len(upper) || !isIdentByte(upper[i+kwLen])
			if prevOK && nextOK {
				return true
			}
		}
	}
	return false
}

func isIdentByte(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_'
}
