// zh-CN text for backend error codes from internal/relay (Go: apperr.New / apperr.Wrap).
// Key = error code; value = translation using the same {param} placeholders as the Go message.
// English needs no entry: the frontend falls back to the Go message.
const relay: Record<string, string> = {
  // 主控端连接（relay/client）
  'relay.profile_not_found': '未找到中转服务器配置 {id}',
  'relay.master_token_missing': '中转服务器「{name}」缺少 Master Token',
  'relay.dial_ids_missing': '缺少 RelayID 或 NodeID',
  'relay.profile_disabled': '中转服务器「{name}」已停用',
  'relay.dial_unauthorized': '中转服务器「{name}」认证失败（Master Token 无效）',
  'relay.dial_failed': '连接中转服务器「{name}」失败',
  'relay.handshake_failed': '等待中转通道握手失败',
  'relay.channel_failed': '中转通道建立失败',
  'relay.master_token_unauthorized': 'Master Token 认证失败',
  'relay.connect_failed': '连接 Relay 失败',
  'relay.status_failed': 'Relay 状态检查失败（HTTP {status}）',
  'relay.list_nodes_failed': '拉取节点列表失败（HTTP {status}）',
  'relay.join_token_failed': '生成配对码失败（HTTP {status}）: {detail}',
  'relay.revoke_node_failed': '吊销设备失败（HTTP {status}）: {detail}',

  // 一键部署（relay/deploy）
  'relay.cross_compile_failed': '交叉编译 {bin} (linux/{arch}) 失败（{output}）',
  'relay.bundle_missing': '未找到打包的 {file}，请先执行 ./start.sh build 构建包含 Relay 组件的应用包',
  'relay.sftp_write_failed': 'SFTP 写入 {path} 失败',
  'relay.deploy_local_host': '不能将内置本机部署为公网 Relay，请选择一台公网 Linux 主机',
  'relay.deploy_linux_only': '一键部署 Relay 目前仅支持 Linux (systemd) 主机',
  'relay.deploy_public_host_missing': '缺少公网访问地址（IP 或域名）',
  'relay.deploy_probe_failed': '探测目标主机架构失败',
  'relay.deploy_os_unsupported': '目标主机系统为 {os}，一键部署目前仅支持 Linux',
  'relay.deploy_arch_unsupported': '不支持的目标 CPU 架构: {arch}',
  'relay.deploy_upload_failed': '上传 sp-relay 安装包失败',
  'relay.deploy_install_failed': '安装并启动 sp-relay 服务失败（{output}）',
  'relay.deploy_no_fingerprint': 'sp-relay 未在预期时间内生成 TLS 证书指纹，请检查服务日志：{logs}',
  'relay.restart_failed': '重启 sp-relay 失败（{output}）',
  'relay.stop_failed': '停止 sp-relay 失败（{output}）',
  'relay.uninstall_failed': '卸载清除 sp-relay 失败（{output}）',
  'relay.unknown_action': '未知操作: {action}',

  // 地址与 TLS（relay/wsconn）
  'relay.endpoint_empty': 'Relay 地址不能为空',
  'relay.endpoint_invalid': '无效的 Relay 地址 {endpoint}',
  'relay.endpoint_bad_scheme': '不支持的 Relay 协议 {scheme}（仅支持 wss/https/ws/http）',
  'relay.endpoint_no_host': 'Relay 地址缺少主机名: {endpoint}',
  'relay.fingerprint_bad_length': 'TLS 证书指纹长度无效（需要 64 位 SHA-256 十六进制）',
  'relay.fingerprint_bad_hex': 'TLS 证书指纹不是有效十六进制',
  'relay.no_tls_cert': 'Relay 未提供 TLS 证书',
  'relay.fingerprint_mismatch': 'Relay TLS 证书指纹不匹配（期望 {expected}，实际 {actual}）',

  // 配对串（relay/proto）
  'relay.join_bundle_incomplete': 'join bundle 缺少 endpoint 或 token',
  'relay.join_bundle_bad_prefix': '无效的配对串格式（应以 spr1. 开头）',
  'relay.join_bundle_decode_failed': '配对串解码失败',
  'relay.join_bundle_parse_failed': '配对串解析失败',
  'relay.join_bundle_missing_fields': '配对串缺少 Relay 地址或配对令牌',
  'relay.master_bundle_missing_fields': '主控连接串缺少 Relay 地址或 Master Token',
  'relay.master_bundle_bad_prefix': '无效的主控连接串格式（应以 spm1. 开头）',
  'relay.master_bundle_decode_failed': '主控连接串解码失败',
  'relay.master_bundle_parse_failed': '主控连接串解析失败',

  // 被控节点（relay/node）
  'relay.node_config_perm': '节点配置文件权限过宽 ({mode})，存在被本机其他进程篡改风险，请执行 chmod 600 {path}',
  'relay.node_config_parse_failed': '解析节点配置文件失败',
  'relay.register_connect_failed': '连接 Relay 注册失败',
  'relay.register_rejected': '注册被拒绝: {detail}',
  'relay.register_failed': '注册失败（HTTP {status}）: {detail}',
  'relay.register_bad_response': '解析注册响应失败',
  'relay.register_incomplete': 'Relay 返回的节点凭证不完整',
  'relay.node_not_paired': '节点尚未配对 Relay（缺少地址或 NodeToken）',
  'relay.node_lock_failed': '获取节点单实例锁失败',
  'relay.node_revoked': '该设备已被主控端吊销，请重新配对',
  'relay.node_token_invalid': '节点凭证无效或已被吊销',
};

export default relay;
