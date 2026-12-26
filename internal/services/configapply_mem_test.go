package services

import "testing"

func TestMemBackupRoundTrip(t *testing.T) {
	id := saveMemBackup("h1", `C:\app\web.config`, "original")
	if _, ok := takeMemBackup(id, "h2", `C:\app\web.config`); ok {
		t.Fatal("backup must not be usable for another host")
	}
	if _, ok := takeMemBackup(id, "h1", `C:\other`); ok {
		t.Fatal("backup must not be usable for another path")
	}
	got, ok := takeMemBackup(id, "h1", `C:\app\web.config`)
	if !ok || got != "original" {
		t.Fatalf("got %q, %v", got, ok)
	}
	if _, ok := takeMemBackup(id, "h1", `C:\app\web.config`); ok {
		t.Fatal("backup must be single use")
	}
}
