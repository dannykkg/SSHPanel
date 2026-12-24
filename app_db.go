package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"sshpanel/internal/apperr"
	"sshpanel/internal/dbclient"
	"sshpanel/internal/i18n"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

// --- DB Connections CRUD & Discovery ---

func (a *App) DiscoverHostDBs(hostID string) ([]dbclient.DiscoveredDB, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 18*time.Second)
	defer cancel()
	return a.dbMgr.DiscoverHostDBs(ctx, hostID)
}

func (a *App) ListDBConns(hostID string) []store.DBConnMeta {
	return a.store.ListDBConns(hostID)
}

func (a *App) SaveDBConn(meta store.DBConnMeta, password string) (store.DBConnMeta, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return store.DBConnMeta{}, err
	}
	saved, err := a.store.SaveDBConn(meta)
	if err != nil {
		return store.DBConnMeta{}, err
	}
	if password != "" {
		sec := &vault.DBSecret{ID: saved.ID, Password: []byte(password)}
		defer sec.Zero()
		if err := a.vault.SetDBSecret(sec); err != nil {
			return store.DBConnMeta{}, err
		}
	}
	a.dbMgr.CloseConn(saved.ID)
	return saved, nil
}

func (a *App) ClearDBConnPassword(id string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	a.dbMgr.CloseConn(id)
	return a.vault.DeleteDBSecret(id)
}

func (a *App) DeleteDBConn(id string) error {
	if err := a.vault.RequireUnlocked(); err != nil {
		return err
	}
	a.dbMgr.CloseConn(id)
	_ = a.vault.DeleteDBSecret(id)
	return a.store.DeleteDBConn(id)
}

func (a *App) TestDBConn(meta store.DBConnMeta, password string) (string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.TestConn(ctx, meta, password)
}

func (a *App) CloseDBConn(id string) {
	a.dbMgr.CloseConn(id)
}

func (a *App) ListActiveDBConns(hostID string) []string {
	return a.dbMgr.ListActiveConns(hostID)
}

// --- MySQL / MariaDB ---

func (a *App) MysqlOverview(connID string) (dbclient.SQLOverview, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.MysqlOverview(ctx, connID)
}

func (a *App) MysqlKillProcess(connID, procID string) error {
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	return a.dbMgr.MysqlKillProcess(ctx, connID, procID)
}

func (a *App) MysqlListTables(connID, dbName string) ([]dbclient.TableSummary, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.MysqlListTables(ctx, connID, dbName)
}

func (a *App) MysqlTableSchema(connID, dbName, table string) (dbclient.TableSchema, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.MysqlTableSchema(ctx, connID, dbName, table)
}

func (a *App) PreviewMySQLDDL(spec dbclient.DDLTableSpec, isAlter bool) (string, error) {
	if isAlter {
		return dbclient.BuildMySQLAlterTableDDL(spec)
	}
	return dbclient.BuildMySQLCreateTableDDL(spec)
}

func (a *App) MysqlDropTable(connID, dbName, table string, truncate bool) error {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return a.dbMgr.MysqlDropTable(ctx, connID, dbName, table, truncate)
}

func (a *App) MysqlQueryTableRows(connID, dbName, table string, page, pageSize int, orderBy, orderDir, whereSQL string) (dbclient.QueryResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	return a.dbMgr.MysqlQueryTableRows(ctx, connID, dbName, table, page, pageSize, orderBy, orderDir, whereSQL)
}

func (a *App) MysqlMutateRow(connID, dbName, table string, mut dbclient.RowMutation) (int64, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.MysqlMutateRow(ctx, connID, dbName, table, mut)
}

func (a *App) MysqlExecSQL(connID, dbName, sqlText string, maxRows int) (dbclient.QueryResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
	defer cancel()
	return a.dbMgr.MysqlExecSQL(ctx, connID, dbName, sqlText, maxRows)
}

