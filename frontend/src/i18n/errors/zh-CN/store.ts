// zh-CN text for backend error codes from internal/store (Go: apperr.New / apperr.Wrap).
// Key = error code; value = translation using the same {param} placeholders as the Go message.
// English needs no entry: the frontend falls back to the Go message.
const store: Record<string, string> = {
  'store.alias_invalid': '主机别名仅允许字母、数字、短横线与下划线（1-48 字符）',
  'store.alias_reserved': '别名 "local" 为内置本机保留',
  'store.relay_host_target_required': '中转主机必须选择 Relay 与目标节点',
  'store.jump_host_required': '跳板机模式必须指定跳板主机',
  'store.host_address_user_required': '主机地址与用户名不能为空',
  'store.alias_taken': '别名 "{alias}" 已被其他主机使用',
  'store.local_host_undeletable': '内置本机节点不可删除',
  'store.group_name_required': '分组名称不能为空',
  'store.group_name_too_long': '分组名称不能超过 {max} 个字符',
  'store.host_group_exists': '已存在名为「{name}」的主机分组',
  'store.host_group_not_found': '主机分组不存在',
  'store.local_host_no_group': '内置本机节点固定显示在顶部，不参与分组',
  'store.host_not_found': '主机不存在',
  'store.recent_kind_unknown': '未知的最近使用类型 "{kind}"',
  'store.recent_target_not_found': '主机或服务不存在',
  'store.workbench_title_host_required': '卡片标题与所属主机不能为空',
  'store.git_repo_host_path_required': '主机与仓库路径不能为空',
  'store.git_cred_name_required': '凭据名称不能为空',
  'store.db_conn_host_engine_required': '所属主机与数据库类型不能为空',
  'store.compose_host_path_required': '主机与 Compose 配置文件路径不能为空',
  'store.relay_name_endpoint_required': '中转服务器名称与地址不能为空',
};

export default store;
