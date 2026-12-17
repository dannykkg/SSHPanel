package services

import "testing"

func TestParseDockerPSOutput(t *testing.T) {
	sample := `{"ID":"a1b2c3d4e5f6","Names":"web-api","Image":"nginx:alpine","State":"running","Status":"Up 2 hours","Ports":"0.0.0.0:8080->80/tcp, :::8080->80/tcp, 127.0.0.1:9000->9000/tcp","Labels":"com.docker.compose.project=shop,com.docker.compose.service=api","Networks":"shop_default"}
{"ID":"deadbeef0001","Names":"worker","Image":"app:latest","State":"exited","Status":"Exited (0) 5 minutes ago","Ports":"","Labels":"","Networks":"bridge"}`
	list := parseDockerPSOutput(sample)
	if len(list) != 2 {
		t.Fatalf("expected 2 containers, got %d", len(list))
	}
	if list[0].Name != "web-api" || list[0].ComposeProject != "shop" || list[0].ComposeService != "api" {
		t.Fatalf("unexpected container[0]: %+v", list[0])
	}
	if len(list[0].PortMappings) != 2 {
		t.Fatalf("expected 2 deduped port mappings, got %d: %+v", len(list[0].PortMappings), list[0].PortMappings)
	}
	if list[0].PortMappings[0].HostPort != 8080 || list[0].PortMappings[0].HostIP != "127.0.0.1" {
		t.Fatalf("unexpected port[0]: %+v", list[0].PortMappings[0])
	}
}

func TestParseComposeLSJSON(t *testing.T) {
	sample := `[{"Name":"blog","Status":"running(2), exited(1)","ConfigFiles":"/srv/blog/docker-compose.yml"}]`
	projs := parseComposeLSJSON(sample)
	if len(projs) != 1 {
		t.Fatalf("expected 1 project, got %d", len(projs))
	}
	if projs[0].Running != 2 || projs[0].Total != 3 || projs[0].WorkDir != "/srv/blog" {
		t.Fatalf("unexpected project: %+v", projs[0])
	}
}

func TestSensitiveEnvKey(t *testing.T) {
	if !isSensitiveEnvKey("MYSQL_ROOT_PASSWORD") || !isSensitiveEnvKey("JWT_SECRET") || !isSensitiveEnvKey("API_TOKEN") {
		t.Fatal("expected sensitive keys to be flagged")
	}
	if isSensitiveEnvKey("NODE_ENV") || isSensitiveEnvKey("PORT") {
		t.Fatal("expected non-sensitive keys not to be flagged")
	}
}
