package dbclient

import (
	"context"
	"crypto/tls"
	"database/sql"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	mysqldrv "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"sshpanel/internal/apperr"
	"sshpanel/internal/i18n"
	"sshpanel/internal/sshpool"
	"sshpanel/internal/store"
	"sshpanel/internal/vault"
)

type cachedMySQL struct {
	hostID   string
	db       *sql.DB
	lastUsed time.Time
}

type cachedPG struct {
	hostID   string
	dbName   string
	db       *sql.DB
	lastUsed time.Time
}

type cachedRedis struct {
	hostID   string
	dbIndex  int
	client   *redis.Client
	lastUsed time.Time
}

type cachedMongo struct {
	hostID   string
	client   *mongo.Client
	lastUsed time.Time
}

const (
	defaultDBIdleTTL      = 45 * time.Minute
	dbIdleSweepInterval   = 1 * time.Minute
	dbPoolConnMaxIdleTime = 10 * time.Minute
)

type Manager struct {
	store *store.Store
	vault *vault.Vault
	pool  *sshpool.Pool

	idleTTL  time.Duration
	stopCh   chan struct{}
	stopOnce sync.Once

	mu          sync.Mutex
	mysqlConns  map[string]*cachedMySQL
	pgConns     map[string]*cachedPG // key: connID + ":" + dbName
	redisConns  map[string]*cachedRedis
	mongoConns  map[string]*cachedMongo
	mysqlDialer map[string]bool // registered hostID dialers
}

func NewManager(st *store.Store, v *vault.Vault, p *sshpool.Pool) *Manager {
	m := &Manager{
		store:       st,
		vault:       v,
		pool:        p,
		idleTTL:     defaultDBIdleTTL,
		stopCh:      make(chan struct{}),
		mysqlConns:  make(map[string]*cachedMySQL),
		pgConns:     make(map[string]*cachedPG),
		redisConns:  make(map[string]*cachedRedis),
		mongoConns:  make(map[string]*cachedMongo),
		mysqlDialer: make(map[string]bool),
	}
	p.OnHostClose(func(hostID string) {
		m.CloseHost(hostID)
	})
	v.OnLock(func(_ string) {
		m.CloseAll()
	})
	go m.idleSweepLoop()
	return m
}

func (m *Manager) idleSweepLoop() {
	ticker := time.NewTicker(dbIdleSweepInterval)
	defer ticker.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case now := <-ticker.C:
			m.evictIdle(now)
		}
	}
}

func (m *Manager) evictIdle(now time.Time) {
	if m.idleTTL <= 0 {
		return
	}
	m.mu.Lock()
	var dbs []*sql.DB
	var reds []*redis.Client
	var mgs []*mongo.Client

	for k, c := range m.mysqlConns {
		if now.Sub(c.lastUsed) >= m.idleTTL {
			if c.db != nil {
				dbs = append(dbs, c.db)
			}
			delete(m.mysqlConns, k)
		}
	}
	for k, c := range m.pgConns {
		if now.Sub(c.lastUsed) >= m.idleTTL {
			if c.db != nil {
				dbs = append(dbs, c.db)
			}
			delete(m.pgConns, k)
		}
	}
	for k, c := range m.redisConns {
		if now.Sub(c.lastUsed) >= m.idleTTL {
			if c.client != nil {
				reds = append(reds, c.client)
			}
			delete(m.redisConns, k)
		}
	}
	for k, c := range m.mongoConns {
		if now.Sub(c.lastUsed) >= m.idleTTL {
			if c.client != nil {
				mgs = append(mgs, c.client)
			}
			delete(m.mongoConns, k)
		}
	}
	m.mu.Unlock()

	for _, db := range dbs {
		_ = db.Close()
	}
	for _, r := range reds {
		_ = r.Close()
	}
	for _, mc := range mgs {
		_ = mc.Disconnect(context.Background())
	}
}

