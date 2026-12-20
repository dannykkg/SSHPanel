package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"sshpanel/internal/relay/proto"
	"sshpanel/internal/relay/server"
	"sshpanel/internal/relay/wsconn"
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

func defaultRelayConfigPath() string {
	if _, err := os.Stat("/etc/sp-relay/config.json"); err == nil {
		return "/etc/sp-relay/config.json"
	}
	return ""
}

func main() {
	if len(os.Args) >= 2 {
		switch os.Args[1] {
		case "invite":
			runInvite(os.Args[2:])
			return
		case "info":
			runInfo(os.Args[2:])
			return
		case "version":
			fmt.Println(proto.Version)
			return
		case "help":
			printUsage()
			return
		}
	}
	runServe(os.Args[1:])
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `sp-relay v%s — SSHPanel Relay 中转服务端

用法:
  sp-relay [--config /etc/sp-relay/config.json] [flags]   启动 Relay 服务
  sp-relay invite [--config <路径>] [--name <设备名>] [--ttl 30] [--uses 1] [--host <公网IP/域名>]
                                                          生成被控机配对串 (spr1...) 与 sp-node 一键安装命令
  sp-relay info   [--config <路径>] [--host <公网IP/域名>]
                                                          查看主控连接信息与一键导入串 (spm1...)
  sp-relay version                                        打印版本号
`, proto.Version)
}

func loadFileConfig(path string) (FileConfig, error) {
	var fcfg FileConfig
	if path == "" {
		return fcfg, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return fcfg, err
	}
	if err := json.Unmarshal(raw, &fcfg); err != nil {
		return fcfg, err
	}
	return fcfg, nil
}

func resolveLocalAndPublicEndpoints(fcfg FileConfig, hostOverride string) (localHTTP, publicWS, publicHTTP string) {
	listen := fcfg.ListenAddr
	if listen == "" {
		listen = fmt.Sprintf(":%d", proto.DefaultRelayPort)
	}
	_, port, err := net.SplitHostPort(listen)
	if err != nil || port == "" {
		port = fmt.Sprintf("%d", proto.DefaultRelayPort)
	}
	pubHost := strings.TrimSpace(hostOverride)
	if pubHost == "" && len(fcfg.ExtraHosts) > 0 {
		pubHost = strings.TrimSpace(fcfg.ExtraHosts[0])
	}
	if pubHost == "" {
		pubHost = "<你的服务器公网IP>"
	}
	httpScheme := "https"
	wsScheme := "wss"
	if fcfg.NoTLS {
		httpScheme = "http"
		wsScheme = "ws"
	}
	localHTTP = fmt.Sprintf("%s://127.0.0.1:%s", httpScheme, port)
	if strings.Contains(pubHost, ":") && !strings.HasPrefix(pubHost, "[") {
		pubHost = "[" + pubHost + "]"
	}
	publicWS = fmt.Sprintf("%s://%s:%s", wsScheme, pubHost, port)
	publicHTTP = fmt.Sprintf("%s://%s:%s", httpScheme, pubHost, port)
	return localHTTP, publicWS, publicHTTP
}

func resolveDefaultDataDir(cfgPath string) string {
	if cfgPath == "/etc/sp-relay/config.json" || os.Geteuid() == 0 {
		if _, err := os.Stat("/var/lib/sp-relay"); err == nil || cfgPath == "/etc/sp-relay/config.json" {
			return "/var/lib/sp-relay"
		}
	}
	return "./sp-relay-data"
}

func readFingerprint(fcfg FileConfig, cfgPath string) string {
	if fcfg.NoTLS {
		return ""
	}
	candidates := []string{}
	if fcfg.DataDir != "" {
		candidates = append(candidates, fcfg.DataDir)
	}
	candidates = append(candidates, resolveDefaultDataDir(cfgPath), "./sp-relay-data", "/var/lib/sp-relay")
	for _, dir := range candidates {
		if raw, err := os.ReadFile(filepath.Join(dir, "fingerprint.txt")); err == nil {
			if fp := strings.TrimSpace(string(raw)); fp != "" {
				return fp
			}
		}
	}
	return ""
}

