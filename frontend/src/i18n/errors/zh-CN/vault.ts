// zh-CN text for backend error codes from internal/vault (Go: apperr.New / apperr.Wrap).
// Key = error code; value = translation using the same {param} placeholders as the Go message.
// English needs no entry: the frontend falls back to the Go message.
const vault: Record<string, string> = {
  'vault.uninitialized': 'Vault 尚未初始化，请先创建主密码',
  'vault.locked': 'Vault 已锁定，请先输入主密码解锁',
  'vault.wrong_password': '主密码错误',
  'vault.already_initialized': 'Vault 已经初始化',
  'vault.password_too_short': '主密码长度至少为 4 位',
  'vault.too_many_attempts': '密码连续错误次数过多，请 {seconds} 秒后重试',
  'vault.new_password_too_short': '新主密码长度至少为 4 位',
  'vault.host_secret_missing': '未找到主机 {id} 的加密凭证',
  'vault.git_secret_missing': '未找到 Git 凭据 {id}',
  'vault.relay_secret_missing': '未找到中转服务器 {id} 的访问令牌',
  'vault.file_corrupted': '文件已损坏，或不是 SSHPanel 的 Vault 备份',
  'vault.backup_wrong_password': '主密码与此备份不匹配',
  'vault.ssh_key_missing': '这台主机使用的 SSH 密钥已从密钥库删除',
  'vault.key_passphrase_required': '私钥已加密，请输入口令',
  'vault.key_invalid': '无法读取私钥（格式错误或口令不正确）',
  'vault.ssh_key_not_found': '找不到这把 SSH 密钥',
  'vault.ssh_key_duplicate': '这把私钥已在密钥库中（{name}）',
  'vault.ssh_key_in_use': '仍有 {n} 台主机在使用这把密钥',
};

export default vault;
