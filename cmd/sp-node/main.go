package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sshpanel/internal/relay/node"
	"sshpanel/internal/relay/proto"
)

func defaultConfigPath() string {
	return node.DefaultSharedConfigPath()
}

func usage() {
	fmt.Fprintf(os.Stderr, `sp-node v%s — SSHPanel 无界面被控端守护进程（与 SSHPanel Desktop 共享本机节点配置）

用法:
  sp-node join   --bundle <配对串> [--name <节点名>] [--ssh-port 22] [--run] [--config <路径>]
  sp-node run    [--config <路径>]
  sp-node status [--config <路径>]
  sp-node version
`, proto.Version)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "version", "-v", "--version":
		fmt.Println(proto.Version)
	case "join":
		runJoin(os.Args[2:])
	case "run":
		runAgent(os.Args[2:])
	case "status":
		runStatus(os.Args[2:])
	default:
		usage()
		os.Exit(1)
	}
}

func runJoin(args []string) {
	fs := flag.NewFlagSet("join", flag.ExitOnError)
	bundle := fs.String("bundle", "", "主控端生成的配对串 (spr1....)")
	name := fs.String("name", "", "设备显示名称（默认使用本机主机名）")
	sshPort := fs.Int("ssh-port", proto.DefaultSSHPort, "本机 SSH 服务端口（默认 22）")
	cfgPath := fs.String("config", defaultConfigPath(), "配置文件保存路径（默认与 SSHPanel Desktop 共用）")
	runNow := fs.Bool("run", false, "注册完成后立即在前台启动常驻连接")
	_ = fs.Parse(args)

	if *bundle == "" {
		log.Fatal("缺少 --bundle 参数")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	cfg, err := node.RegisterWithBundle(ctx, *bundle, *name, "cli", *sshPort, false, nil)
	if err != nil {
		log.Fatalf("节点注册失败: %v", err)
	}
	if err := node.SaveConfig(*cfgPath, cfg); err != nil {
		log.Fatalf("保存节点配置失败: %v", err)
	}

	fmt.Printf("节点注册成功！\n")
	fmt.Printf("  NodeID   : %s\n", cfg.NodeID)
	fmt.Printf("  名称     : %s\n", cfg.NodeName)
	fmt.Printf("  Relay    : %s\n", cfg.RelayEndpoint)
	fmt.Printf("  配置路径 : %s\n", *cfgPath)
	fmt.Printf("  本机 SSH : 127.0.0.1:%d (%s)\n", cfg.LocalSSHPort, sshReadyText(node.ProbeLocalSSH(cfg.LocalSSHPort)))

	if *runNow {
		fmt.Println("正在启动常驻连接...")
		startAgentLoop(*cfgPath)
		return
	}
	fmt.Println("")
	fmt.Println("下一步：请执行 `sp-node run` 启动常驻连接，或直接打开 SSHPanel Desktop（已自动共享此配置）。")
}

func runAgent(args []string) {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	cfgPath := fs.String("config", defaultConfigPath(), "配置文件路径")
	_ = fs.Parse(args)
	startAgentLoop(*cfgPath)
}

func startAgentLoop(cfgPath string) {
	cfg, err := node.LoadConfig(cfgPath, "cli")
	if err != nil {
		log.Fatalf("加载配置文件失败: %v", err)
	}
	if cfg.RelayEndpoint == "" || cfg.NodeToken == "" {
		log.Fatalf("尚未完成配对注册（%s），请先执行 sp-node join --bundle <配对串>", cfgPath)
	}
	cfg.Mode = "cli"

	lockPath := node.LockPathForConfig(cfgPath)
	ag := node.NewAgentWithLock(nil, lockPath)
	ag.SetOnStatusChange(func(st node.AgentStatus) {
		if st.LastError != "" {
			log.Printf("[sp-node] state=%s sshReady=%v err=%s", st.State, st.LocalSSHReady, st.LastError)
		} else {
			log.Printf("[sp-node] state=%s nodeId=%s sshReady=%v relay=%s", st.State, st.NodeID, st.LocalSSHReady, st.RelayEndpoint)
		}
	})

	if err := ag.Start(cfg); err != nil {
		if errors.Is(err, node.ErrAlreadyRunning) {
			st := ag.Status()
			owner := st.ExternalOwner
			if owner == "desktop" {
				owner = "SSHPanel Desktop"
			} else if owner == "" {
				owner = "另一个 sp-node 进程"
			}
			log.Fatalf("检测到本机已有被控端在运行（%s, PID=%d），已自动退出以防同一 NodeID 冲突互踢。", owner, st.ExternalPID)
		}
		log.Fatalf("启动 sp-node 失败: %v", err)
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	log.Println("[sp-node] 收到退出信号，正在停止...")
	ag.Stop()
}

func runStatus(args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	cfgPath := fs.String("config", defaultConfigPath(), "配置文件路径")
	_ = fs.Parse(args)

	cfg, err := node.LoadConfig(*cfgPath, "cli")
	if err != nil {
		log.Fatalf("读取配置失败: %v", err)
	}
	if cfg.NodeID == "" {
		fmt.Printf("未配置节点（配置文件: %s）\n", *cfgPath)
		return
	}
	held, holder := node.ProbeInstanceLock(node.LockPathForConfig(*cfgPath))
	runState := "未运行"
	if held {
		runState = fmt.Sprintf("运行中 (%s, PID=%d)", holder.Owner, holder.PID)
	}
	fmt.Printf("NodeID   : %s\n", cfg.NodeID)
	fmt.Printf("名称     : %s\n", cfg.NodeName)
	fmt.Printf("Relay    : %s\n", cfg.RelayEndpoint)
	fmt.Printf("配置路径 : %s\n", *cfgPath)
	fmt.Printf("运行状态 : %s\n", runState)
	fmt.Printf("本机 SSH : 127.0.0.1:%d (%s)\n", cfg.LocalSSHPort, sshReadyText(node.ProbeLocalSSH(cfg.LocalSSHPort)))
}

func sshReadyText(ready bool) string {
	if ready {
		return "已就绪"
	}
	return "未检测到监听"
}
