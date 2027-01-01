#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_PATH="$ROOT_DIR/build/bin/SSHPanel.app"
SP_BIN="$ROOT_DIR/bin/sp"

# 确保 ~/go/bin 与常见路径在 PATH 中
GOPATH_BIN="$(go env GOPATH 2>/dev/null || echo "$HOME/go")/bin"
export PATH="/usr/local/go/bin:$GOPATH_BIN:/opt/homebrew/bin:/usr/local/bin:$PATH"

WAILS_BIN="$(command -v wails || true)"
if [[ -z "$WAILS_BIN" && -x "$GOPATH_BIN/wails" ]]; then
  WAILS_BIN="$GOPATH_BIN/wails"
fi

require_wails() {
  if [[ -z "$WAILS_BIN" ]]; then
    echo "未找到 wails 命令，正在安装 Wails v2 CLI..."
    go install github.com/wailsapp/wails/v2/cmd/wails@latest
    WAILS_BIN="$GOPATH_BIN/wails"
  fi
}

refresh_mac_icon_cache() {
  local bundle="$1"
  [[ -d "$bundle" ]] || return 0
  touch "$bundle" "$bundle/Contents/Info.plist" 2>/dev/null || true
  local lsreg="/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister"
  if [[ -x "$lsreg" ]]; then
    "$lsreg" -f "$bundle" >/dev/null 2>&1 || true
  fi
}

sign_mac_app() {
  local bundle="$1"
  [[ "$(uname -s)" == "Darwin" && -d "$bundle" ]] || return 0
  local identity="${SSHPANEL_SIGN_IDENTITY:-}"
  if [[ -z "$identity" ]]; then
    identity="$(security find-identity -v -p codesigning 2>/dev/null \
      | awk -F'"' '/Developer ID Application:/ {print $2; exit}')"
  fi
  if [[ -z "$identity" ]]; then
    identity="$(security find-identity -v -p codesigning 2>/dev/null \
      | awk -F'"' '/Apple Development:/ {print $2; exit}')"
  fi
  if [[ -n "$identity" ]]; then
    echo "==> 使用本机证书签名应用: $identity"
    local sign_opts=(--force --sign "$identity")
    if [[ "$identity" == Developer\ ID\ Application:* ]]; then
      sign_opts+=(--options runtime --timestamp)
    fi
    if [[ -f "$bundle/Contents/MacOS/sp" ]]; then
      codesign "${sign_opts[@]}" "$bundle/Contents/MacOS/sp"
    fi
    codesign "${sign_opts[@]}" "$bundle"
  else
    echo "==> 使用 ad-hoc 签名并绑定 Info.plist (com.wails.sshpanel) ..."
    codesign --force --deep --sign - --identifier com.wails.sshpanel "$bundle"
  fi
}

build_relay_assets() {
  echo "==> 交叉编译并压缩 sp-relay 与 sp-node (linux/amd64, linux/arm64)..."
  mkdir -p "$ROOT_DIR/bin/relay"
  for bin in sp-relay sp-node; do
    for arch in amd64 arm64; do
      local raw="$ROOT_DIR/bin/relay/${bin}-linux-${arch}"
      local gz="${raw}.gz"
      (cd "$ROOT_DIR" && GOOS=linux GOARCH="$arch" CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "$raw" "./cmd/$bin")
      gzip -9 -f "$raw"
    done
  done
  echo "==> 编译本机 sp-relay 与 sp-node..."
  (cd "$ROOT_DIR" && go build -o "$ROOT_DIR/bin/sp-relay" ./cmd/sp-relay)
  (cd "$ROOT_DIR" && go build -o "$ROOT_DIR/bin/sp-node" ./cmd/sp-node)
}

do_build() {
  require_wails
  build_relay_assets
  echo "==> 编译 SSHPanel.app ..."
  (cd "$ROOT_DIR" && "$WAILS_BIN" build -clean)
  echo "==> 编译 sp 命令行工具..."
  mkdir -p "$ROOT_DIR/bin"
  (cd "$ROOT_DIR" && go build -o "$SP_BIN" ./cmd/sp)
  cp "$SP_BIN" "$APP_PATH/Contents/MacOS/sp"
  chmod +x "$APP_PATH/Contents/MacOS/sp"
  mkdir -p "$APP_PATH/Contents/Resources/relay"
  cp "$ROOT_DIR/bin/relay/"*.gz "$APP_PATH/Contents/Resources/relay/"
  sign_mac_app "$APP_PATH"
  refresh_mac_icon_cache "$APP_PATH"
  echo "==> 构建完成："
  echo "    应用  : $APP_PATH"
  echo "    CLI   : $SP_BIN"
  echo "    Relay : $ROOT_DIR/bin/relay/*.gz (已打包至应用 Resources)"
}

do_open() {
  if [[ ! -d "$APP_PATH" ]]; then
    echo "未找到已编译应用，先执行构建..."
    do_build
  fi
  echo "==> 启动 SSHPanel.app ..."
  open "$APP_PATH"
}

do_dev() {
  require_wails
  echo "==> 启动 Wails 开发模式（热重载）..."
  cd "$ROOT_DIR"
  exec "$WAILS_BIN" dev
}

do_test() {
  echo "==> 运行 Go 测试..."
  (cd "$ROOT_DIR" && go test -count=1 ./...)
  echo "==> 检查前端 TypeScript 编译..."
  (cd "$ROOT_DIR/frontend" && npx tsc --noEmit)
  echo "==> 全部检查通过"
}

do_install() {
  if [[ ! -d "$APP_PATH" || ! -x "$SP_BIN" ]]; then
    do_build
  fi
  echo "==> 安装 SSHPanel.app 到 /Applications ..."
  rm -rf /Applications/SSHPanel.app
  cp -R "$APP_PATH" /Applications/SSHPanel.app
  refresh_mac_icon_cache /Applications/SSHPanel.app

  SP_TARGET="/usr/local/bin/sp"
  if ln -sf "/Applications/SSHPanel.app/Contents/MacOS/sp" "$SP_TARGET" 2>/dev/null; then
    echo "==> 已软链 sp 到 $SP_TARGET"
  else
    mkdir -p "$HOME/.local/bin"
    SP_TARGET="$HOME/.local/bin/sp"
    ln -sf "/Applications/SSHPanel.app/Contents/MacOS/sp" "$SP_TARGET"
    echo "==> 已软链 sp 到 $SP_TARGET（请确保 ~/.local/bin 在 PATH 中）"
  fi
  echo "==> 安装完成，可在聚焦搜索(Spotlight)直接打开 SSHPanel"
}

usage() {
  cat <<'EOF'
SSHPanel 启动脚本

用法:
  ./start.sh           启动已编译的 SSHPanel.app（未编译时自动构建）
  ./start.sh dev       以 Wails 热重载开发模式启动
  ./start.sh build     重新编译 SSHPanel.app 和 sp 命令行工具
  ./start.sh test      运行后端 Go 测试与前端类型检查
  ./start.sh install   安装到 /Applications/SSHPanel.app 并软链 sp 到 PATH
  ./start.sh help      显示帮助
EOF
}

case "${1:-open}" in
  open|start) do_open ;;
  dev)        do_dev ;;
  build)      do_build ;;
  test)       do_test ;;
  install)    do_install ;;
  help|-h|--help) usage ;;
  *)
    echo "未知命令: $1" >&2
    usage
    exit 1
    ;;
esac
