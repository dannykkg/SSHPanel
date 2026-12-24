package dbclient

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"sshpanel/internal/apperr"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
)

const maxJSSafeInt64 = 9007199254740991 // 2^53 - 1

// preserveUnsafeInt64 recursively wraps int64 values outside JS Number.MAX_SAFE_INTEGER
// into canonical Extended JSON {"$numberLong": "..."} so frontend JSON.parse never truncates 64-bit IDs.
func preserveUnsafeInt64(v any) any {
	switch x := v.(type) {
	case int64:
		if x > maxJSSafeInt64 || x < -maxJSSafeInt64 {
			return bson.D{{Key: "$numberLong", Value: strconv.FormatInt(x, 10)}}
		}
		return x
	case bson.D:
		out := make(bson.D, len(x))
		for i, elem := range x {
			out[i] = bson.E{Key: elem.Key, Value: preserveUnsafeInt64(elem.Value)}
		}
		return out
	case bson.A:
		out := make(bson.A, len(x))
		for i, item := range x {
			out[i] = preserveUnsafeInt64(item)
		}
		return out
	default:
		return v
	}
}

func marshalMongoDocSafeExtJSON(raw bson.D) (string, error) {
	safe := preserveUnsafeInt64(raw)
	ext, err := bson.MarshalExtJSON(safe, false, false)
	if err != nil {
		return "", err
	}
	return string(ext), nil
}

func (m *Manager) MongoOverview(ctx context.Context, connID string) (MongoOverview, error) {
	c, _, err := m.getMongoClient(ctx, connID)
	if err != nil {
		return MongoOverview{}, err
	}

	ov := MongoOverview{
		Databases: []MongoDBSummary{},
	}

	var status bson.M
	if err := c.Database("admin").RunCommand(ctx, bson.D{{Key: "serverStatus", Value: 1}}).Decode(&status); err == nil {
		if v, ok := status["version"].(string); ok {
			ov.Version = v
		}
		ov.UptimeSec = toInt64(status["uptime"])
		if conns, ok := status["connections"].(bson.M); ok {
			ov.Connections = int(toInt64(conns["current"]))
		}
		if se, ok := status["storageEngine"].(bson.M); ok {
			if name, ok := se["name"].(string); ok {
				ov.StorageEng = name
			}
		}
	}

	dbs, err := c.ListDatabases(ctx, bson.D{})
	if err == nil {
		for _, d := range dbs.Databases {
			colls, _ := c.Database(d.Name).ListCollectionNames(ctx, bson.D{})
			ov.Databases = append(ov.Databases, MongoDBSummary{
				Name:        d.Name,
				SizeBytes:   d.SizeOnDisk,
				SizeHuman:   humanBytes(d.SizeOnDisk),
				Collections: len(colls),
			})
		}
		sort.Slice(ov.Databases, func(i, j int) bool { return ov.Databases[i].Name < ov.Databases[j].Name })
	}

	return ov, nil
}

func (m *Manager) MongoListCollections(ctx context.Context, connID, dbName string) ([]MongoCollectionSummary, error) {
	c, _, err := m.getMongoClient(ctx, connID)
	if err != nil {
		return nil, err
	}
	names, err := c.Database(dbName).ListCollectionNames(ctx, bson.D{})
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	out := make([]MongoCollectionSummary, 0, len(names))
	for _, name := range names {
		var cnt int64
		var sz int64
		var stats bson.M
		if err := c.Database(dbName).RunCommand(ctx, bson.D{{Key: "collStats", Value: name}}).Decode(&stats); err == nil {
			cnt = toInt64(stats["count"])
			sz = toInt64(stats["size"])
		} else {
			cnt, _ = c.Database(dbName).Collection(name).EstimatedDocumentCount(ctx)
		}
		out = append(out, MongoCollectionSummary{
			Name:      name,
			Count:     cnt,
			SizeBytes: sz,
			SizeHuman: humanBytes(sz),
		})
	}
	return out, nil
}

