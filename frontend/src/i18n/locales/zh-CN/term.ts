// Namespace "term": every key starts with "term.".
const term = {
  'term.closeTab': '关闭标签（结束会话）',
  'term.newTab': '新建终端标签',
  'term.hideTip': '收起（会话保持在后台）',
  'term.reconnect': '重新连接',
  'term.search': '搜索',
  'term.searchPh': '在终端输出中搜索',
  'term.prev': '上一个 (Shift+Enter)',
  'term.next': '下一个 (Enter)',
  'term.localUnsupported': '本机终端目前仅支持 macOS',
} satisfies Record<string, string>;

export default term;