func buildInstallNodeCommand(publicHTTP, bundle, label, pinnedPubKey string) string {
	var cmd string
	if strings.HasPrefix(publicHTTP, "https://") && pinnedPubKey != "" {
		cmd = fmt.Sprintf("curl -fsSLk --pinnedpubkey %q %s/install-node.sh | sh -s -- --join %q --pinned-pubkey %q", pinnedPubKey, publicHTTP, bundle, pinnedPubKey)
	} else {
		cmd = fmt.Sprintf("curl -fsSL %s/install-node.sh | sh -s -- --join %q", publicHTTP, bundle)
	}
	if strings.TrimSpace(label) != "" {
		cmd += fmt.Sprintf(" --name %q", strings.TrimSpace(label))
	}
	return cmd
}

func primaryMasterToken(fcfg FileConfig) string {
	if fcfg.MasterToken != "" {
		return fcfg.MasterToken
	}
	if len(fcfg.Namespaces) > 0 {
		return fcfg.Namespaces[0].MasterToken
	}
	return os.Getenv("SP_RELAY_MASTER_TOKEN")
}

func runInfo(args []string) {
	fs := flag.NewFlagSet("info", flag.ExitOnError)
	cfgPath := fs.String("config", defaultRelayConfigPath(), "sp-relay 配置文件路径")
	hostOverride := fs.String("host", "", "覆盖公网 IP 或域名")
	_ = fs.Parse(args)

	if *cfgPath == "" {
		log.Fatal("未找到配置文件，请通过 --config 指定（例如 /etc/sp-relay/config.json）")
	}
	fcfg, err := loadFileConfig(*cfgPath)
	if err != nil {
		log.Fatalf("读取配置失败: %v", err)
	}
	tok := primaryMasterToken(fcfg)
	if tok == "" {
		log.Fatal("配置文件中未找到 masterToken")
	}
	_, publicWS, _ := resolveLocalAndPublicEndpoints(fcfg, *hostOverride)
	fp := readFingerprint(fcfg, *cfgPath)
	bundle, err := proto.EncodeMasterBundle(proto.MasterBundle{
		Name:            "自建 Relay",
		Endpoint:        publicWS,
		CertFingerprint: fp,
		MasterToken:     tok,
		Kind:            "self_hosted",
	})
	if err != nil {
		log.Fatalf("生成主控连接串失败: %v", err)
	}

	fmt.Println("=== SSHPanel Relay 主控连接信息 ===")
	fmt.Printf("Endpoint    : %s\n", publicWS)
	if fp != "" {
		fmt.Printf("Fingerprint : %s\n", fp)
	}
	fmt.Printf("MasterToken : %s\n", tok)
	fmt.Println("")
	fmt.Println("主控机一键导入串（粘贴到 SSHPanel Desktop -> 中转网络 -> 连接已有 Relay）：")
	fmt.Println(bundle)
}

