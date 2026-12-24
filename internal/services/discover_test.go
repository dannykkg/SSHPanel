package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"sshpanel/internal/i18n"
)

func TestClassifySystemdStatus(t *testing.T) {
	tests := []struct {
		name       string
		out        string
		err        error
		wantStatus string
	}{
		{
			name:       "active normal",
			out:        "active\n",
			err:        nil,
			wantStatus: "running",
		},
		{
			name:       "active with preceding stderr noise",
			out:        "mesg: ttyname failed: Inappropriate ioctl for device\nactive\n",
			err:        nil,
			wantStatus: "running",
		},
		{
			name:       "reloading",
			out:        "reloading\n",
			err:        nil,
			wantStatus: "running",
		},
		{
			name:       "activating",
			out:        "activating\n",
			err:        &ssh.ExitError{},
			wantStatus: "attention",
		},
		{
			name:       "failed",
			out:        "failed\n",
			err:        &ssh.ExitError{},
			wantStatus: "attention",
		},
		{
			name:       "inactive genuine stopped",
			out:        "inactive\n",
			err:        &ssh.ExitError{},
			wantStatus: "stopped",
		},
		{
			name:       "deadline exceeded must NOT report stopped",
			out:        "",
			err:        context.DeadlineExceeded,
			wantStatus: "attention",
		},
		{
			name:       "ssh EOF must NOT report stopped",
			out:        "",
			err:        io.EOF,
			wantStatus: "attention",
		},
		{
			name:       "empty output with exit error must NOT report stopped",
			out:        "  \n ",
			err:        &ssh.ExitError{},
			wantStatus: "attention",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotStatus, gotDetail := classifySystemdStatus(tc.out, tc.err)
			if gotStatus != tc.wantStatus {
				t.Fatalf("classifySystemdStatus(%q, %v) = (%q, %q), want status %q", tc.out, tc.err, gotStatus, gotDetail, tc.wantStatus)
			}
		})
	}
}

func TestClassifyCustomStatus(t *testing.T) {
	if st, _ := classifyCustomStatus(nil); st != "running" {
		t.Fatalf("nil err: got %q want running", st)
	}
	if st, _ := classifyCustomStatus(&ssh.ExitError{}); st != "stopped" {
		t.Fatalf("ExitError: got %q want stopped", st)
	}
	if st, _ := classifyCustomStatus(context.DeadlineExceeded); st != "attention" {
		t.Fatalf("DeadlineExceeded: got %q want attention", st)
	}
	if st, _ := classifyCustomStatus(errors.New("ssh: connection reset")); st != "attention" {
		t.Fatalf("transport error: got %q want attention", st)
	}
}

func TestFilterConfigCandidates(t *testing.T) {
	lines := []string{
		"./package.json",
		"./package-lock.json",
		"./tsconfig.json",
		"./config.yaml",
		"./conf/app.json",
		"./.env.production",
		"./settings.ini",
		"./README.md",
	}
	got := filterConfigCandidates("/opt/demo", lines)
	if len(got) != 4 {
		t.Fatalf("expected 4 config candidates, got %d: %+v", len(got), got)
	}
	if got[0].Path != "/opt/demo/config.yaml" || got[0].Format != "yaml" {
		t.Fatalf("unexpected first candidate: %+v", got[0])
	}
	if got[2].Path != "/opt/demo/.env.production" || got[2].Format != "env" {
		t.Fatalf("unexpected env candidate: %+v", got[2])
	}
}

