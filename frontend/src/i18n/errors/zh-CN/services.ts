// zh-CN text for backend error codes from internal/services (Go: apperr.New / apperr.Wrap).
// Key = error code; value = translation using the same {param} placeholders as the Go message.
// English needs no entry: the frontend falls back to the Go message.
const services: Record<string, string> = {
  // 通用
  'services.file_path_required': '文件路径不能为空',
  'services.command_required': '命令不能为空',
  'services.unsupported_action': '不支持的操作: {action}',
  'services.invalid_unit_name': '非法的服务名: {unit}',
  'services.invalid_env_name': '非法的环境变量名: {name}',

  // Docker / Compose
  'services.docker_not_installed': '未检测到 Docker（该主机未安装 docker 或不在 PATH 中）',
  'services.container_id_required': '容器 ID 不能为空',
  'services.unsupported_container_action': '不支持的容器操作: {action}',
  'services.docker_inspect_parse_failed': '解析 docker inspect 失败',
  'services.unsupported_prune_target': '不支持的清理类型: {target}',
  'services.compose_not_found': '未检测到 docker compose 或 docker-compose',
  'services.compose_validate_failed': 'Compose 配置校验失败: {detail}',
  'services.compose_save_failed': '保存失败: {detail}',
  'services.compose_unsupported_action': '不支持的 Compose 操作: {action}',

  // PM2 / Supervisor / Windows 服务
  'services.pm2_unsupported_action': '不支持的 PM2 操作: {action}',
  'services.supervisor_not_installed': '未检测到 supervisorctl（该主机未安装 Supervisor）',
  'services.supervisor_status_failed': '读取 Supervisor 状态失败: {detail}',
  'services.process_name_required': '进程名不能为空',
  'services.supervisor_unsupported_action': '不支持的 Supervisor 操作: {action}',
  'services.windows_services_parse_failed': '解析 Windows 服务列表失败',
  'services.windows_service_parse_failed': '解析 Windows 服务失败',
  'services.invalid_windows_service_name': '非法的 Windows 服务名称',

  // 防火墙
  'services.port_out_of_range': '端口号 {port} 超出有效范围 (1-65535)',
  'services.invalid_port_range': '非法的端口范围: {port}',
  'services.invalid_port': '非法的端口或服务名: {port}',
  'services.invalid_source': '非法的来源 IP 或 CIDR: {from}',
  'services.port_required': '端口不能为空',
  'services.unsupported_protocol': '不支持的协议类型: {proto}（仅支持 tcp / udp / any）',
  'services.unsupported_firewall_action': '不支持的防火墙动作: {action}',
  'services.firewall_not_detected': '未检测到受支持的防火墙 (ufw / firewalld)',
  'services.firewall_rule_id_required': '规则标识不能为空',
  'services.invalid_ufw_rule_number': '无效的 UFW 规则编号',
  'services.unknown_firewalld_rule': '无法识别的 firewalld 规则',
  'services.unsupported_firewall_backend': '不支持的防火墙后端',

  // Crontab
  'services.cron_schedule_required': '调度表达式不能为空',
  'services.cron_invalid_expr': 'Cron 表达式无效',
  'services.cron_empty_job': '存在空的调度表达式或执行命令',
  'services.cron_job_invalid_schedule': '任务 {cmd} 的调度表达式无效',
  'services.cron_read_failed': '读取 Crontab 失败: {detail}',
  'services.cron_clear_failed': '清空 Crontab 失败: {detail}',
  'services.cron_save_failed': '保存 Crontab 失败: {detail}',

  // Caddy / Nginx
  'services.caddyfile_path_required': 'Caddyfile 路径不能为空',
  'services.caddy_validate_failed': 'Caddyfile 语法校验失败: {detail}',
  'services.caddy_reload_failed_rolled_back': 'Caddy 重载失败（已自动回滚原配置）: {detail}',
  'services.caddy_reload_failed': 'Caddy 重载失败（且回滚未成功，备份位于 {backup}）: {detail}',
  'services.nginx_extra_close_brace': "检测到多余的闭合花括号 '}'，已降级为源码模式",
  'services.nginx_unclosed_brace': "检测到未闭合的花括号 '{'，已降级为源码模式",
  'services.nginx_unclosed_quote': '检测到未闭合的引号字符串，已降级为源码模式',
  'services.nginx_test_failed': 'nginx -t 语法校验失败',

  // Git
  'services.git_repo_not_found': '未找到代码仓库 {id}',

  // 配置文件写回
  'services.config_path_required': '配置文件路径不能为空',
  'services.config_conflict': '远端配置文件已被其他进程或用户修改，为避免覆盖请先刷新确认或选择强制写入。',
  'services.config_write_failed': '写入配置失败: {detail}',
  'services.config_restart_failed': '配置已写入，但重启服务失败（可点击回滚恢复原配置）',
  'services.invalid_backup_path': '非法的备份文件路径',

  // 结构化配置解析与修改
  'services.format_not_patchable': '格式 {format} 不支持结构化修改',
  'services.patch_path_required': '修改路径不能为空',
  'services.unsupported_patch_op': '不支持的操作 {op}',
  'services.unsupported_value_type': '不支持的值类型 {type}',
  'services.invalid_bool': '非法布尔值 {value}',
  'services.invalid_number': '非法数字 {value}',
  'services.json_invalid': 'JSON 解析失败，已降级为源码模式',
  'services.json_trailing_content': '尾部存在多余内容: {token}',
  'services.json_too_deep': 'JSON 嵌套层级过深',
  'services.json_key_not_string': 'JSON 对象键必须为字符串',
  'services.json_invalid_delim': '非法定界符 {delim}',
  'services.json_unknown_token': '未知 JSON token 类型 {type}',
  'services.json_empty': '空文件',
  'services.json_root_not_container': '根节点不是 JSON 对象或数组',
  'services.json_parse_original_failed': '解析原 JSON 失败',
  'services.json_invalid_number': '非法 JSON 数字 {value}',
  'services.json_invalid_object': '非法 JSON 对象值',
  'services.json_invalid_array': '非法 JSON 数组值',
  'services.json_path_not_found': '未找到路径段 {seg}',
  'services.json_index_out_of_range': '数组下标越界: {index}',
  'services.json_path_not_container': '路径段 {seg} 不是容器类型',
  'services.json_parent_not_container': '目标父节点不是对象或数组',
  'services.yaml_empty': 'YAML 文件为空，已降级为源码模式',
  'services.yaml_multi_doc': '检测到多文档 YAML (---)，为避免格式失真已降级为源码模式',
  'services.yaml_invalid': 'YAML 解析失败，已降级为源码模式',
  'services.yaml_root_empty': 'YAML 根节点为空，已降级为源码模式',
  'services.yaml_root_not_container': 'YAML 根节点非键值映射或列表，已降级为源码模式',
  'services.yaml_alias': '检测到 YAML 锚点引用 (*alias)，为避免引用失效已降级为源码模式',
  'services.yaml_too_deep': 'YAML 嵌套层级过深，已降级为源码模式',
  'services.yaml_parse_original_failed': '解析原 YAML 失败',
  'services.yaml_doc_empty': 'YAML 文档为空',
  'services.yaml_path_not_found': '未找到 YAML 路径段 {seg}',
  'services.yaml_index_out_of_range': 'YAML 数组下标越界: {index}',
  'services.yaml_path_not_container': 'YAML 路径段 {seg} 不是容器节点',
  'services.yaml_parent_not_container': '目标父节点不是 YAML 对象或列表',
  'services.ini_no_entries': '未在文件中识别到 INI 配置项，已降级为源码模式',
  'services.ini_invalid_path': 'INI 修改路径格式非法: {path}',
  'services.ini_invalid_occurrence': 'INI 重复键序号非法: {path}',
  'services.env_no_entries': '未在文件中识别到 KEY=VALUE 配置项，已降级为源码模式',
  'services.env_invalid_path': 'ENV 修改路径格式非法: {path}',
};

export default services;