func runInvite(args []string) {
	fs := flag.NewFlagSet("invite", flag.ExitOnError)
	cfgPath := fs.String("config", defaultRelayConfigPath(), "sp-relay 配置文件路径")
	hostOverride := fs.String("host", "", "覆盖公网 IP 或域名")
	label := fs.String("name", "", "被控设备备注名（可选）")
	ttlMin := fs.Int("ttl", 30, "配对码有效期（分钟）")
	maxUses := fs.Int("uses", 1, "配对码可用次数")
	_ = fs.Parse(args)

	if *cfgPath == "" {
		log.Fatal("未找到配置文件，请通过 --config 指定（例如 /etc/sp-relay/config.json）")
	}
	fcfg, err := loadFileConfig(*cfgPath)
	if err != nil {
		log.Fatalf("读取配置失败: %v", err)
	}
	tok := primaryMasterToken(fcfg)
	if tok == "" {
		log.Fatal("配置文件中未找到 masterToken")
	}
	localHTTP, publicWS, publicHTTP := resolveLocalAndPublicEndpoints(fcfg, *hostOverride)
	fp := readFingerprint(fcfg, *cfgPath)

	httpClient, err := wsconn.NewHTTPClient(wsconn.DialConfig{
		Endpoint:        localHTTP,
		CertFingerprint: fp,
	})
	if err != nil {
		log.Fatalf("初始化请求客户端失败: %v", err)
	}

	payload, _ := json.Marshal(proto.CreateJoinTokenRequest{
		Label:      strings.TrimSpace(*label),
		TTLMinutes: *ttlMin,
		MaxUses:    *maxUses,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, localHTTP+"/api/v1/join-tokens", bytes.NewReader(payload))
	if err != nil {
		log.Fatalf("构造请求失败: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		log.Fatalf("连接本机正在运行的 sp-relay 失败（请确认服务已启动）: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		log.Fatalf("生成配对码失败（HTTP %d）: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var res proto.CreateJoinTokenResponse
	if err := json.Unmarshal(body, &res); err != nil {
		log.Fatalf("解析响应失败: %v", err)
	}
	if fp == "" {
		fp = res.CertFingerprint
	}
	pubKeyPin := res.CertPubKeyPin
	if pubKeyPin == "" && fp != "" && resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		pubKeyPin = wsconn.CertPubKeyPinFromCert(resp.TLS.PeerCertificates[0])
	}
	bundle, err := proto.EncodeJoinBundle(proto.JoinBundle{
		Endpoint:        publicWS,
		CertFingerprint: fp,
		JoinToken:       res.JoinToken,
		Namespace:       res.NamespaceID,
	})
	if err != nil {
		log.Fatalf("编码配对串失败: %v", err)
	}

	installCmd := buildInstallNodeCommand(publicHTTP, bundle, *label, pubKeyPin)
	joinCmd := fmt.Sprintf("sp-node join --bundle %q", bundle)
	if strings.TrimSpace(*label) != "" {
		joinCmd += fmt.Sprintf(" --name %q", strings.TrimSpace(*label))
	}

	fmt.Printf("=== 已生成被控设备配对信息（有效期 %d 分钟，可用 %d 次）===\n\n", *ttlMin, *maxUses)
	fmt.Println("1) SSHPanel Desktop 被控端配对串（粘贴到「中转网络 -> 本机作为被控端」）：")
	fmt.Println(bundle)
	fmt.Println("")
	fmt.Println("2) 无界面 Linux 被控机一行安装命令（自动下载 sp-node 并注册开机自启）：")
	fmt.Println(installCmd)
	fmt.Println("")
	fmt.Println("3) 若被控机已安装 sp-node，直接执行配对：")
	fmt.Println(joinCmd)
}

func runServe(args []string) {
	fs := flag.NewFlagSet("sp-relay", flag.ExitOnError)
	var (
		configPath  = fs.String("config", "", "JSON 配置文件路径")
		listenAddr  = fs.String("listen", "", "监听地址（默认 :7443）")
		dataDir     = fs.String("data-dir", "", "数据目录（默认 /var/lib/sp-relay 或 ./sp-relay-data）")
		downloadDir = fs.String("download-dir", "", "托管 sp-node 安装包的目录")
		masterToken = fs.String("master-token", "", "默认空间的 Master Token（不填则自动生成）")
		extraHosts  = fs.String("hosts", "", "逗号分隔的公网 IP 或域名（写入自签证书 SAN）")
		noTLS       = fs.Bool("no-tls", false, "禁用 TLS（仅当位于 Nginx/Caddy TLS 反代后面时使用）")
		showVersion = fs.Bool("version", false, "打印版本号")
	)
	_ = fs.Parse(args)

	if *showVersion {
		fmt.Println(proto.Version)
		return
	}

	fcfg, err := loadFileConfig(*configPath)
	if err != nil {
		log.Fatalf("读取/解析配置文件失败: %v", err)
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
		fcfg.DataDir = resolveDefaultDataDir(*configPath)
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
	var certPin string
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
		certPin = server.CertPubKeyPinFromTLS(cert)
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
		CertPubKeyPin:   certPin,
		NoTLS:           fcfg.NoTLS,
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
		log.Printf("提示: 运行 \"sp-relay invite\" 生成被控机配对串；运行 \"sp-relay info\" 查看主控连接串")
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("服务启动失败: %v", err)
		}
	} else {
		log.Printf("sp-relay v%s 启动（HTTPS/WSS 模式）监听 %s", proto.Version, fcfg.ListenAddr)
		log.Printf("TLS Cert Fingerprint: %s", certFP)
		log.Printf("提示: 运行 \"sp-relay invite\" 生成被控机配对串；运行 \"sp-relay info\" 查看主控连接串")
		if err := httpSrv.ListenAndServeTLS("", ""); err != nil && err != http.ErrServerClosed {
			log.Fatalf("TLS 服务启动失败: %v", err)
		}
	}
}
