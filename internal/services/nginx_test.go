package services

import (
	"strings"
	"testing"
)

func TestNginxMainConfHierarchicalAndCommentedDisabled(t *testing.T) {
	src := `user  nginx;
worker_processes  4;

#error_log  logs/error.log;
#error_log  logs/error.log  notice;
#pid        logs/nginx.pid;

events {
    worker_connections  1024;
}

http {
    include       mime.types;
    default_type  application/octet-stream;

    #log_format  main  '$remote_addr - $remote_user [$time_local] "$request" '
    #                  '$status $body_bytes_sent';

    sendfile        on;
    #gzip  on;

    upstream blog_backend {
        server 127.0.0.1:3001;
    }

    server {
        listen 443 ssl http2;
        server_name blog.danny.dev;
        add_header Content-Security-Policy "default-src 'self'; script-src 'self';";

        location ~ "^/posts/[0-9]{4}/[0-9]{2}$" {
            proxy_pass http://blog_backend;
            proxy_set_header Host $host;
        }

        #location ~ \.php$ {
        #    root           html;
        #    fastcgi_pass   127.0.0.1:9000;
        #}
    }

    # HTTPS example server
    #server {
    #    listen       8443 ssl;
    #    server_name  demo.local;
    #    location / {
    #        root   html;
    #    }
    #}
}
`
	doc := ParseNginxSource("/usr/local/nginx/conf/nginx.conf", src)
	if doc.FallbackRaw {
		t.Fatalf("unexpected FallbackRaw: %s", doc.FallbackReason)
	}
	if doc.Domain != "blog.danny.dev" {
		t.Fatalf("expected domain blog.danny.dev, got %q", doc.Domain)
	}
	if len(doc.Nodes) != 3 {
		t.Fatalf("expected 3 top-level blocks (main, events, http), got %d: %+v", len(doc.Nodes), doc.Nodes)
	}

	// Verify main block has enabled user/worker_processes and disabled error_log/pid!
	mainBlk := doc.Nodes[0]
	if mainBlk.Key != "main" {
		t.Fatalf("expected first block main, got %s", mainBlk.Key)
	}
	var enabledUser, disabledErrLog, disabledPid bool
	for _, c := range mainBlk.Children {
		if c.Kind == "directive" && c.Key == "user" && c.Enabled && c.Value == "nginx" {
			enabledUser = true
		}
		if c.Kind == "directive" && c.Key == "error_log" && !c.Enabled && c.Value == "logs/error.log  notice" {
			disabledErrLog = true
		}
		if c.Kind == "directive" && c.Key == "pid" && !c.Enabled && c.Value == "logs/nginx.pid" {
			disabledPid = true
		}
	}
	if !enabledUser || !disabledErrLog || !disabledPid {
		t.Fatalf("main directives not parsed cleanly: user=%v errlog=%v pid=%v children=%+v", enabledUser, disabledErrLog, disabledPid, mainBlk.Children)
	}

	// Verify http block contains disabled gzip, active upstream, active server (with regex location + disabled php location), plain comment, and disabled server block!
	httpBlk := doc.Nodes[2]
	if httpBlk.Key != "http" {
		t.Fatalf("expected third block http, got %s", httpBlk.Key)
	}
	var foundDisabledGzip, foundDisabledLogFmt, foundUpstream, foundActiveSrv, foundDisabledSrv, foundPlainComment bool
	for _, c := range httpBlk.Children {
		if c.Kind == "directive" && c.Key == "gzip" && !c.Enabled && c.Value == "on" {
			foundDisabledGzip = true
		}
		if c.Kind == "directive" && c.Key == "log_format" && !c.Enabled {
			foundDisabledLogFmt = true
		}
		if c.Kind == "block" && c.Key == "upstream" && c.Enabled {
			foundUpstream = true
		}
		if c.Kind == "block" && c.Key == "server" && c.Enabled {
			foundActiveSrv = true
			var foundRegexLoc, foundDisabledPhpLoc, foundCSP bool
			for _, sc := range c.Children {
				if sc.Kind == "directive" && sc.Key == "add_header" && strings.Contains(sc.Value, `default-src 'self';`) {
					foundCSP = true
				}
				if sc.Kind == "block" && sc.Key == "location" && sc.Enabled && strings.Contains(sc.Args, `[0-9]{4}`) {
					foundRegexLoc = true
				}
				if sc.Kind == "block" && sc.Key == "location" && !sc.Enabled && strings.Contains(sc.Args, `\.php$`) {
					foundDisabledPhpLoc = true
				}
			}
			if !foundCSP || !foundRegexLoc || !foundDisabledPhpLoc {
				t.Fatalf("server children check failed: csp=%v regex=%v php=%v", foundCSP, foundRegexLoc, foundDisabledPhpLoc)
			}
		}
		if c.Kind == "comment" && strings.Contains(c.Value, "HTTPS example server") {
			foundPlainComment = true
		}
		if c.Kind == "block" && c.Key == "server" && !c.Enabled {
			foundDisabledSrv = true
		}
	}
	if !foundDisabledGzip || !foundDisabledLogFmt || !foundUpstream || !foundActiveSrv || !foundDisabledSrv || !foundPlainComment {
		t.Fatalf("http children check failed: gzip=%v logfmt=%v up=%v activeSrv=%v disSrv=%v cmt=%v",
			foundDisabledGzip, foundDisabledLogFmt, foundUpstream, foundActiveSrv, foundDisabledSrv, foundPlainComment)
	}

	// Toggle gzip ON, compile, and re-parse -> verify gzip is now active and disabled server stays disabled!
	for i := range doc.Nodes[2].Children {
		if doc.Nodes[2].Children[i].Key == "gzip" {
			doc.Nodes[2].Children[i].Enabled = true
		}
	}
	compiled := CompileNginxDoc(doc)
	if !strings.Contains(compiled, "\n    gzip on;\n") {
		t.Fatalf("expected enabled gzip on; in compiled output:\n%s", compiled)
	}

	doc2 := ParseNginxSource("/usr/local/nginx/conf/nginx.conf", compiled)
	if doc2.FallbackRaw {
		t.Fatalf("re-parse failed: %s", doc2.FallbackReason)
	}
	var gzipNowOn, disSrvStillOff bool
	for _, c := range doc2.Nodes[2].Children {
		if c.Kind == "directive" && c.Key == "gzip" && c.Enabled {
			gzipNowOn = true
		}
		if c.Kind == "block" && c.Key == "server" && !c.Enabled {
			disSrvStillOff = true
		}
	}
	if !gzipNowOn || !disSrvStillOff {
		t.Fatalf("roundtrip check failed: gzipNowOn=%v disSrvStillOff=%v", gzipNowOn, disSrvStillOff)
	}
}

