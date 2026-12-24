package services

import (
	"path/filepath"
	"strings"
	"testing"

	"sshpanel/internal/i18n"
	"sshpanel/internal/store"
)

func TestDetectAndPatchJSONPreservesOrderAndIndent(t *testing.T) {
	orig := `{
    "name": "demo-api",
    "port": 8080,
    "debug": false,
    "hosts": [
        "127.0.0.1",
        "localhost"
    ],
    "db": {
        "host": "10.0.0.1",
        "pool": 16
    }
}
`
	doc := DetectAndParseConfig("/opt/app/config.json", orig)
	if !doc.Supported || doc.Format != "json" {
		t.Fatalf("expected supported json, got %+v", doc)
	}
	if len(doc.Nodes) != 5 || doc.Nodes[0].Key != "name" || doc.Nodes[4].Key != "db" {
		t.Fatalf("unexpected top-level key order: %+v", doc.Nodes)
	}

	patched, err := ApplyConfigPatches("/opt/app/config.json", orig, "json", []ConfigPatch{
		{Op: "set", Path: []string{"port"}, ValueType: "number", Value: "9090"},
		{Op: "set", Path: []string{"debug"}, ValueType: "bool", Value: "true"},
		{Op: "set", Path: []string{"db", "host"}, ValueType: "string", Value: "10.0.0.2"},
		{Op: "add", Path: []string{"hosts", "-"}, ValueType: "string", Value: "0.0.0.0"},
	})
	if err != nil {
		t.Fatalf("ApplyConfigPatches json failed: %v", err)
	}
	if !strings.Contains(patched, `    "port": 9090,`) {
		t.Fatalf("expected 4-space indent preserved and port updated:\n%s", patched)
	}
	if !strings.Contains(patched, `    "debug": true,`) || !strings.Contains(patched, `"0.0.0.0"`) {
		t.Fatalf("expected debug=true and added host:\n%s", patched)
	}
	// Verify key order preserved ("name" before "port" before "db")
	iName := strings.Index(patched, `"name"`)
	iPort := strings.Index(patched, `"port"`)
	iDb := strings.Index(patched, `"db"`)
	if !(iName < iPort && iPort < iDb) {
		t.Fatalf("key order was not preserved:\n%s", patched)
	}
}

func TestDetectAndPatchYAMLPreservesComments(t *testing.T) {
	orig := `# 主服务配置
server:
  # 监听端口
  port: 8080 # 默认端口
  tls: false
database:
  dsn: "postgres://user:pass@localhost/app"
features:
  - alpha
  - beta
`
	doc := DetectAndParseConfig("/etc/app/config.yaml", orig)
	if !doc.Supported || doc.Format != "yaml" {
		t.Fatalf("expected supported yaml, got %+v", doc)
	}
	if len(doc.Nodes) != 3 {
		t.Fatalf("expected 3 top nodes, got %d", len(doc.Nodes))
	}

	patched, err := ApplyConfigPatches("/etc/app/config.yaml", orig, "yaml", []ConfigPatch{
		{Op: "set", Path: []string{"server", "port"}, ValueType: "number", Value: "9443"},
		{Op: "set", Path: []string{"server", "tls"}, ValueType: "bool", Value: "true"},
		{Op: "add", Path: []string{"features", "-"}, ValueType: "string", Value: "gamma"},
	})
	if err != nil {
		t.Fatalf("ApplyConfigPatches yaml failed: %v", err)
	}
	if !strings.Contains(patched, "# 主服务配置") || !strings.Contains(patched, "# 监听端口") || !strings.Contains(patched, "# 默认端口") {
		t.Fatalf("YAML comments were lost:\n%s", patched)
	}
	if !strings.Contains(patched, "port: 9443") || !strings.Contains(patched, "tls: true") || !strings.Contains(patched, "- gamma") {
		t.Fatalf("YAML patches not applied:\n%s", patched)
	}
}

func TestYAMLMultiDocAndAliasFallback(t *testing.T) {
	multi := "a: 1\n---\nb: 2\n"
	doc := DetectAndParseConfig("/etc/k8s.yaml", multi)
	if doc.Supported || doc.FallbackReason == "" {
		t.Fatalf("expected multi-doc YAML to fallback, got %+v", doc)
	}

	aliasYAML := "defaults: &def\n  timeout: 10\nprod:\n  <<: *def\n"
	doc2 := DetectAndParseConfig("/etc/alias.yaml", aliasYAML)
	if doc2.Supported || doc2.FallbackReason == "" {
		t.Fatalf("expected alias YAML to fallback, got %+v", doc2)
	}
}

