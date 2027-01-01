// zh-CN text for backend error codes from internal/netdial (Go: apperr.New / apperr.Wrap).
// Key = error code; value = translation using the same {param} placeholders as the Go message.
// English needs no entry: the frontend falls back to the Go message.
const netdial: Record<string, string> = {
  'netdial.resolve_failed': '通过物理网卡 {iface} 解析域名 {host} 失败',
  'netdial.no_physical_iface': '未检测到可用的活跃物理网卡，无法绕过 TUN 直连',
  'netdial.no_ipv6_route': '物理网卡 {iface} 无 IPv6 默认路由，无法直连 IPv6 地址 {ip}',
  'netdial.overlay_dial_failed': '直连 {ip} 失败：目标地址可能是组网/VPN 内网地址，请尝试关闭该主机的「绕过 TUN」',
  'netdial.macos_local_network_denied': '无法连接局域网主机 {ip}:{port}；macOS 15+ 请检查「系统设置 → 隐私与安全性 → 本地网络」是否允许 SSHPanel（重新编译后请先关闭再重新打开该开关）',
  'netdial.dial_failed': '通过物理网卡 {iface} 直连 {ip}:{port} 失败',
};

export default netdial;
