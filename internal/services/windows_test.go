package services

import "testing"

func TestParseWSLDistros(t *testing.T) {
	// Simulate UTF-16LE NUL bytes stripped + default '*' marker
	raw := "  N\x00A\x00M\x00E\x00               STATE           VERSION\r\n" +
		"* U\x00b\x00u\x00n\x00t\x00u\x00-\x002\x004\x00.\x000\x004\x00       Running         2\r\n" +
		"  docker-desktop     Stopped         2\r\n"
	list := parseWSLDistros(raw)
	if len(list) != 2 {
		t.Fatalf("expected 2 distros, got %d: %+v", len(list), list)
	}
	if !list[0].IsDefault || list[0].Name != "Ubuntu-24.04" || list[0].State != "Running" || list[0].Version != "2" {
		t.Fatalf("unexpected distro[0]: %+v", list[0])
	}
	if list[1].IsDefault || list[1].Name != "docker-desktop" || list[1].State != "Stopped" {
		t.Fatalf("unexpected distro[1]: %+v", list[1])
	}
}

func TestParseTmuxSessions(t *testing.T) {
	raw := "train-llm\t2\t0\tSat Dec 19 10:00:00 2026\n" +
		"jupyter\t1\t1\tSat Dec 19 11:30:00 2026\n"
	sess := parseTmuxSessions("Ubuntu-24.04", raw)
	if len(sess) != 2 {
		t.Fatalf("expected 2 tmux sessions, got %d", len(sess))
	}
	if sess[0].Name != "train-llm" || sess[0].Windows != 2 || sess[0].Attached {
		t.Fatalf("unexpected sess[0]: %+v", sess[0])
	}
	if sess[1].Name != "jupyter" || !sess[1].Attached {
		t.Fatalf("unexpected sess[1]: %+v", sess[1])
	}
}

func TestParseWindowsServicesJSON(t *testing.T) {
	raw := `[{"Name":"sshd","DisplayName":"OpenSSH SSH Server","Status":"Running","StartType":"Automatic"},{"Name":"Spooler","DisplayName":"Print Spooler","Status":"Stopped","StartType":"Manual"}]`
	svcs, err := parseWindowsServicesJSON(raw)
	if err != nil {
		t.Fatalf("parseWindowsServicesJSON failed: %v", err)
	}
	if len(svcs) != 2 || svcs[0].Name != "sshd" || svcs[0].Status != "Running" {
		t.Fatalf("unexpected services: %+v", svcs)
	}

	// Single object form from PowerShell ConvertTo-Json
	one, err := parseWindowsServicesJSON(`{"Name":"sshd","DisplayName":"OpenSSH SSH Server","Status":"Running","StartType":"Automatic"}`)
	if err != nil || len(one) != 1 || one[0].Name != "sshd" {
		t.Fatalf("single object parse failed: %+v, err=%v", one, err)
	}
}
