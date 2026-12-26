// zh-CN text for backend error codes from internal/biometric.
const biometric: Record<string, string> = {
  'biometric.unsupported': '此设备不支持生物识别解锁',
  'biometric.canceled': '生物识别验证已取消或未通过',
  'biometric.not_enrolled': '尚未开启生物识别解锁',
  'biometric.keychain_failed': '钥匙串拒绝保存（OSStatus {code}）',
};

export default biometric;