func TestDetectAndPatchINIPreservesCommentsAndStyle(t *testing.T) {
	orig := `# 全局设置
APP_NAME = Gitea

[server]
# 对外域名
DOMAIN = git.old.com # 域名注释
HTTP_PORT=3000
DISABLE_SSH = false
`
	doc := DetectAndParseConfig("/etc/gitea/app.ini", orig)
	if !doc.Supported || doc.Format != "ini" {
		t.Fatalf("expected supported ini, got %+v", doc)
	}
	patched, err := ApplyConfigPatches("/etc/gitea/app.ini", orig, "ini", []ConfigPatch{
		{Op: "set", Path: []string{"[server]", "DOMAIN"}, ValueType: "string", Value: "git.new.com"},
		{Op: "set", Path: []string{"[server]", "HTTP_PORT"}, ValueType: "number", Value: "3001"},
		{Op: "add", Path: []string{"[server]", "ROOT_URL"}, ValueType: "string", Value: "https://git.new.com/"},
	})
	if err != nil {
		t.Fatalf("ApplyConfigPatches ini failed: %v", err)
	}
	if !strings.Contains(patched, "# 全局设置") || !strings.Contains(patched, "# 对外域名") || !strings.Contains(patched, "# 域名注释") {
		t.Fatalf("INI comments were lost:\n%s", patched)
	}
	if !strings.Contains(patched, "DOMAIN = git.new.com # 域名注释") || !strings.Contains(patched, "HTTP_PORT=3001") {
		t.Fatalf("INI formatting style not preserved:\n%s", patched)
	}
	if !strings.Contains(patched, "ROOT_URL = https://git.new.com/") {
		t.Fatalf("INI added key missing:\n%s", patched)
	}
}

func TestDetectAndPatchEnvPreservesExportAndQuotes(t *testing.T) {
	orig := `# App env
export PORT=3000
APP_TITLE="Hello World" # 标题
SECRET_KEY=old_secret
`
	doc := DetectAndParseConfig("/opt/app/.env.production", orig)
	if !doc.Supported || doc.Format != "env" {
		t.Fatalf("expected supported env, got %+v", doc)
	}
	patched, err := ApplyConfigPatches("/opt/app/.env.production", orig, "env", []ConfigPatch{
		{Op: "set", Path: []string{"PORT"}, ValueType: "number", Value: "4000"},
		{Op: "set", Path: []string{"APP_TITLE"}, ValueType: "string", Value: "New Title"},
		{Op: "delete", Path: []string{"SECRET_KEY"}},
		{Op: "add", Path: []string{"LOG_LEVEL"}, ValueType: "string", Value: "info"},
	})
	if err != nil {
		t.Fatalf("ApplyConfigPatches env failed: %v", err)
	}
	if !strings.Contains(patched, "export PORT=4000") || !strings.Contains(patched, `APP_TITLE="New Title" # 标题`) {
		t.Fatalf("ENV export/quotes/comments not preserved:\n%s", patched)
	}
	if strings.Contains(patched, "SECRET_KEY") || !strings.Contains(patched, "LOG_LEVEL=info") {
		t.Fatalf("ENV delete/add failed:\n%s", patched)
	}
}

func TestBuildAtomicWriteCommandAndReloadCapability(t *testing.T) {
	cmd := BuildAtomicWriteCommand("/opt/my app/config.yaml", "/tmp/.sshpanel_cfg_abc.bak", "1234abcd")
	if !strings.Contains(cmd, "'/opt/my app/config.yaml'") || !strings.Contains(cmd, "cp -p") || !strings.Contains(cmd, "mv -f") {
		t.Fatalf("unexpected atomic write command:\n%s", cmd)
	}

	tmpDir := t.TempDir()
	st, err := store.NewStore(filepath.Join(tmpDir, "data"))
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	// Custom item WITHOUT restart command
	noRestart, err := st.SaveWorkbenchItem(store.WorkbenchItem{
		Title:      "worker-no-restart",
		HostID:     "h1",
		Kind:       "custom",
		Target:     "worker",
		Workdir:    "/opt/worker",
		ConfigPath: "/opt/worker/config.yaml",
		CustomCmds: &store.CustomCmds{StartCmd: "./run.sh"},
	})
	if err != nil {
		t.Fatalf("SaveWorkbenchItem failed: %v", err)
	}
	cap1, _ := ResolveReloadCapability(st, "h1", "/opt/worker/config.yaml", noRestart.ID)
	if cap1.Supported || cap1.Warning != i18n.T("services.config.warn_no_restart_cmd") {
		t.Fatalf("expected unsupported reload with warning, got %+v", cap1)
	}

	// Custom item WITH restart command
	withRestart, _ := st.SaveWorkbenchItem(store.WorkbenchItem{
		Title:      "api",
		HostID:     "h1",
		Kind:       "custom",
		Target:     "api",
		Workdir:    "/opt/api",
		ConfigPath: "/opt/api/config.json",
		CustomCmds: &store.CustomCmds{RestartCmd: "./ctl.sh restart"},
	})
	cap2, _ := ResolveReloadCapability(st, "h1", "/opt/api/config.json", "")
	if !cap2.Supported || cap2.ServiceID != withRestart.ID || cap2.RestartCmd != "./ctl.sh restart" {
		t.Fatalf("expected path-matched reload capability, got %+v", cap2)
	}
}