func (a *App) MysqlBackupDialog(connID, dbName string) (string, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	name := dbName
	if strings.TrimSpace(name) == "" {
		name = "all-databases"
	}
	defName := fmt.Sprintf("%s_%s.sql.gz", name, time.Now().Format("20060102_150405"))
	sanitizeMacWindowAppearance()
	localPath, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:                i18n.T("app.dialog.export_mysql"),
		DefaultDirectory:     defaultDownloadDir(),
		DefaultFilename:      defName,
		CanCreateDirectories: true,
	})
	if err != nil || localPath == "" {
		return "", err
	}
	_, err = a.dbMgr.MysqlBackup(a.ctx, connID, dbName, localPath, func(p dbclient.BackupProgress) {
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "db:backup:progress", p)
		}
	})
	if err != nil {
		return "", err
	}
	return localPath, nil
}

// --- Redis ---

func (a *App) RedisOverview(connID string, dbIndex int) (dbclient.RedisOverview, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.RedisOverview(ctx, connID, dbIndex)
}

func (a *App) RedisScanKeys(connID string, dbIndex int, pattern string, cursor uint64, count int64) (dbclient.RedisScanResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.RedisScanKeys(ctx, connID, dbIndex, pattern, cursor, count)
}

func (a *App) RedisGetKey(connID string, dbIndex int, key string) (dbclient.RedisKeyValue, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.RedisGetKey(ctx, connID, dbIndex, key)
}

func (a *App) RedisSetString(connID string, dbIndex int, key, value string, ttlSec int64, keepTTL bool) error {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.RedisSetString(ctx, connID, dbIndex, key, value, ttlSec, keepTTL)
}

func (a *App) RedisMutateCollection(connID string, dbIndex int, op dbclient.RedisCollectionOp) error {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.RedisMutateCollection(ctx, connID, dbIndex, op)
}

func (a *App) RedisSetTTL(connID string, dbIndex int, key string, ttlSec int64) error {
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	return a.dbMgr.RedisSetTTL(ctx, connID, dbIndex, key, ttlSec)
}

func (a *App) RedisDeleteKeys(connID string, dbIndex int, keys []string) (int64, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.RedisDeleteKeys(ctx, connID, dbIndex, keys)
}

func (a *App) RedisDeletePrefix(connID string, dbIndex int, prefix string) (int64, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
	defer cancel()
	return a.dbMgr.RedisDeletePrefix(ctx, connID, dbIndex, prefix)
}

func (a *App) RedisExecCommand(connID string, dbIndex int, cmdLine string) (dbclient.RedisCmdResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return a.dbMgr.RedisExecCommand(ctx, connID, dbIndex, cmdLine)
}

// --- PostgreSQL ---

func (a *App) PgOverview(connID string) (dbclient.SQLOverview, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.PgOverview(ctx, connID)
}

func (a *App) PgKillProcess(connID, pid string) error {
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	return a.dbMgr.PgKillProcess(ctx, connID, pid)
}

func (a *App) PgListSchemas(connID, dbName string) ([]string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.PgListSchemas(ctx, connID, dbName)
}

func (a *App) PgListTables(connID, dbName, schema string) ([]dbclient.TableSummary, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.PgListTables(ctx, connID, dbName, schema)
}

func (a *App) PgTableSchema(connID, dbName, schema, table string) (dbclient.TableSchema, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.PgTableSchema(ctx, connID, dbName, schema, table)
}

func (a *App) PreviewPGDDL(spec dbclient.DDLTableSpec, isAlter bool) (string, error) {
	if isAlter {
		return dbclient.BuildPGAlterTableDDL(spec)
	}
	return dbclient.BuildPGCreateTableDDL(spec)
}

func (a *App) PgDropTable(connID, dbName, schema, table string, truncate bool) error {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return a.dbMgr.PgDropTable(ctx, connID, dbName, schema, table, truncate)
}

func (a *App) PgQueryTableRows(connID, dbName, schema, table string, page, pageSize int, orderBy, orderDir, whereSQL string) (dbclient.QueryResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	return a.dbMgr.PgQueryTableRows(ctx, connID, dbName, schema, table, page, pageSize, orderBy, orderDir, whereSQL)
}

func (a *App) PgMutateRow(connID, dbName, schema, table string, mut dbclient.RowMutation) (int64, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.PgMutateRow(ctx, connID, dbName, schema, table, mut)
}

