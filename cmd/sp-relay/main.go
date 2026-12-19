package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"sshpanel/internal/relay/proto"
	"sshpanel/internal/relay/server"
)

type NamespaceConfig struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	MasterToken string `json:"masterToken"`
	MaxNodes    int    `json:"maxNodes,omitempty"`
	MaxStreams  int    `json:"maxStreams,omitempty"`
}

type FileConfig struct {
	ListenAddr  string            `json:"listenAddr"`
	DataDir     string            `json:"dataDir"`
	DownloadDir string            `json:"downloadDir,omitempty"`
	NoTLS       bool              `json:"noTls,omitempty"`
	TLSCert     string            `json:"tlsCert,omitempty"`
	TLSKey      string            `json:"tlsKey,omitempty"`
	ExtraHosts  []string          `json:"extraHosts,omitempty"`
	MasterToken string            `json:"masterToken,omitempty"`
	Namespaces  []NamespaceConfig `json:"namespaces,omitempty"`
}

func main() {
	var (
		configPath  = flag.String("config", "", "JSON 配置文件路径")
		listenAddr  = flag.String("listen", "", "监听地址（默认 :7443）")
		dataDir     = flag.String("data-dir", "", "数据目录（默认 /var/lib/sp-relay 或 ./sp-relay-data）")
		downloadDir = flag.String("download-dir", "", "托管 sp-node 安装包的目录")
		masterToken = flag.String("master-token", "", "默认空间的 Master Token（不填则自动生成）")
		extraHosts  = flag.String("hosts", "", "逗号分隔的公网 IP 或域名（写入自签证书 SAN）")
		noTLS       = flag.Bool("no-tls", false, "禁用 TLS（仅当位于 Nginx/Caddy TLS 反代后面时使用）")
		showVersion = flag.Bool("version", false, "打印版本号")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println(proto.Version)
		return
	}

	var fcfg FileConfig
	if *configPath != "" {
		raw, err := os.ReadFile(*configPath)
		if err != nil {
			log.Fatalf("读取配置文件失败: %v", err)
		}
		if err := json.Unmarshal(raw, &fcfg); err != nil {
			log.Fatalf("解析配置文件失败: %v", err)
		}
	}

	if *listenAddr != "" {
		fcfg.ListenAddr = *listenAddr
	}
	if fcfg.ListenAddr == "" {
		fcfg.ListenAddr = fmt.Sprintf(":%d", proto.DefaultRelayPort)
	}
	if *dataDir != "" {
		fcfg.DataDir = *dataDir
	}
	if fcfg.DataDir == "" {
		fcfg.DataDir = "./sp-relay-data"
	}
	if *downloadDir != "" {
		fcfg.DownloadDir = *downloadDir
	}
	if fcfg.DownloadDir == "" {
		fcfg.DownloadDir = filepath.Join(fcfg.DataDir, "downloads")
	}
	if *noTLS {
		fcfg.NoTLS = true
	}
	if *masterToken != "" {
		fcfg.MasterToken = *masterToken
	}
	if *extraHosts != "" {
		for _, h := range strings.Split(*extraHosts, ",") {
			if t := strings.TrimSpace(h); t != "" {
				fcfg.ExtraHosts = append(fcfg.ExtraHosts, t)
			}
		}
	}

	if err := os.MkdirAll(fcfg.DataDir, 0o700); err != nil {
		log.Fatalf("创建数据目录失败: %v", err)
	}
	_ = os.MkdirAll(fcfg.DownloadDir, 0o755)

	st, err := server.NewStateStore(filepath.Join(fcfg.DataDir, "state.json"))
	if err != nil {
		log.Fatalf("初始化状态存储失败: %v", err)
	}

	if len(fcfg.Namespaces) == 0 {
		tok := fcfg.MasterToken
		if tok == "" {
			tok = os.Getenv("SP_RELAY_MASTER_TOKEN")
		}
		if tok == "" {
			tok = proto.RandomToken("spm_", 24)
			log.Printf("未指定 Master Token，已自动生成默认空间凭证: %s", tok)
		}
		if err := st.EnsureNamespace(proto.DefaultNamespace, "Default", tok, 0, 0); err != nil {
			log.Fatalf("初始化默认空间失败: %v", err)
		}
	} else {
		for _, ns := range fcfg.Namespaces {
			if err := st.EnsureNamespace(ns.ID, ns.Name, ns.MasterToken, ns.MaxNodes, ns.MaxStreams); err != nil {
				log.Fatalf("初始化空间 %q 失败: %v", ns.ID, err)
			}
		}
	}

	var tlsCfg *tls.Config
	var certFP string
	if !fcfg.NoTLS {
		certPath := fcfg.TLSCert
		keyPath := fcfg.TLSKey
		if certPath == "" {
			certPath = filepath.Join(fcfg.DataDir, "tls.crt")
		}
		if keyPath == "" {
			keyPath = filepath.Join(fcfg.DataDir, "tls.key")
		}
		cert, fp, err := server.LoadOrGenerateSelfSignedCert(certPath, keyPath, fcfg.ExtraHosts)
		if err != nil {
			log.Fatalf("加载/生成 TLS 证书失败: %v", err)
		}
		certFP = fp
		_ = os.WriteFile(filepath.Join(fcfg.DataDir, "fingerprint.txt"), []byte(certFP+"\n"), 0o644)
		tlsCfg = &tls.Config{
			MinVersion:   tls.VersionTLS12,
			Certificates: []tls.Certificate{cert},
		}
	}

	relaySrv := server.NewRelayServer(server.Config{
		ListenAddr:      fcfg.ListenAddr,
		StatePath:       filepath.Join(fcfg.DataDir, "state.json"),
		DownloadDir:     fcfg.DownloadDir,
		CertFingerprint: certFP,
	}, st)

	httpSrv := &http.Server{
		Addr:              fcfg.ListenAddr,
		Handler:           relaySrv.Handler(),
		TLSConfig:         tlsCfg,
		ReadHeaderTimeout: 15 * time.Second,
	}

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("收到退出信号，正在优雅关闭 sp-relay ...")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
	}()

	if fcfg.NoTLS {
		log.Printf("sp-relay v%s 启动（HTTP/WS 模式，建议置于反代 TLS 后）监听 %s", proto.Version, fcfg.ListenAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("服务启动失败: %v", err)
		}
	} else {
		log.Printf("sp-relay v%s 启动（HTTPS/WSS 模式）监听 %s", proto.Version, fcfg.ListenAddr)
		log.Printf("TLS Cert Fingerprint: %s", certFP)
		if err := httpSrv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
			log.Fatalf("TLS 服务启动失败: %v", err)
		}
	}
}