func TestClassifySystemdProbe(t *testing.T) {
	st, detail := classifySystemdProbe("gitea.service", "===ACTIVE===\nactive\n===SHOW===\nLoadState=loaded\nActiveState=active\nSubState=running\n", nil)
	if st != "running" || detail != "active (running)" {
		t.Fatalf("expected running/active (running), got %q / %q", st, detail)
	}

	st, detail = classifySystemdProbe("gitea.service", "===ACTIVE===\ninactive\n===SHOW===\nLoadState=loaded\nActiveState=inactive\nSubState=dead\n", nil)
	if st != "stopped" {
		t.Fatalf("expected stopped, got %q / %q", st, detail)
	}

	st, detail = classifySystemdProbe("missing.service", "===ACTIVE===\ninactive\n===SHOW===\nLoadState=not-found\nActiveState=inactive\nSubState=dead\n", nil)
	if st != "attention" || detail != i18n.T("services.status.unit_not_found", "unit", "missing.service") {
		t.Fatalf("expected not-found attention, got %q / %q", st, detail)
	}

	st, detail = classifySystemdProbe("gitea.service", "===ACTIVE===\nFailed to connect to bus: No such file or directory\n===SHOW===\nFailed to connect to bus: No such file or directory\n", &ssh.ExitError{})
	if st != "attention" || !strings.Contains(detail, "Failed to connect to bus") {
		t.Fatalf("expected diagnostic attention, got %q / %q", st, detail)
	}

	st, detail = classifySystemdProbe("gitea.service", "", context.DeadlineExceeded)
	if st != "attention" || detail != i18n.T("services.status.probe_timeout") {
		t.Fatalf("expected timeout attention, got %q / %q", st, detail)
	}
}

func TestConfirmProbeBehavior(t *testing.T) {
	cfg := ProbeConfirmConfig{
		ConfirmRetries: 3,
		RetryInterval:  5 * time.Millisecond,
	}

	// 1. Healthy on first try -> runs exactly once
	calls := 0
	got, attempts := confirmProbe(context.Background(), cfg, func(_ context.Context, _ int) string {
		calls++
		return "running"
	}, func(s string) bool { return s == "running" })
	if got != "running" || attempts != 1 || calls != 1 {
		t.Fatalf("healthy case: got=%q attempts=%d calls=%d", got, attempts, calls)
	}

	// 2. Transient blip (fail twice, recover on 3rd) -> short-circuits as healthy
	calls = 0
	seq := []string{"stopped", "attention", "running", "stopped"}
	got, attempts = confirmProbe(context.Background(), cfg, func(_ context.Context, attempt int) string {
		calls++
		return seq[attempt]
	}, func(s string) bool { return s == "running" })
	if got != "running" || attempts != 3 || calls != 3 {
		t.Fatalf("transient recovery case: got=%q attempts=%d calls=%d", got, attempts, calls)
	}

	// 3. Persistent failure -> runs 1 initial + 3 retries = 4 attempts before confirming abnormal
	calls = 0
	got, attempts = confirmProbe(context.Background(), cfg, func(_ context.Context, _ int) string {
		calls++
		return "stopped"
	}, func(s string) bool { return s == "running" })
	if got != "stopped" || attempts != 4 || calls != 4 {
		t.Fatalf("persistent failure case: got=%q attempts=%d calls=%d", got, attempts, calls)
	}

	// 4. Context cancellation stops retries immediately
	ctx, cancel := context.WithCancel(context.Background())
	calls = 0
	got, attempts = confirmProbe(ctx, ProbeConfirmConfig{ConfirmRetries: 3, RetryInterval: time.Second}, func(_ context.Context, _ int) string {
		calls++
		cancel()
		return "stopped"
	}, func(s string) bool { return s == "running" })
	if got != "stopped" || attempts != 1 || calls != 1 {
		t.Fatalf("cancelled ctx case: got=%q attempts=%d calls=%d", got, attempts, calls)
	}
}

func TestLocalizeDirTagAndSupervisorSentinel(t *testing.T) {
	defer i18n.SetLang(i18n.Lang())
	i18n.SetLang(i18n.EN)
	if got := localizeDirTag(dirTagProject + " · Git"); got != "Project · Git" {
		t.Fatalf("localizeDirTag = %q", got)
	}
	if got := localizeDirTag("Node.js · Git"); got != "Node.js · Git" {
		t.Fatalf("localizeDirTag changed a non-project tag: %q", got)
	}
	wrapped := fmt.Errorf("probe: %w", ErrSupervisorNotInstalled)
	if !errors.Is(wrapped, ErrSupervisorNotInstalled) {
		t.Fatal("ErrSupervisorNotInstalled not matched through wrapping")
	}
}
