// zh-CN text for backend error codes from internal/agentvault (Go: apperr.New / apperr.Wrap).
// Key = error code; value = translation using the same {param} placeholders as the Go message.
// English needs no entry: the frontend falls back to the Go message.
const agentvault: Record<string, string> = {
  'agentvault.approval_denied': '用户拒绝了本次 AI 授权请求',
  'agentvault.approval_revoked': '已撤销该主机的 AI 授权',
  'agentvault.approvals_reset': 'AI 授权已重置',
  'agentvault.approval_timeout': '等待 SSHPanel 弹窗授权超时',
  'agentvault.approval_canceled_locked': 'Vault 已锁定，授权请求已取消',
  'agentvault.sp_binary_missing': '未找到已编译的 sp 二进制文件（请先构建 bin/sp）',
  'agentvault.symlink_failed': '创建软链失败',
  'agentvault.path_update_failed': 'sp.exe 已复制到 {dir}，但未能加入 PATH，请手动添加',
};

export default agentvault;
