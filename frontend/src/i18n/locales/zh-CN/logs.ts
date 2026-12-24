// Namespace "logs": every key starts with "logs.".
const logs = {
  'logs.stream.ended': '[流结束] {err}',

  'logs.toast.maxLinesClamped': '单次最多加载 {max} 行，已自动限制为 {max} 行',
  'logs.toast.loadFailed': '加载日志失败：{err}',
  'logs.toast.endBeforeStart': '结束行号不能小于起始行号',
  'logs.toast.rangeClamped': '单次最多加载 {max} 行，已自动调整为第 {start} ~ {end} 行',
  'logs.toast.rangeFailed': '按区间读取失败：{err}',
  'logs.toast.endOfFile': '已到达文件末尾（共 {total} 行）',
  'logs.toast.copiedShown': '已复制当前显示日志',
  'logs.toast.copiedAll': '已复制全部内容',

  'logs.entry.moreFields': '+{count} 字段',
  'logs.entry.copiedJson': '已复制该条 JSON',
  'logs.entry.copyJsonTip': '复制格式化 JSON',
  'logs.entry.copiedField': '已复制字段值',

  'logs.header.streaming': '实时追踪中 · {count} 行',
  'logs.header.streamEnded': '流已结束 · {count} 行',
  'logs.header.range': '第 {start} ~ {end} 行',
  'logs.header.rangeTotal': ' / 共 {total} 行',
  'logs.header.tail': '最新 {n} 行（已载 {count} 行）',
  'logs.header.autoScrollOn': '自动滚动: 开',
  'logs.header.autoScrollPaused': '自动滚动: 暂停',
  'logs.header.clear': '清屏',
  'logs.header.stopFollow': '停止追踪',
  'logs.header.jsonParsed': '已解析 {count} 条 JSON',

  'logs.range.tailMode': '最新 N 行',
  'logs.range.rangeMode': '行号区间',
  // Text before and after the line-count input: "最新 [120] 行（上限 1000）".
  'logs.range.tailPrefix': '最新',
  'logs.range.tailSuffix': '行（上限 {max}）',
  // Text around the start/end inputs: "第 [1] ~ [120] 行（单次 ≤ 1000）".
  'logs.range.rangePrefix': '第',
  'logs.range.rangeSuffix': '行（单次 ≤ {max}）',
  'logs.range.startPlaceholder': '起始行',
  'logs.range.endPlaceholder': '结束行',
  'logs.range.load': '读取区间',
  'logs.range.prev': '上一页',
  'logs.range.next': '下一页',

  'logs.view.copyShownTip': '复制当前内容',
  'logs.view.structured': '结构化',
  'logs.view.raw': '原始文本',
  'logs.view.searchPlaceholder': '在当前范围内搜索日志或 JSON 字段…',
  'logs.view.copyAllTip': '复制全部',
  'logs.level.all': '全部',

  'logs.body.waiting': '等待日志流输出…',
  'logs.body.noOutput': '（暂无日志输出）',
  'logs.body.noMatch': '没有匹配当前筛选条件的日志行',
} satisfies Record<string, string>;

export default logs;
