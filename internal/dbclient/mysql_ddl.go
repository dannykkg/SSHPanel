package dbclient

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// BuildMySQLCreateTableDDL builds a CREATE TABLE statement from DDLTableSpec.
func BuildMySQLCreateTableDDL(spec DDLTableSpec) (string, error) {
	if strings.TrimSpace(spec.Table) == "" {
		return "", errors.New("表名不能为空")
	}
	if len(spec.Columns) == 0 {
		return "", errors.New("至少需要定义一个字段")
	}

	var defs []string
	var pks []string
	for _, c := range spec.Columns {
		if c.Drop {
			continue
		}
		if strings.TrimSpace(c.Name) == "" || strings.TrimSpace(c.Type) == "" {
			return "", errors.New("字段名与字段类型不能为空")
		}
		defs = append(defs, "  "+formatMySQLColDef(c))
		if c.PrimaryKey {
			pks = append(pks, quoteMySQLIdent(c.Name))
		}
	}
	if len(defs) == 0 {
		return "", errors.New("至少需要定义一个有效字段")
	}
	if len(pks) > 0 {
		defs = append(defs, fmt.Sprintf("  PRIMARY KEY (%s)", strings.Join(pks, ", ")))
	}
	for _, idx := range spec.Indexes {
		if idx.Drop || len(idx.Columns) == 0 {
			continue
		}
		var qCols []string
		for _, cn := range idx.Columns {
			qCols = append(qCols, quoteMySQLIdent(cn))
		}
		kind := "INDEX"
		if idx.Unique {
			kind = "UNIQUE INDEX"
		}
		idxName := strings.TrimSpace(idx.Name)
		if idxName == "" {
			idxName = "idx_" + strings.Join(idx.Columns, "_")
		}
		defs = append(defs, fmt.Sprintf("  %s %s (%s)", kind, quoteMySQLIdent(idxName), strings.Join(qCols, ", ")))
	}

	target := quoteMySQLIdent(spec.Table)
	if strings.TrimSpace(spec.Database) != "" {
		target = quoteMySQLIdent(spec.Database) + "." + target
	}
	engine := spec.Engine
	if engine == "" {
		engine = "InnoDB"
	}
	charset := spec.Charset
	if charset == "" {
		charset = "utf8mb4"
	}
	tail := fmt.Sprintf("ENGINE=%s DEFAULT CHARSET=%s", engine, charset)
	if strings.TrimSpace(spec.Comment) != "" {
		tail += fmt.Sprintf(" COMMENT=%s", quoteSQLString(spec.Comment))
	}

	return fmt.Sprintf("CREATE TABLE %s (\n%s\n) %s;", target, strings.Join(defs, ",\n"), tail), nil
}

// BuildMySQLAlterTableDDL builds an ALTER TABLE statement comparing desired columns/indexes.
func BuildMySQLAlterTableDDL(spec DDLTableSpec) (string, error) {
	if strings.TrimSpace(spec.Table) == "" {
		return "", errors.New("表名不能为空")
	}
	var ops []string
	for _, c := range spec.Columns {
		if c.Unchanged && !c.Drop {
			continue
		}
		orig := strings.TrimSpace(c.OriginalName)
		name := strings.TrimSpace(c.Name)
		if c.Drop {
			targetCol := orig
			if targetCol == "" {
				targetCol = name
			}
			if targetCol != "" {
				ops = append(ops, fmt.Sprintf("  DROP COLUMN %s", quoteMySQLIdent(targetCol)))
			}
			continue
		}
		if name == "" || strings.TrimSpace(c.Type) == "" {
			return "", errors.New("字段名与字段类型不能为空")
		}
		if orig == "" {
			ops = append(ops, fmt.Sprintf("  ADD COLUMN %s", formatMySQLColDef(c)))
		} else if orig != name {
			ops = append(ops, fmt.Sprintf("  CHANGE COLUMN %s %s", quoteMySQLIdent(orig), formatMySQLColDef(c)))
		} else {
			ops = append(ops, fmt.Sprintf("  MODIFY COLUMN %s", formatMySQLColDef(c)))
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
				ops = append(ops, fmt.Sprintf("  DROP INDEX %s", quoteMySQLIdent(targetIdx)))
			}
			continue
		}
		if len(idx.Columns) == 0 {
			continue
		}
		if origIdx != "" {
			ops = append(ops, fmt.Sprintf("  DROP INDEX %s", quoteMySQLIdent(origIdx)))
		}
		var qCols []string
		for _, cn := range idx.Columns {
			qCols = append(qCols, quoteMySQLIdent(cn))
		}
		if idxName == "" {
			idxName = "idx_" + strings.Join(idx.Columns, "_")
		}
		kind := "ADD INDEX"
		if idx.Unique {
			kind = "ADD UNIQUE INDEX"
		}
		ops = append(ops, fmt.Sprintf("  %s %s (%s)", kind, quoteMySQLIdent(idxName), strings.Join(qCols, ", ")))
	}
	if len(ops) == 0 {
		return "", errors.New("没有检测到表结构变更")
	}

	target := quoteMySQLIdent(spec.Table)
	if strings.TrimSpace(spec.Database) != "" {
		target = quoteMySQLIdent(spec.Database) + "." + target
	}
	return fmt.Sprintf("ALTER TABLE %s\n%s;", target, strings.Join(ops, ",\n")), nil
}

func formatMySQLColDef(c DDLColumnSpec) string {
	var b strings.Builder
	b.WriteString(quoteMySQLIdent(c.Name))
	b.WriteByte(' ')
	b.WriteString(strings.TrimSpace(c.Type))
	if !c.Nullable || c.PrimaryKey {
		b.WriteString(" NOT NULL")
	} else {
		b.WriteString(" NULL")
	}
	if c.AutoIncrement {
		b.WriteString(" AUTO_INCREMENT")
	}
	if c.Default != nil && !c.AutoIncrement {
		dv := strings.TrimSpace(*c.Default)
		if isRawSQLDefaultExpr(dv) {
			b.WriteString(" DEFAULT " + dv)
		} else {
			b.WriteString(" DEFAULT " + quoteSQLString(*c.Default))
		}
	}
	if strings.TrimSpace(c.Comment) != "" {
		b.WriteString(" COMMENT " + quoteSQLString(c.Comment))
	}
	return b.String()
}

func isRawSQLDefaultExpr(v string) bool {
	u := strings.ToUpper(strings.TrimSpace(v))
	return u == "CURRENT_TIMESTAMP" ||
		u == "CURRENT_TIMESTAMP()" ||
		u == "NOW()" ||
		u == "NULL" ||
		strings.HasPrefix(u, "CURRENT_TIMESTAMP ON UPDATE")
}

func quoteSQLString(s string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `'`, `''`) + "'"
}

func (m *Manager) MysqlDropTable(ctx context.Context, connID, dbName, table string, truncate bool) error {
	db, _, err := m.getMySQLDB(ctx, connID)
	if err != nil {
		return err
	}
	target := fmt.Sprintf("%s.%s", quoteMySQLIdent(dbName), quoteMySQLIdent(table))
	q := "DROP TABLE " + target
	if truncate {
		q = "TRUNCATE TABLE " + target
	}
	_, err = db.ExecContext(ctx, q)
	return err
}