func (m *Manager) MongoQueryDocs(ctx context.Context, connID, dbName, coll, filterJSON, sortJSON string, page, pageSize int) (MongoQueryResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 30
	} else if pageSize > maxTablePageSize {
		pageSize = maxTablePageSize
	}
	c, _, err := m.getMongoClient(ctx, connID)
	if err != nil {
		return MongoQueryResult{}, err
	}

	filterDoc := bson.D{}
	if f := strings.TrimSpace(filterJSON); f != "" && f != "{}" {
		if err := bson.UnmarshalExtJSON([]byte(f), false, &filterDoc); err != nil {
			return MongoQueryResult{}, apperr.Wrap(err, "dbclient.mongo_filter_invalid", "invalid filter JSON")
		}
	}
	findOpts := options.Find().SetSkip(int64((page - 1) * pageSize)).SetLimit(int64(pageSize))
	if s := strings.TrimSpace(sortJSON); s != "" && s != "{}" {
		var sortDoc bson.D
		if err := bson.UnmarshalExtJSON([]byte(s), false, &sortDoc); err != nil {
			return MongoQueryResult{}, apperr.Wrap(err, "dbclient.mongo_sort_invalid", "invalid sort JSON")
		}
		findOpts.SetSort(sortDoc)
	}

	t0 := time.Now()
	collection := c.Database(dbName).Collection(coll)
	cur, err := collection.Find(ctx, filterDoc, findOpts)
	if err != nil {
		return MongoQueryResult{}, err
	}
	defer cur.Close(ctx)

	docs := []string{}
	for cur.Next(ctx) {
		var raw bson.D
		if err := cur.Decode(&raw); err != nil {
			return MongoQueryResult{}, err
		}
		ext, err := marshalMongoDocSafeExtJSON(raw)
		if err != nil {
			return MongoQueryResult{}, err
		}
		docs = append(docs, ext)
	}
	if err := cur.Err(); err != nil {
		return MongoQueryResult{}, err
	}

	var total int64
	if len(filterDoc) == 0 {
		total, _ = collection.EstimatedDocumentCount(ctx)
	} else {
		total, _ = collection.CountDocuments(ctx, filterDoc)
	}

	return MongoQueryResult{
		Documents:  docs,
		TotalCount: total,
		DurationMs: time.Since(t0).Milliseconds(),
	}, nil
}

// MongoSaveDoc inserts a new document (when isNew is true) or replaces an existing document by its `_id`.
func (m *Manager) MongoSaveDoc(ctx context.Context, connID, dbName, coll, docExtJSON string, isNew bool) error {
	c, _, err := m.getMongoClient(ctx, connID)
	if err != nil {
		return err
	}
	var doc bson.D
	if err := bson.UnmarshalExtJSON([]byte(strings.TrimSpace(docExtJSON)), false, &doc); err != nil {
		return apperr.Wrap(err, "dbclient.mongo_doc_invalid", "invalid document Extended JSON")
	}
	collection := c.Database(dbName).Collection(coll)
	if isNew {
		_, err = collection.InsertOne(ctx, doc)
		return err
	}

	var idVal any
	hasID := false
	for _, elem := range doc {
		if elem.Key == "_id" {
			idVal = elem.Value
			hasID = true
			break
		}
	}
	if !hasID {
		return apperr.New("dbclient.mongo_update_id_required", "the document to update must contain an _id field")
	}
	res, err := collection.ReplaceOne(ctx, bson.D{{Key: "_id", Value: idVal}}, doc)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return apperr.New("dbclient.mongo_doc_not_found", "no document matches this _id")
	}
	return nil
}

func (m *Manager) MongoDeleteDoc(ctx context.Context, connID, dbName, coll, idFilterExtJSON string) error {
	c, _, err := m.getMongoClient(ctx, connID)
	if err != nil {
		return err
	}
	var filter bson.D
	if err := bson.UnmarshalExtJSON([]byte(strings.TrimSpace(idFilterExtJSON)), false, &filter); err != nil {
		return apperr.Wrap(err, "dbclient.mongo_id_invalid", "invalid _id filter")
	}
	if len(filter) == 0 {
		return apperr.New("dbclient.mongo_delete_id_required", "an _id is required to delete a document")
	}
	res, err := c.Database(dbName).Collection(coll).DeleteOne(ctx, filter)
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return apperr.New("dbclient.mongo_delete_not_found", "no document matches this _id (0 deleted)")
	}
	return nil
}