func (a *App) PgExecSQL(connID, dbName, sqlText string, maxRows int) (dbclient.QueryResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
	defer cancel()
	return a.dbMgr.PgExecSQL(ctx, connID, dbName, sqlText, maxRows)
}

func (a *App) PgBackupDialog(connID, dbName string) (string, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	name := dbName
	if strings.TrimSpace(name) == "" {
		name = "postgres"
	}
	defName := fmt.Sprintf("%s_%s.sql.gz", name, time.Now().Format("20060102_150405"))
	sanitizeMacWindowAppearance()
	localPath, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:                i18n.T("app.dialog.export_postgres"),
		DefaultDirectory:     defaultDownloadDir(),
		DefaultFilename:      defName,
		CanCreateDirectories: true,
	})
	if err != nil || localPath == "" {
		return "", err
	}
	_, err = a.dbMgr.PgBackup(a.ctx, connID, dbName, localPath, func(p dbclient.BackupProgress) {
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "db:backup:progress", p)
		}
	})
	if err != nil {
		return "", err
	}
	return localPath, nil
}

// --- MongoDB ---

func (a *App) MongoOverview(connID string) (dbclient.MongoOverview, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.MongoOverview(ctx, connID)
}

func (a *App) MongoListCollections(connID, dbName string) ([]dbclient.MongoCollectionSummary, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.MongoListCollections(ctx, connID, dbName)
}

func (a *App) MongoQueryDocs(connID, dbName, coll, filterJSON, sortJSON string, page, pageSize int) (dbclient.MongoQueryResult, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	return a.dbMgr.MongoQueryDocs(ctx, connID, dbName, coll, filterJSON, sortJSON, page, pageSize)
}

func (a *App) MongoSaveDoc(connID, dbName, coll, docExtJSON string, isNew bool) error {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.MongoSaveDoc(ctx, connID, dbName, coll, docExtJSON, isNew)
}

func (a *App) MongoDeleteDoc(connID, dbName, coll, idFilterExtJSON string) error {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.MongoDeleteDoc(ctx, connID, dbName, coll, idFilterExtJSON)
}

func (a *App) MongoListIndexes(connID, dbName, coll string) ([]dbclient.MongoIndexInfo, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	return a.dbMgr.MongoListIndexes(ctx, connID, dbName, coll)
}

func (a *App) MongoBackupDialog(connID, dbName string) (string, error) {
	if err := a.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	name := dbName
	if strings.TrimSpace(name) == "" {
		name = "mongo_all"
	}
	defName := fmt.Sprintf("%s_%s.archive.gz", name, time.Now().Format("20060102_150405"))
	sanitizeMacWindowAppearance()
	localPath, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:                i18n.T("app.dialog.export_mongo"),
		DefaultDirectory:     defaultDownloadDir(),
		DefaultFilename:      defName,
		CanCreateDirectories: true,
	})
	if err != nil || localPath == "" {
		return "", err
	}
	_, err = a.dbMgr.MongoBackup(a.ctx, connID, dbName, localPath, func(p dbclient.BackupProgress) {
		if a.ctx != nil {
			wailsRuntime.EventsEmit(a.ctx, "db:backup:progress", p)
		}
	})
	if err != nil {
		return "", err
	}
	return localPath, nil
}

// --- Query Result Export Dialog ---

func (a *App) ExportQueryResultDialog(res dbclient.QueryResult, format, baseName string) (string, error) {
	if format != "csv" && format != "json" {
		return "", apperr.New("app.export_format_unsupported", "only csv or json export is supported")
	}
	if strings.TrimSpace(baseName) == "" {
		baseName = "query_result"
	}
	defName := fmt.Sprintf("%s_%s.%s", baseName, time.Now().Format("20060102_150405"), format)
	sanitizeMacWindowAppearance()
	localPath, err := wailsRuntime.SaveFileDialog(a.ctx, wailsRuntime.SaveDialogOptions{
		Title:                i18n.T("app.dialog.export_query_result"),
		DefaultDirectory:     defaultDownloadDir(),
		DefaultFilename:      defName,
		CanCreateDirectories: true,
	})
	if err != nil || localPath == "" {
		return "", err
	}
	if err := dbclient.ExportQueryResult(res, format, localPath); err != nil {
		return "", err
	}
	return localPath, nil
}
