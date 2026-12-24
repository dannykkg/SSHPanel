// zh-CN text for backend error codes from the root package (app*.go, tray*.go, main.go) (Go: apperr.New / apperr.Wrap).
// Key = error code; value = translation using the same {param} placeholders as the Go message.
// English needs no entry: the frontend falls back to the Go message.
const app: Record<string, string> = {
  'settings.invalid_language': '不支持的语言：{lang}',
  'app.local_host_undeletable': '内置本机节点不可删除',
  'app.local_host_no_bypass_tun': '本机节点无需绕过 TUN',
  'app.host_not_found': '主机不存在',
  'app.host_id_not_found': '未找到主机 {id}',
  'app.url_scheme_unsupported': '仅支持 http:// 或 https:// 网址',
  'app.workbench_item_not_found': '未找到该工作台项',
  'app.nginx_test_failed': 'nginx -t 语法校验失败: {output}',
  'app.custom_cmds_missing': '未配置自定义执行命令',
  'app.log_path_missing': '未配置日志文件路径',
  'app.command_empty': '对应命令为空',
  'app.action_unsupported': '不支持的操作类型：{action}',
  'app.quick_action_not_found': '未找到该快捷动作',
  'app.workbench_card_not_found': '未找到该工作台卡片',
  'app.download_nothing_selected': '请先选择要下载的文件或文件夹',
  'app.git_repo_not_found': '仓库不存在',
  'app.local_host_no_agent': '内置本机节点不支持 AI 鉴权代理',
  'app.export_format_unsupported': '仅支持导出 csv 或 json 格式',
  'app.image_name_required': '镜像名称不能为空',
  'app.relay_master_token_required': '新增中转服务器必须填写 Master Token',
  'app.relay_not_found': '未找到该 Relay 配置',
  'app.relay_no_managed_host': '该 Relay 未关联受管公网主机，无法远程运维',
  'app.selected_relay_not_found': '未找到所选 Relay',
  'app.local_node_not_paired': '本机尚未配对 Relay，请先粘贴配对串或选择 Relay 完成配对',
  'app.local_host_no_rdp': '本机节点无需远程桌面',
  'app.rdp_forward_failed': '为 Relay 主机建立 RDP 本地转发失败',
  'app.host_address_empty': '主机地址为空',
  'app.rdp_dir_create_failed': '创建 RDP 配置目录失败',
  'app.rdp_file_write_failed': '生成 .rdp 文件失败',
  'app.rdp_client_launch_failed': '已生成 {path}，但自动拉起外部 RDP 客户端失败（请确认已安装 Windows App / RDP 客户端）: {output}',
};

export default app;