// ListActiveConns returns the DB connection IDs currently holding open client sessions for hostID
// (or across all hosts if hostID is empty).
func (m *Manager) ListActiveConns(hostID string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	seen := make(map[string]struct{})
	addIfHost := func(connID, hID string) {
		if hostID == "" || hID == hostID {
			seen[connID] = struct{}{}
		}
	}
	for k, c := range m.mysqlConns {
		addIfHost(k, c.hostID)
	}
	for k, c := range m.pgConns {
		connID := k
		if idx := strings.IndexByte(k, ':'); idx > 0 {
			connID = k[:idx]
		}
		addIfHost(connID, c.hostID)
	}
	for k, c := range m.redisConns {
		connID := k
		if idx := strings.IndexByte(k, ':'); idx > 0 {
			connID = k[:idx]
		}
		addIfHost(connID, c.hostID)
	}
	for k, c := range m.mongoConns {
		addIfHost(k, c.hostID)
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	return out
}

// Shutdown stops the background idle eviction loop and closes all cached DB clients.
func (m *Manager) Shutdown() {
	m.stopOnce.Do(func() {
		close(m.stopCh)
	})
	m.CloseAll()
}

func (m *Manager) ensureMySQLDialer(hostID string) string {
	netName := "sshpanel-" + hostID
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.mysqlDialer[hostID] {
		hid := hostID
		mysqldrv.RegisterDialContext(netName, func(ctx context.Context, addr string) (net.Conn, error) {
			return m.pool.DialRemote(ctx, hid, addr)
		})
		m.mysqlDialer[hostID] = true
	}
	return netName
}

func (m *Manager) getConnAndPassword(connID string) (store.DBConnMeta, string, error) {
	if err := m.vault.RequireUnlocked(); err != nil {
		return store.DBConnMeta{}, "", err
	}
	meta, ok := m.store.GetDBConn(connID)
	if !ok {
		return store.DBConnMeta{}, "", apperr.New("dbclient.conn_not_found", "database connection {id} not found", "id", connID)
	}
	sec, err := m.vault.GetDBSecretCopy(connID)
	if err != nil {
		return store.DBConnMeta{}, "", err
	}
	pwd := string(sec.Password)
	sec.Zero()
	return meta, pwd, nil
}

func (m *Manager) getMySQLDB(ctx context.Context, connID string) (*sql.DB, store.DBConnMeta, error) {
	meta, pwd, err := m.getConnAndPassword(connID)
	if err != nil {
		return nil, store.DBConnMeta{}, err
	}
	if meta.Engine != "mysql" {
		return nil, meta, apperr.New("dbclient.not_mysql", "this connection is not MySQL / MariaDB")
	}

	m.mu.Lock()
	if cached, ok := m.mysqlConns[connID]; ok {
		cached.lastUsed = time.Now()
		db := cached.db
		m.mu.Unlock()
		return db, meta, nil
	}
	m.mu.Unlock()

	db, err := m.openMySQL(ctx, meta, pwd)
	if err != nil {
		return nil, meta, err
	}

	m.mu.Lock()
	if existing, ok := m.mysqlConns[connID]; ok {
		m.mu.Unlock()
		_ = db.Close()
		return existing.db, meta, nil
	}
	m.mysqlConns[connID] = &cachedMySQL{hostID: meta.HostID, db: db, lastUsed: time.Now()}
	m.mu.Unlock()
	return db, meta, nil
}

func (m *Manager) openMySQL(ctx context.Context, meta store.DBConnMeta, pwd string) (*sql.DB, error) {
	netName := m.ensureMySQLDialer(meta.HostID)
	cfg := mysqldrv.NewConfig()
	cfg.User = meta.Username
	cfg.Passwd = pwd
	cfg.Net = netName
	cfg.Addr = net.JoinHostPort(meta.Addr, strconv.Itoa(meta.Port))
	cfg.DBName = meta.DefaultDB
	cfg.Timeout = 10 * time.Second
	cfg.ReadTimeout = 30 * time.Second
	cfg.WriteTimeout = 30 * time.Second
	cfg.AllowNativePasswords = true
	cfg.AllowCleartextPasswords = true
	cfg.MultiStatements = false
	if err := cfg.Apply(mysqldrv.Charset("utf8mb4", "")); err != nil {
		return nil, err
	}
	if meta.TLSMode == "skip-verify" {
		cfg.TLSConfig = "skip-verify"
	} else if meta.TLSMode == "required" {
		cfg.TLSConfig = "true"
	}

	connector, err := mysqldrv.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(5 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, apperr.Wrap(err, "dbclient.mysql_connect_failed", "failed to connect to MySQL")
	}
	return db, nil
}

func (m *Manager) getRedisClient(ctx context.Context, connID string, dbIndex int) (*redis.Client, store.DBConnMeta, error) {
	meta, pwd, err := m.getConnAndPassword(connID)
	if err != nil {
		return nil, store.DBConnMeta{}, err
	}
	if meta.Engine != "redis" {
		return nil, meta, apperr.New("dbclient.not_redis", "this connection is not Redis")
	}
	if dbIndex < 0 {
		if n, err := strconv.Atoi(meta.DefaultDB); err == nil && n >= 0 {
			dbIndex = n
		} else {
			dbIndex = 0
		}
	}

	key := fmt.Sprintf("%s:%d", connID, dbIndex)
	m.mu.Lock()
	if cached, ok := m.redisConns[key]; ok {
		cached.lastUsed = time.Now()
		c := cached.client
		m.mu.Unlock()
		return c, meta, nil
	}
	m.mu.Unlock()

	c, err := m.openRedis(ctx, meta, pwd, dbIndex)
	if err != nil {
		return nil, meta, err
	}

	m.mu.Lock()
	if existing, ok := m.redisConns[key]; ok {
		m.mu.Unlock()
		_ = c.Close()
		return existing.client, meta, nil
	}
	m.redisConns[key] = &cachedRedis{hostID: meta.HostID, dbIndex: dbIndex, client: c, lastUsed: time.Now()}
	m.mu.Unlock()
	return c, meta, nil
}

func (m *Manager) openRedis(ctx context.Context, meta store.DBConnMeta, pwd string, dbIndex int) (*redis.Client, error) {
	hid := meta.HostID
	opts := &redis.Options{
		Addr:     net.JoinHostPort(meta.Addr, strconv.Itoa(meta.Port)),
		Password: pwd,
		DB:       dbIndex,
		Dialer: func(dctx context.Context, network, addr string) (net.Conn, error) {
			return m.pool.DialRemote(dctx, hid, addr)
		},
		DialTimeout:     10 * time.Second,
		ReadTimeout:     15 * time.Second,
		WriteTimeout:    15 * time.Second,
		ConnMaxIdleTime: dbPoolConnMaxIdleTime,
		PoolSize:        4,
	}
	if meta.Username != "" {
		opts.Username = meta.Username
	}
	if meta.TLSMode == "skip-verify" {
		opts.TLSConfig = &tls.Config{InsecureSkipVerify: true}
	} else if meta.TLSMode == "required" {
		opts.TLSConfig = &tls.Config{ServerName: meta.Addr}
	}

	c := redis.NewClient(opts)
	if err := c.Ping(ctx).Err(); err != nil {
		_ = c.Close()
		return nil, apperr.Wrap(err, "dbclient.redis_connect_failed", "failed to connect to Redis")
	}
	return c, nil
}

func (m *Manager) getPGDB(ctx context.Context, connID, dbName string) (*sql.DB, store.DBConnMeta, error) {
	meta, pwd, err := m.getConnAndPassword(connID)
	if err != nil {
		return nil, store.DBConnMeta{}, err
	}
	if meta.Engine != "postgres" {
		return nil, meta, apperr.New("dbclient.not_postgres", "this connection is not PostgreSQL")
	}
	if dbName == "" {
		dbName = meta.DefaultDB
		if dbName == "" {
			dbName = "postgres"
		}
	}

	key := connID + ":" + dbName
	m.mu.Lock()
	if cached, ok := m.pgConns[key]; ok {
		cached.lastUsed = time.Now()
		db := cached.db
		m.mu.Unlock()
		return db, meta, nil
	}
	m.mu.Unlock()

	db, err := m.openPG(ctx, meta, pwd, dbName)
	if err != nil {
		return nil, meta, err
	}

	m.mu.Lock()
	if existing, ok := m.pgConns[key]; ok {
		m.mu.Unlock()
		_ = db.Close()
		return existing.db, meta, nil
	}
	m.pgConns[key] = &cachedPG{hostID: meta.HostID, dbName: dbName, db: db, lastUsed: time.Now()}
	m.mu.Unlock()
	return db, meta, nil
}

func (m *Manager) openPG(ctx context.Context, meta store.DBConnMeta, pwd, dbName string) (*sql.DB, error) {
	if dbName == "" {
		dbName = "postgres"
	}
	cfg, err := pgx.ParseConfig("")
	if err != nil {
		return nil, err
	}
	cfg.Host = meta.Addr
	cfg.Port = uint16(meta.Port)
	cfg.User = meta.Username
	cfg.Password = pwd
	cfg.Database = dbName
	cfg.ConnectTimeout = 10 * time.Second
	if meta.TLSMode == "skip-verify" {
		cfg.TLSConfig = &tls.Config{InsecureSkipVerify: true}
	} else if meta.TLSMode == "required" {
		cfg.TLSConfig = &tls.Config{ServerName: meta.Addr}
	} else {
		cfg.TLSConfig = nil
	}
	hid := meta.HostID
	cfg.DialFunc = func(dctx context.Context, network, addr string) (net.Conn, error) {
		return m.pool.DialRemote(dctx, hid, addr)
	}

	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(5 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, apperr.Wrap(err, "dbclient.postgres_connect_failed", "failed to connect to PostgreSQL")
	}
	return db, nil
}

type mongoSSHDialer struct {
	pool   *sshpool.Pool
	hostID string
}

func (d mongoSSHDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return d.pool.DialRemote(ctx, d.hostID, address)
}

func (m *Manager) getMongoClient(ctx context.Context, connID string) (*mongo.Client, store.DBConnMeta, error) {
	meta, pwd, err := m.getConnAndPassword(connID)
	if err != nil {
		return nil, store.DBConnMeta{}, err
	}
	if meta.Engine != "mongo" {
		return nil, meta, apperr.New("dbclient.not_mongo", "this connection is not MongoDB")
	}

	m.mu.Lock()
	if cached, ok := m.mongoConns[connID]; ok {
		cached.lastUsed = time.Now()
		c := cached.client
		m.mu.Unlock()
		return c, meta, nil
	}
	m.mu.Unlock()

	c, err := m.openMongo(ctx, meta, pwd)
	if err != nil {
		return nil, meta, err
	}

	m.mu.Lock()
	if existing, ok := m.mongoConns[connID]; ok {
		m.mu.Unlock()
		_ = c.Disconnect(context.Background())
		return existing.client, meta, nil
	}
	m.mongoConns[connID] = &cachedMongo{hostID: meta.HostID, client: c, lastUsed: time.Now()}
	m.mu.Unlock()
	return c, meta, nil
}

func (m *Manager) openMongo(ctx context.Context, meta store.DBConnMeta, pwd string) (*mongo.Client, error) {
	addr := net.JoinHostPort(meta.Addr, strconv.Itoa(meta.Port))
	opts := options.Client().
		SetHosts([]string{addr}).
		SetDirect(true).
		SetDialer(mongoSSHDialer{pool: m.pool, hostID: meta.HostID}).
		SetConnectTimeout(10 * time.Second).
		SetServerSelectionTimeout(10 * time.Second).
		SetMaxConnIdleTime(dbPoolConnMaxIdleTime)
	if meta.Username != "" {
		authDB := meta.DefaultDB
		if authDB == "" {
			authDB = "admin"
		}
		opts.SetAuth(options.Credential{
			Username:   meta.Username,
			Password:   pwd,
			AuthSource: authDB,
		})
	}
	if meta.TLSMode == "skip-verify" {
		opts.SetTLSConfig(&tls.Config{InsecureSkipVerify: true})
	} else if meta.TLSMode == "required" {
		opts.SetTLSConfig(&tls.Config{ServerName: meta.Addr})
	}

	c, err := mongo.Connect(opts)
	if err != nil {
		return nil, apperr.Wrap(err, "dbclient.mongo_connect_failed", "failed to connect to MongoDB")
	}
	if err := c.Ping(ctx, nil); err != nil {
		_ = c.Disconnect(context.Background())
		return nil, apperr.Wrap(err, "dbclient.mongo_ping_failed", "MongoDB connectivity check failed")
	}
	return c, nil
}

// TestConn verifies connectivity for either a new or saved DB connection without caching it.
func (m *Manager) TestConn(ctx context.Context, meta store.DBConnMeta, rawPassword string) (string, error) {
	if err := m.vault.RequireUnlocked(); err != nil {
		return "", err
	}
	pwd := rawPassword
	if pwd == "" && meta.ID != "" {
		if sec, err := m.vault.GetDBSecretCopy(meta.ID); err == nil {
			pwd = string(sec.Password)
			sec.Zero()
		}
	}
	if meta.Addr == "" {
		meta.Addr = "127.0.0.1"
	}

	switch meta.Engine {
	case "mysql":
		if meta.Port <= 0 {
			meta.Port = 3306
		}
		db, err := m.openMySQL(ctx, meta, pwd)
		if err != nil {
			return "", err
		}
		defer db.Close()
		var ver string
		_ = db.QueryRowContext(ctx, "SELECT VERSION()").Scan(&ver)
		return "MySQL " + ver, nil
	case "redis":
		if meta.Port <= 0 {
			meta.Port = 6379
		}
		dbIdx, _ := strconv.Atoi(meta.DefaultDB)
		c, err := m.openRedis(ctx, meta, pwd, dbIdx)
		if err != nil {
			return "", err
		}
		defer c.Close()
		info, _ := c.Info(ctx, "server").Result()
		ver := parseRedisInfoField(info, "redis_version")
		return "Redis " + ver, nil
	case "postgres":
		if meta.Port <= 0 {
			meta.Port = 5432
		}
		db, err := m.openPG(ctx, meta, pwd, meta.DefaultDB)
		if err != nil {
			return "", err
		}
		defer db.Close()
		var ver string
		_ = db.QueryRowContext(ctx, "SHOW server_version").Scan(&ver)
		return "PostgreSQL " + ver, nil
	case "mongo":
		if meta.Port <= 0 {
			meta.Port = 27017
		}
		c, err := m.openMongo(ctx, meta, pwd)
		if err != nil {
			return "", err
		}
		defer c.Disconnect(context.Background())
		return i18n.T("dbclient.mongo_conn_ok"), nil
	default:
		return "", apperr.New("dbclient.engine_unsupported", "unsupported database type: {engine}", "engine", meta.Engine)
	}
}

func (m *Manager) CloseConn(connID string) {
	m.mu.Lock()
	var dbs []*sql.DB
	var reds []*redis.Client
	var mgs []*mongo.Client

	if c, ok := m.mysqlConns[connID]; ok {
		dbs = append(dbs, c.db)
		delete(m.mysqlConns, connID)
	}
	prefix := connID + ":"
	for k, c := range m.pgConns {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			dbs = append(dbs, c.db)
			delete(m.pgConns, k)
		}
	}
	for k, c := range m.redisConns {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			reds = append(reds, c.client)
			delete(m.redisConns, k)
		}
	}
	if c, ok := m.mongoConns[connID]; ok {
		mgs = append(mgs, c.client)
		delete(m.mongoConns, connID)
	}
	m.mu.Unlock()

	for _, db := range dbs {
		_ = db.Close()
	}
	for _, r := range reds {
		_ = r.Close()
	}
	for _, mc := range mgs {
		_ = mc.Disconnect(context.Background())
	}
}