func TestConfigDocJSONNumberValidationEnvEscapesAndDuplicateINI(t *testing.T) {
	// 1. JSON number validation rejects malformed/Go-only number literals
	origJSON := "{\n  \"port\": 8080\n}\n"
	for _, badNum := range []string{"01", "NaN", "Inf", "1_000", "0x10", ".5"} {
		if _, err := ApplyConfigPatches("/app/cfg.json", origJSON, "json", []ConfigPatch{
			{Op: "set", Path: []string{"port"}, ValueType: "number", Value: badNum},
		}); err == nil {
			t.Errorf("expected invalid JSON number %q to be rejected", badNum)
		}
	}

	// 2. .env double-quoted escapes unescape on parse and don't double-escape on save
	origEnv := "MSG=\"hello \\\"world\\\"\"\n"
	envDoc := DetectAndParseConfig("/app/.env", origEnv)
	if len(envDoc.Nodes) != 1 || envDoc.Nodes[0].Value != `hello "world"` {
		t.Fatalf("expected unescaped env value, got %+v", envDoc.Nodes)
	}
	patchedEnv, err := ApplyConfigPatches("/app/.env", origEnv, "env", []ConfigPatch{
		{Op: "set", Path: []string{"MSG"}, ValueType: "string", Value: envDoc.Nodes[0].Value},
	})
	if err != nil {
		t.Fatalf("env roundtrip err: %v", err)
	}
	if strings.TrimSpace(patchedEnv) != `MSG="hello \"world\""` {
		t.Fatalf("env roundtrip double-escaped: %q", patchedEnv)
	}

	// 3. Duplicate INI keys have distinct paths and edit independently
	origINI := "[repo]\nALLOW = a\nALLOW = b\n"
	iniDoc := DetectAndParseConfig("/app/test.ini", origINI)
	if len(iniDoc.Nodes) != 1 || len(iniDoc.Nodes[0].Children) != 2 {
		t.Fatalf("unexpected ini doc: %+v", iniDoc)
	}
	p0 := iniDoc.Nodes[0].Children[0].Path
	p1 := iniDoc.Nodes[0].Children[1].Path
	if strings.Join(p0, "/") == strings.Join(p1, "/") {
		t.Fatalf("expected distinct paths for duplicate INI keys, got %v and %v", p0, p1)
	}
	patchedINI, err := ApplyConfigPatches("/app/test.ini", origINI, "ini", []ConfigPatch{
		{Op: "set", Path: p1, ValueType: "string", Value: "c"},
	})
	if err != nil {
		t.Fatalf("patch duplicate INI err: %v", err)
	}
	if !strings.Contains(patchedINI, "ALLOW = a\nALLOW = c\n") {
		t.Fatalf("expected only second duplicate INI key updated:\n%s", patchedINI)
	}
}

func TestINIGlobalSectionLabelAcrossLanguages(t *testing.T) {
	orig := "APP_NAME = Gitea\n\n[server]\nDOMAIN = a.com\n"
	defer i18n.SetLang(i18n.Lang())
	i18n.SetLang(i18n.ZH)
	doc := DetectAndParseConfig("/etc/gitea/app.ini", orig)
	if !doc.Supported || len(doc.Nodes) != 2 || doc.Nodes[0].Key != i18n.TL(i18n.ZH, iniGlobalSectionKey) {
		t.Fatalf("unexpected INI nodes: %+v", doc.Nodes)
	}
	globalPath := doc.Nodes[0].Children[0].Path
	// The UI language changes before the patch is sent back.
	i18n.SetLang(i18n.EN)
	patched, err := ApplyConfigPatches("/etc/gitea/app.ini", orig, "ini", []ConfigPatch{
		{Op: "set", Path: globalPath, ValueType: "string", Value: "Forge"},
		{Op: "add", Path: []string{i18n.T(iniGlobalSectionKey), "RUN_USER"}, ValueType: "string", Value: "git"},
	})
	if err != nil {
		t.Fatalf("ApplyConfigPatches failed: %v", err)
	}
	if !strings.HasPrefix(patched, "APP_NAME = Forge\nRUN_USER = git\n") || !strings.Contains(patched, "[server]\nDOMAIN = a.com") {
		t.Fatalf("global section patch mismatch:\n%s", patched)
	}

	blocks := ParseINISections(orig)
	i18n.SetLang(i18n.ZH)
	if got := CompileINISections(blocks); strings.Contains(got, "(global)") || strings.Contains(got, "[全局配置]") {
		t.Fatalf("global section header leaked into compiled unit:\n%s", got)
	}
}
