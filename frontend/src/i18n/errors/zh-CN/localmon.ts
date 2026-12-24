// zh-CN text for backend error codes from internal/localmon (Go: apperr.New / apperr.Wrap).
// Key = error code; value = translation using the same {param} placeholders as the Go message.
// English needs no entry: the frontend falls back to the Go message.
const localmon: Record<string, string> = {
  'localmon.kill_core_refused': '拒绝结束系统核心进程',
  'localmon.kill_self_refused': '不能结束 SSHPanel 自身进程',
  'localmon.kill_permission_denied': '权限不足，无法结束进程 PID {pid}（可能属于 root 或系统保护进程）',
  'localmon.process_gone': '进程 PID {pid} 已不存在',
  'localmon.process_not_found': '未找到进程 PID {pid}',
  'localmon.kill_failed': '结束进程 PID {pid} 失败',
};

export default localmon;