func TestNginxMalformedFallsBackToRaw(t *testing.T) {
	broken := "server {\n  listen 80;\n  location / {\n    proxy_pass http://127.0.0.1:3000;\n"
	doc := ParseNginxSource("/etc/nginx/conf.d/bad.conf", broken)
	if !doc.FallbackRaw {
		t.Fatalf("expected FallbackRaw=true on unclosed braces")
	}
}

func TestNginxLuaBlockAndURLFragmentAndEmptyNodes(t *testing.T) {
	src := `server {
    listen 80;
    server_name lua.example.com;
    return 302 https://example.com/app#section; # trailing note
    location /lua {
        content_by_lua_block {
            local x = { a = 1, b = "hello; # not comment" }
            ngx.say(x.b)
        }
    }
}
`
	doc := ParseNginxSource("/etc/nginx/conf.d/lua.conf", src)
	if doc.FallbackRaw {
		t.Fatalf("unexpected FallbackRaw: %s", doc.FallbackReason)
	}
	compiled := CompileNginxDoc(doc)
	if !strings.Contains(compiled, "https://example.com/app#section;") {
		t.Fatalf("URL # fragment was truncated:\n%s", compiled)
	}
	if !strings.Contains(compiled, `local x = { a = 1, b = "hello; # not comment" }`) || !strings.Contains(compiled, `ngx.say(x.b)`) {
		t.Fatalf("lua block body was mangled:\n%s", compiled)
	}
	// Deleting all top-level nodes must compile to empty string, not fallback to stale Raw
	emptyDoc := NginxDoc{Path: "/etc/nginx/conf.d/empty.conf", Raw: "server { listen 80; }", Nodes: []NginxNode{}}
	if out := CompileNginxDoc(emptyDoc); out != "" {
		t.Fatalf("expected empty compiled output for empty Nodes, got %q", out)
	}
}
