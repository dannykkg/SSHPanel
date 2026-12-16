package services

import (
	"strings"
	"testing"
)

func TestExtractGiteaExecAndINIRoundtrip(t *testing.T) {
	execLine := `{ path=/usr/local/bin/gitea ; argv[]=/usr/local/bin/gitea web --config /etc/gitea/app.ini ; ignore_errors=no }`
	if got := extractBinaryFromExec(execLine); got != "/usr/local/bin/gitea" {
		t.Fatalf("binary mismatch: %q", got)
	}
	if got := extractConfigPathFromExec(execLine); got != "/etc/gitea/app.ini" {
		t.Fatalf("config path mismatch: %q", got)
	}

	iniSrc := `APP_NAME = Gitea: Git with a cup of tea
RUN_USER = git

[server]
DOMAIN = git.example.com
HTTP_PORT = 3000

[database]
DB_TYPE = sqlite3
`
	blocks := ParseINISections(iniSrc)
	if len(blocks) != 3 {
		t.Fatalf("expected 3 INI blocks (global + server + database), got %d: %+v", len(blocks), blocks)
	}
	compiled := CompileINISections(blocks)
	if !strings.Contains(compiled, "APP_NAME = Gitea") || !strings.Contains(compiled, "[server]\nDOMAIN = git.example.com") {
		t.Fatalf("compiled INI mismatch:\n%s", compiled)
	}
}
