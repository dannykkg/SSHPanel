package dbclient

import "testing"

func TestParseWindowsDiscoveredDBs(t *testing.T) {
	raw := `===WINLISTEN===
0.0.0.0	5432	postgres
127.0.0.1	6379	com.docker.backend
127.0.0.1	3306	mysqld
===DOCKER===
dev-redis	redis:7-alpine	0.0.0.0:6379->6379/tcp
`
	res := parseWindowsDiscoveredDBs(raw, map[string]bool{})
	if len(res) != 3 {
		t.Fatalf("expected 3 DBs (docker redis + host pg + host mysql), got %d: %+v", len(res), res)
	}
	if res[0].Engine != "redis" || res[0].Source != "docker" || res[0].Port != 6379 {
		t.Fatalf("unexpected docker redis entry: %+v", res[0])
	}
	if res[1].Engine != "postgres" || res[1].Port != 5432 {
		t.Fatalf("unexpected postgres entry: %+v", res[1])
	}
	if res[2].Engine != "mysql" || res[2].Port != 3306 {
		t.Fatalf("unexpected mysql entry: %+v", res[2])
	}
}
