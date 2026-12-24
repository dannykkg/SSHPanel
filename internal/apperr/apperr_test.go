package apperr

import (
	"errors"
	"fmt"
	"testing"
)

func TestErrorRendersParamsAndCause(t *testing.T) {
	base := errors.New("dial tcp: timeout")
	e := Wrap(base, "ssh.connect_failed", "failed to connect to {host}:{port}", "host", "10.0.0.1", "port", 22)
	if got, want := e.Error(), "failed to connect to 10.0.0.1:22: dial tcp: timeout"; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	if !errors.Is(e, base) {
		t.Fatal("errors.Is should reach the cause")
	}
}

func TestSentinelIdentity(t *testing.T) {
	sentinel := New("vault.locked", "vault is locked")
	wrapped := fmt.Errorf("op: %w", sentinel)
	if !errors.Is(wrapped, sentinel) {
		t.Fatal("errors.Is should match a wrapped sentinel")
	}
}

func TestToPayload(t *testing.T) {
	inner := New("vault.locked", "vault is locked")
	p := ToPayload(Wrap(inner, "host.save_failed", "failed to save host {name}", "name", "web"))
	if p.Code != "host.save_failed" || p.Message != "failed to save host web" || p.Params["name"] != "web" {
		t.Fatalf("unexpected outer payload: %+v", p)
	}
	if p.Cause == nil || p.Cause.Code != "vault.locked" {
		t.Fatalf("unexpected cause: %+v", p.Cause)
	}

	plain := ToPayload(errors.New("boom"))
	if plain.Code != "" || plain.Message != "boom" || plain.Cause != nil {
		t.Fatalf("unexpected plain payload: %+v", plain)
	}

	mixed := ToPayload(fmt.Errorf("parse state.json: %w", inner))
	if mixed.Code != "" || mixed.Message != "parse state.json" || mixed.Cause == nil || mixed.Cause.Code != "vault.locked" {
		t.Fatalf("unexpected mixed payload: %+v", mixed)
	}

	if ToPayload(nil) != nil {
		t.Fatal("nil error should give nil payload")
	}
}

func TestRenderPlural(t *testing.T) {
	tmpl := "{count} {count|item|items}"
	if got := Render(tmpl, map[string]any{"count": 1}); got != "1 item" {
		t.Fatalf("singular = %q", got)
	}
	if got := Render(tmpl, map[string]any{"count": 3}); got != "3 items" {
		t.Fatalf("plural = %q", got)
	}
}