func (m *Manager) MongoListIndexes(ctx context.Context, connID, dbName, coll string) ([]MongoIndexInfo, error) {
	c, _, err := m.getMongoClient(ctx, connID)
	if err != nil {
		return nil, err
	}
	cur, err := c.Database(dbName).Collection(coll).Indexes().List(ctx)
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []MongoIndexInfo{}
	for cur.Next(ctx) {
		var raw bson.M
		if err := cur.Decode(&raw); err == nil {
			info := MongoIndexInfo{
				Name: fmt.Sprint(raw["name"]),
			}
			if u, ok := raw["unique"].(bool); ok {
				info.Unique = u
			}
			if k, ok := raw["key"]; ok {
				if b, err := bson.MarshalExtJSON(k, false, false); err == nil {
					info.Keys = string(b)
				}
			}
			out = append(out, info)
		}
	}
	return out, nil
}

// MongoBackup streams `mongodump --archive --gzip` directly to localPath.
func (m *Manager) MongoBackup(ctx context.Context, connID, dbName, localPath string, onProgress func(BackupProgress)) (int64, error) {
	meta, pwd, err := m.getConnAndPassword(connID)
	if err != nil {
		return 0, err
	}
	m.vault.BeginActiveOp()
	defer m.vault.EndActiveOp()

	taskID := store.NewID("bak")

	// Build mongodb URI passed via stdin into a 0600 temp config so password isn't in ps args.
	// Inside a Docker container, mongod listens on its internal 127.0.0.1:27017 rather than the host-mapped port.
	mongoHost := fmt.Sprintf("%s:%d", meta.Addr, meta.Port)
	if meta.Source == "docker" && meta.ContainerName != "" {
		mongoHost = "127.0.0.1:27017"
	}
	u := &url.URL{
		Scheme: "mongodb",
		Host:   mongoHost,
	}
	if meta.Username != "" {
		u.User = url.UserPassword(meta.Username, pwd)
		authDB := meta.DefaultDB
		if authDB == "" {
			authDB = "admin"
		}
		q := u.Query()
		q.Set("authSource", authDB)
		u.RawQuery = q.Encode()
	}
	uri := u.String()
	dbFlag := ""
	if strings.TrimSpace(dbName) != "" {
		dbFlag = " --db " + sshpool.ShellQuote(dbName)
	}

	var remoteCmd string
	if meta.Source == "docker" && meta.ContainerName != "" {
		inner := fmt.Sprintf(
			`f="$(mktemp /tmp/.sp_mg_XXXXXX)"; trap 'rm -f "$f"' EXIT; chmod 600 "$f"; cat > "$f"; mongodump --config="$f" --archive --gzip%s`,
			dbFlag,
		)
		remoteCmd = fmt.Sprintf(`docker exec -i %s sh -c %s`, sshpool.ShellQuote(meta.ContainerName), sshpool.ShellQuote(inner))
	} else {
		remoteCmd = fmt.Sprintf(
			`f="$(mktemp /tmp/.sp_mg_XXXXXX)"; trap 'rm -f "$f"' EXIT; chmod 600 "$f"; cat > "$f"; mongodump --config="$f" --archive --gzip%s`,
			dbFlag,
		)
	}

	pcmd, err := m.pool.StartPipeCommand(ctx, meta.HostID, remoteCmd)
	if err != nil {
		return 0, err
	}
	defer pcmd.Close()

	go func() {
		_, _ = io.WriteString(pcmd.Stdin, fmt.Sprintf("uri: %q\n", uri))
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
		return 0, apperr.New("dbclient.backup_failed", "{tool} backup failed: {output}", "tool", "mongodump", "output", errMsg)
	}
	if err := os.Rename(tmpPath, localPath); err != nil {
		return written, err
	}
	if onProgress != nil {
		onProgress(BackupProgress{TaskID: taskID, ConnID: connID, Database: dbName, Bytes: written, Done: true, LocalPath: localPath})
	}
	return written, nil
}

func toInt64(v any) int64 {
	switch x := v.(type) {
	case int:
		return int64(x)
	case int32:
		return int64(x)
	case int64:
		return x
	case float64:
		return int64(x)
	default:
		return 0
	}
}
