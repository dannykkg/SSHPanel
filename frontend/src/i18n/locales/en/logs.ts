import type zh from '../zh-CN/logs';

const logs: Record<keyof typeof zh, string> = {
  'logs.stream.ended': '[Stream ended] {err}',

  'logs.toast.maxLinesClamped': 'Up to {max} {max|line|lines} per load; limited to {max}',
  'logs.toast.loadFailed': 'Failed to load logs: {err}',
  'logs.toast.endBeforeStart': 'End line cannot be less than start line',
  'logs.toast.rangeClamped': 'Up to {max} {max|line|lines} per load; adjusted to lines {start} ~ {end}',
  'logs.toast.rangeFailed': 'Failed to load line range: {err}',
  'logs.toast.endOfFile': 'Reached the end of the file ({total} {total|line|lines})',
  'logs.toast.copiedShown': 'Copied the displayed log',
  'logs.toast.copiedAll': 'Copied all content',

  'logs.entry.moreFields': '+{count} {count|field|fields}',
  'logs.entry.copiedJson': 'Copied this JSON entry',
  'logs.entry.copyJsonTip': 'Copy formatted JSON',
  'logs.entry.copiedField': 'Copied field value',

  'logs.header.streaming': 'Following · {count} {count|line|lines}',
  'logs.header.streamEnded': 'Stream ended · {count} {count|line|lines}',
  'logs.header.range': 'Lines {start} ~ {end}',
  'logs.header.rangeTotal': ' / {total} total',
  'logs.header.tail': 'Last {n} {n|line|lines} ({count} loaded)',
  'logs.header.autoScrollOn': 'Auto-scroll: on',
  'logs.header.autoScrollPaused': 'Auto-scroll: paused',
  'logs.header.clear': 'Clear',
  'logs.header.stopFollow': 'Stop following',
  'logs.header.jsonParsed': '{count} JSON {count|entry|entries} parsed',

  'logs.range.tailMode': 'Last N lines',
  'logs.range.rangeMode': 'Line range',
  'logs.range.tailPrefix': 'Last',
  'logs.range.tailSuffix': 'lines (max {max})',
  'logs.range.rangePrefix': 'Lines',
  'logs.range.rangeSuffix': '(up to {max} per load)',
  'logs.range.startPlaceholder': 'Start line',
  'logs.range.endPlaceholder': 'End line',
  'logs.range.load': 'Load range',
  'logs.range.prev': 'Previous',
  'logs.range.next': 'Next',

  'logs.view.copyShownTip': 'Copy current content',
  'logs.view.structured': 'Structured',
  'logs.view.raw': 'Raw text',
  'logs.view.searchPlaceholder': 'Search logs or JSON fields in the current range…',
  'logs.view.copyAllTip': 'Copy all',
  'logs.level.all': 'All',

  'logs.body.waiting': 'Waiting for log output…',
  'logs.body.noOutput': '(No log output yet)',
  'logs.body.noMatch': 'No log lines match the current filter',
};

export default logs;
