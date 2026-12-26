import type zh from '../zh-CN/term';

const term: Record<keyof typeof zh, string> = {
  'term.closeTab': 'Close tab (ends the session)',
  'term.newTab': 'New terminal tab',
  'term.hideTip': 'Hide (sessions keep running)',
  'term.reconnect': 'Reconnect',
  'term.search': 'Search',
  'term.searchPh': 'Search terminal output',
  'term.prev': 'Previous (Shift+Enter)',
  'term.next': 'Next (Enter)',
  'term.localUnsupported': 'The local terminal is only available on macOS for now',
};

export default term;