func (m *Manager) CloseHost(hostID string) {
	m.mu.Lock()
	var dbs []*sql.DB
	var reds []*redis.Client
	var mgs []*mongo.Client

	for k, c := range m.mysqlConns {
		if c.hostID == hostID {
			dbs = append(dbs, c.db)
			delete(m.mysqlConns, k)
		}
	}
	for k, c := range m.pgConns {
		if c.hostID == hostID {
			dbs = append(dbs, c.db)
			delete(m.pgConns, k)
		}
	}
	for k, c := range m.redisConns {
		if c.hostID == hostID {
			reds = append(reds, c.client)
			delete(m.redisConns, k)
		}
	}
	for k, c := range m.mongoConns {
		if c.hostID == hostID {
			mgs = append(mgs, c.client)
			delete(m.mongoConns, k)
		}
	}
	m.mu.Unlock()

	for _, db := range dbs {
		_ = db.Close()
	}
	for _, r := range reds {
		_ = r.Close()
	}
	for _, mc := range mgs {
		_ = mc.Disconnect(context.Background())
	}
}

func (m *Manager) CloseAll() {
	m.mu.Lock()
	var dbs []*sql.DB
	var reds []*redis.Client
	var mgs []*mongo.Client

	for k, c := range m.mysqlConns {
		dbs = append(dbs, c.db)
		delete(m.mysqlConns, k)
	}
	for k, c := range m.pgConns {
		dbs = append(dbs, c.db)
		delete(m.pgConns, k)
	}
	for k, c := range m.redisConns {
		reds = append(reds, c.client)
		delete(m.redisConns, k)
	}
	for k, c := range m.mongoConns {
		mgs = append(mgs, c.client)
		delete(m.mongoConns, k)
	}
	m.mu.Unlock()

	for _, db := range dbs {
		_ = db.Close()
	}
	for _, r := range reds {
		_ = r.Close()
	}
	for _, mc := range mgs {
		_ = mc.Disconnect(context.Background())
	}
}
