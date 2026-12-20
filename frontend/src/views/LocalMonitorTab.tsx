import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { api } from '../api/backend';
import type { LocalMonitorSnapshot, LocalProcessInfo } from '../types';
import type { ConfirmActionSpec } from '../components/ConfirmActionModal';
import { Icon } from '../components/Icons';

interface Props {
  onLiveSnapshot?: (snap: LocalMonitorSnapshot) => void;
  onRequestConfirm: (spec: ConfirmActionSpec) => void;
  onToast: (msg: string) => void;
}

interface HistoryPoint {
  cpuTotal: number;
  cpuSys: number;
  memPct: number;
  netRx: number;
  netTx: number;
  diskR: number;
  diskW: number;
}

const MAX_HISTORY = 60;

function formatBytes(bytes: number, decimals = 1): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  const d = idx === 0 ? 0 : decimals;
  return `${val.toFixed(d)} ${units[idx]}`;
}

function formatRate(bytesPerSec: number): string {
  if (!Number.isFinite(bytesPerSec) || bytesPerSec < 1) return '0 B/s';
  return `${formatBytes(bytesPerSec, bytesPerSec >= 1024 * 1024 ? 1 : 0)}/s`;
}

function formatUptime(sec: number): string {
  if (!sec || sec <= 0) return '—';
  const days = Math.floor(sec / 86400);
  const hours = Math.floor((sec % 86400) / 3600);
  const mins = Math.floor((sec % 3600) / 60);
  if (days > 0) return `${days}天 ${hours}小时`;
  if (hours > 0) return `${hours}小时 ${mins}分`;
  return `${mins}分钟`;
}

function formatMinutes(min: number): string {
  if (min < 0) return '计算中';
  const h = Math.floor(min / 60);
  const m = min % 60;
  if (h > 0) return `${h}h ${m}m`;
  return `${m}m`;
}

function pressureMeta(level: string): { label: string; cls: string } {
  switch (level) {
    case 'critical':
      return { label: '压力紧张', cls: 'pill-err' };
    case 'warn':
      return { label: '压力偏高', cls: 'pill-warn' };
    default:
      return { label: '压力正常', cls: 'pill-ok' };
  }
}

function thermalMeta(state: string): { label: string; cls: string } {
  switch (state) {
    case 'critical':
      return { label: '过热降频', cls: 'pill-err' };
    case 'serious':
      return { label: '温度偏高', cls: 'pill-warn' };
    case 'fair':
      return { label: '轻微温热', cls: 'pill-warn' };
    default:
      return { label: '散热正常', cls: 'pill-ok' };
  }
}

function tempColor(c: number): string {
  if (c >= 82) return 'var(--err)';
  if (c >= 65) return 'var(--warn)';
  return 'var(--ok)';
}

const CAT_META: Record<string, { label: string; color: string }> = {
  db: { label: '数据库', color: '#38bdf8' },
  container: { label: '容器', color: '#0ea5e9' },
  runtime: { label: '运行时', color: '#a855f7' },
  web: { label: 'Web', color: '#10b981' },
  app: { label: '应用', color: '#94a3b8' },
};

const DualAreaChart: React.FC<{
  seriesA: number[];
  seriesB?: number[];
  colorA: string;
  colorB?: string;
  maxFixed?: number;
  height?: number;
  unitLabel?: (maxVal: number) => string;
  gradId: string;
}> = ({ seriesA, seriesB, colorA, colorB, maxFixed, height = 74, unitLabel, gradId }) => {
  const count = Math.max(seriesA.length, 2);
  const rawMax = Math.max(
    ...seriesA,
    ...(seriesB || [0]),
    maxFixed ? 0 : 1024,
  );
  const maxVal = maxFixed ?? Math.max(rawMax * 1.15, 1);

  const toPoints = (arr: number[]) => {
    const padded = arr.length >= 2 ? arr : [arr[0] || 0, arr[0] || 0];
    return padded
      .map((v, i) => {
        const x = (i / Math.max(1, padded.length - 1)) * 200;
        const clamped = Math.max(0, Math.min(maxVal, v));
        const y = 56 - (clamped / maxVal) * 50;
        return `${x.toFixed(1)},${y.toFixed(1)}`;
      })
      .join(' ');
  };

  const ptsA = toPoints(seriesA);
  const ptsB = seriesB ? toPoints(seriesB) : '';

  return (
    <div className="relative w-full" style={{ height }}>
      <svg viewBox="0 0 200 60" preserveAspectRatio="none" className="w-full h-full overflow-visible">
        <defs>
          <linearGradient id={`${gradId}-a`} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0%" stopColor={colorA} stopOpacity="0.28" />
            <stop offset="100%" stopColor={colorA} stopOpacity="0.01" />
          </linearGradient>
          {colorB && (
            <linearGradient id={`${gradId}-b`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={colorB} stopOpacity="0.22" />
              <stop offset="100%" stopColor={colorB} stopOpacity="0.01" />
            </linearGradient>
          )}
        </defs>
        <line x1="0" y1="6" x2="200" y2="6" stroke="var(--line)" strokeDasharray="2 3" vectorEffect="non-scaling-stroke" />
        <line x1="0" y1="31" x2="200" y2="31" stroke="var(--line)" strokeDasharray="2 3" vectorEffect="non-scaling-stroke" />
        <line x1="0" y1="56" x2="200" y2="56" stroke="var(--line)" vectorEffect="non-scaling-stroke" />
        {count >= 1 && (
          <>
            <polygon points={`0,56 ${ptsA} 200,56`} fill={`url(#${gradId}-a)`} />
            <polyline
              points={ptsA}
              fill="none"
              stroke={colorA}
              strokeWidth="1.7"
              vectorEffect="non-scaling-stroke"
              strokeLinejoin="round"
            />
          </>
        )}
        {seriesB && colorB && (
          <>
            <polygon points={`0,56 ${ptsB} 200,56`} fill={`url(#${gradId}-b)`} />
            <polyline
              points={ptsB}
              fill="none"
              stroke={colorB}
              strokeWidth="1.5"
              vectorEffect="non-scaling-stroke"
              strokeLinejoin="round"
            />
          </>
        )}
      </svg>
      {unitLabel && (
        <span className="absolute top-0 right-1 text-[10px] mono text-[var(--mut)] bg-[var(--card)]/80 px-1 rounded">
          {unitLabel(maxVal)}
        </span>
      )}
    </div>
  );
};

export const LocalMonitorTab: React.FC<Props> = ({
  onLiveSnapshot,
  onRequestConfirm,
  onToast,
}) => {
  const [snap, setSnap] = useState<LocalMonitorSnapshot | null>(null);
  const [history, setHistory] = useState<HistoryPoint[]>([]);
  const [intervalMs, setIntervalMs] = useState<number>(2000);
  const [paused, setPaused] = useState<boolean>(false);
  const [loading, setLoading] = useState<boolean>(true);
  const [errMsg, setErrMsg] = useState<string>('');

  // Process table filters
  const [procSort, setProcSort] = useState<'cpu' | 'mem'>('cpu');
  const [procCat, setProcCat] = useState<string>('all');
  const [procQuery, setProcQuery] = useState<string>('');
  const [killingPid, setKillingPid] = useState<number>(0);

  const inFlightRef = useRef(false);
  const onLiveRef = useRef(onLiveSnapshot);
  onLiveRef.current = onLiveSnapshot;

  const fetchSample = useCallback(async (isInitial = false) => {
    if (inFlightRef.current) return;
    inFlightRef.current = true;
    if (isInitial) setLoading(true);
    try {
      const res = await api.getLocalMonitorSnapshot(true);
      setSnap(res);
      setErrMsg('');
      setHistory((prev) => [
        ...prev.slice(-(MAX_HISTORY - 1)),
        {
          cpuTotal: res.cpu.totalPct,
          cpuSys: res.cpu.systemPct,
          memPct: res.memory.usedPct,
          netRx: res.network.rxBytesSec,
          netTx: res.network.txBytesSec,
          diskR: res.disk.readBytesSec,
          diskW: res.disk.writeBytesSec,
        },
      ]);
      onLiveRef.current?.(res);
    } catch (err: any) {
      setErrMsg(err?.message || String(err));
    } finally {
      inFlightRef.current = false;
      if (isInitial) setLoading(false);
    }
  }, []);

  useEffect(() => {
    fetchSample(true);
  }, [fetchSample]);

  useEffect(() => {
    if (paused) return;
    const timer = window.setInterval(() => {
      fetchSample(false);
    }, intervalMs);
    return () => window.clearInterval(timer);
  }, [paused, intervalMs, fetchSample]);

  const filteredProcs = useMemo(() => {
    const list = snap?.processes || [];
    const q = procQuery.trim().toLowerCase();
    return list
      .filter((p) => {
        if (procCat !== 'all' && p.category !== procCat) return false;
        if (!q) return true;
        return (
          p.name.toLowerCase().includes(q) ||
          p.command.toLowerCase().includes(q) ||
          String(p.pid).includes(q)
        );
      })
      .sort((a, b) => {
        if (procSort === 'mem') {
          if (b.memBytes !== a.memBytes) return b.memBytes - a.memBytes;
          return b.cpuPct - a.cpuPct;
        }
        if (b.cpuPct !== a.cpuPct) return b.cpuPct - a.cpuPct;
        return b.memBytes - a.memBytes;
      });
  }, [snap?.processes, procSort, procCat, procQuery]);

  const handleKillProcess = (proc: LocalProcessInfo, force: boolean) => {
    onRequestConfirm({
      title: force ? `强制结束进程 ${proc.name}` : `优雅终止进程 ${proc.name}`,
      description: force
        ? `即将向 PID ${proc.pid} 发送 SIGKILL（立即强制退出，未保存数据可能丢失）。`
        : `即将向 PID ${proc.pid} 发送 SIGTERM 请求正常退出。`,
      risk: force ? 'danger' : 'warning',
      hostLabel: '本机',
      targetLabel: `${proc.name} (PID ${proc.pid})`,
      commandPreview: proc.command,
      confirmLabel: force ? '强制结束 (SIGKILL)' : '终止进程 (SIGTERM)',
      onConfirm: async () => {
        setKillingPid(proc.pid);
        try {
          await api.killLocalProcess(proc.pid, force);
          onToast(`已向 ${proc.name} (PID ${proc.pid}) 发送 ${force ? 'SIGKILL' : 'SIGTERM'}`);
          window.setTimeout(() => fetchSample(false), 350);
        } catch (err: any) {
          onToast(`结束进程失败：${err?.message || err}`);
        } finally {
          setKillingPid(0);
        }
      },
    });
  };

  if (loading && !snap) {
    return (
      <div className="panel p-10 text-center text-[13px] text-[var(--mut)]">
        正在采集本机实时性能指标...
      </div>
    );
  }

  if (errMsg && !snap) {
    return (
      <div className="panel p-6 space-y-3">
        <div className="px-4 py-3 rounded-xl bn-err text-[13px] flex items-center gap-2">
          <Icon name="alert" className="w-4 h-4" />
          <span>读取本机监控数据失败：{errMsg}</span>
        </div>
        <button className="btn btn-secondary btn-sm" onClick={() => fetchSample(true)}>
          重试
        </button>
      </div>
    );
  }

  if (!snap) return null;

  const { system, cpu, memory, gpu, network, disk, battery, thermal } = snap;
  const cores = cpu?.cores || [];
  const interfaces = network?.interfaces || [];
  const volumes = disk?.volumes || [];
  const isWinLocal = (system?.osName || '').toLowerCase().includes('windows');
  const pMeta = pressureMeta(memory?.pressureLevel || 'normal');
  const tMeta = thermalMeta(thermal?.pressureState || 'nominal');

  const memTot = Math.max(memory.totalBytes, 1);
  const appPct = (memory.appBytes * 100) / memTot;
  const wiredPct = (memory.wiredBytes * 100) / memTot;
  const compPct = (memory.compressedBytes * 100) / memTot;
  const cachedPct = (memory.cachedBytes * 100) / memTot;
  const swapPct =
    memory.swapTotalBytes > 0
      ? Math.min(100, (memory.swapUsedBytes * 100) / memory.swapTotalBytes)
      : 0;

  const tempChips: { label: string; val: number }[] = [];
  if (thermal.cpuTempC > 0) tempChips.push({ label: 'CPU', val: thermal.cpuTempC });
  if (thermal.gpuTempC > 0) tempChips.push({ label: 'GPU', val: thermal.gpuTempC });
  if (thermal.socTempC > 0 && Math.abs(thermal.socTempC - thermal.cpuTempC) > 0.5) {
    tempChips.push({ label: 'SoC', val: thermal.socTempC });
  }
  if (thermal.ssdTempC > 0) tempChips.push({ label: 'SSD', val: thermal.ssdTempC });

  const hasHardwareCards = gpu.available || battery.present || thermal.available || true;
  const hwCardCount = (gpu.available ? 1 : 0) + 1 + (battery.present ? 1 : 0);

  return (
    <div className="space-y-4">
      {/* Top Toolbar & System Meta Strip */}
      <div className="panel px-4 py-3 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px]">
          <span className="inline-flex items-center gap-1.5 font-medium text-[var(--txt)]">
            <Icon name="cpu" className="w-3.5 h-3.5 text-[var(--acc)]" />
            {system.chipModel || system.osName || '本机'}
          </span>
          <span className="text-[var(--mut)]">
            {system.perfCores > 0 && system.effCores > 0
              ? `${system.perfCores}P + ${system.effCores}E (${system.logicalCores}核)`
              : `${system.logicalCores} 逻辑核心`}
          </span>
          {(!isWinLocal || system.load1 > 0 || system.load5 > 0 || system.load15 > 0) && (
            <>
              <span className="opacity-30">·</span>
              <span className="text-[var(--mut)]">
                负载 <span className="mono text-[var(--txt)]">{system.load1.toFixed(1)}</span> /{' '}
                <span className="mono">{system.load5.toFixed(1)}</span> /{' '}
                <span className="mono">{system.load15.toFixed(1)}</span>
              </span>
            </>
          )}
          <span className="opacity-30">·</span>
          <span className="text-[var(--mut)]">
            已运行 <span className="text-[var(--txt)]">{formatUptime(system.uptimeSeconds)}</span>
          </span>
          {system.processCount > 0 && (
            <>
              <span className="opacity-30">·</span>
              <span className="text-[var(--mut)]">
                <span className="mono text-[var(--txt)]">{system.processCount}</span> 进程
              </span>
            </>
          )}
        </div>

        <div className="flex items-center gap-2">
          <div className="inline-flex items-center rounded-[9px] bg-[var(--s2)] border hair p-0.5 text-[12px]">
            {[1000, 2000, 5000].map((ms) => (
              <button
                key={ms}
                onClick={() => setIntervalMs(ms)}
                className={`px-2 py-0.5 rounded-[7px] transition cursor-pointer ${
                  intervalMs === ms
                    ? 'bg-[var(--card)] text-[var(--txt)] shadow-xs font-medium'
                    : 'text-[var(--mut)] hover:text-[var(--txt)]'
                }`}
              >
                {ms / 1000}s
              </button>
            ))}
          </div>
          <button
            onClick={() => setPaused((p) => !p)}
            className={`btn btn-sm ${paused ? 'btn-primary' : 'btn-secondary'}`}
            title={paused ? '继续实时采样' : '暂停采样'}
          >
            <Icon name={paused ? 'play' : 'pause'} className="w-3.5 h-3.5" />
            <span>{paused ? '继续' : '暂停'}</span>
          </button>
          <button
            onClick={() => fetchSample(false)}
            className="btn btn-secondary btn-sm btn-icon"
            title="立即刷新"
          >
            <Icon name="refresh" className="w-3.5 h-3.5" />
          </button>
        </div>
      </div>

      {/* Row 1: CPU & Memory */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        {/* CPU Card */}
        <section className="panel p-4 space-y-4">
          <div className="flex items-start justify-between gap-3">
            <div>
              <div className="text-[12px] text-[var(--mut)] flex items-center gap-1.5">
                <Icon name="cpu" className="w-3.5 h-3.5 text-[var(--acc)]" />
                <span>CPU 实时占用</span>
              </div>
              <div className="mt-1 flex items-baseline gap-2.5">
                <span className="text-[24px] font-semibold tracking-tight num">
                  {cpu.totalPct.toFixed(1)}%
                </span>
                <div className="flex items-center gap-2 text-[12px] text-[var(--mut)] num">
                  <span>
                    <i className="inline-block w-2 h-2 rounded-full mr-1" style={{ background: '#7c6cff' }} />
                    用户 {cpu.userPct.toFixed(1)}%
                  </span>
                  <span>
                    <i className="inline-block w-2 h-2 rounded-full mr-1" style={{ background: '#f59e0b' }} />
                    系统 {cpu.systemPct.toFixed(1)}%
                  </span>
                  <span className="hidden sm:inline">空闲 {cpu.idlePct.toFixed(1)}%</span>
                </div>
              </div>
            </div>
            <span className="pill text-[11.5px] mono">
              {paused ? '已暂停' : `实时 ${intervalMs / 1000}s`}
            </span>
          </div>

          <DualAreaChart
            seriesA={history.map((h) => h.cpuTotal)}
            seriesB={history.map((h) => h.cpuSys)}
            colorA="#7c6cff"
            colorB="#f59e0b"
            maxFixed={100}
            height={78}
            unitLabel={() => '100%'}
            gradId="cpuChart"
          />

          {/* Per-core grid */}
          {cores.length > 0 && (
            <div className="space-y-2 pt-1 border-t hair">
              <div className="flex items-center justify-between text-[11.5px] text-[var(--mut)]">
                <span>分核心负载</span>
                {system.perfCores > 0 && system.effCores > 0 && (
                  <span className="flex items-center gap-2.5">
                    <span>
                      <i className="inline-block w-2 h-2 rounded-xs mr-1" style={{ background: '#38bdf8' }} />
                      E 能效核
                    </span>
                    <span>
                      <i className="inline-block w-2 h-2 rounded-xs mr-1" style={{ background: '#7c6cff' }} />
                      P 性能核
                    </span>
                  </span>
                )}
              </div>
              <div
                className="grid gap-1.5"
                style={{
                  gridTemplateColumns: `repeat(${Math.min(cores.length, 8)}, minmax(0, 1fr))`,
                }}
              >
                {cores.map((core) => {
                  const barColor =
                    core.total >= 85
                      ? 'var(--err)'
                      : core.kind === 'E'
                        ? '#38bdf8'
                        : '#7c6cff';
                  return (
                    <div
                      key={core.index}
                      className="rounded-lg bg-[var(--s1)] border hair px-2 py-1.5 flex flex-col gap-1"
                      title={`Core ${core.index} (${core.kind}) · 总计 ${core.total}% · 用户 ${core.user}% · 系统 ${core.system}%`}
                    >
                      <div className="flex items-center justify-between text-[10.5px] mono">
                        <span className="text-[var(--mut)]">
                          {core.kind}
                          {core.index}
                        </span>
                        <span className="num font-medium">{Math.round(core.total)}%</span>
                      </div>
                      <div className="h-1.5 w-full rounded-full bg-[var(--s3)] overflow-hidden">
                        <div
                          className="h-full rounded-full transition-all duration-300"
                          style={{
                            width: `${Math.min(100, Math.max(2, core.total))}%`,
                            background: barColor,
                          }}
                        />
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>
          )}
        </section>

        {/* Memory Card */}
        <section className="panel p-4 flex flex-col justify-between gap-4">
          <div className="space-y-4">
            <div className="flex items-start justify-between gap-3">
              <div>
                <div className="text-[12px] text-[var(--mut)] flex items-center gap-1.5">
                  <Icon name="layers" className="w-3.5 h-3.5 text-[#38bdf8]" />
                  <span>内存构成与压力</span>
                </div>
                <div className="mt-1 flex items-baseline gap-2.5">
                  <span className="text-[24px] font-semibold tracking-tight num">
                    {memory.usedPct.toFixed(1)}%
                  </span>
                  <span className="text-[12.5px] text-[var(--mut)] num">
                    {formatBytes(memory.usedBytes)} / {formatBytes(memory.totalBytes)}
                  </span>
                </div>
              </div>
              <span className={`pill ${pMeta.cls}`}>
                <span
                  className={`dot dot-still ${
                    memory.pressureLevel === 'critical'
                      ? 'dot-err'
                      : memory.pressureLevel === 'warn'
                        ? 'dot-warn'
                        : 'dot-ok'
                  }`}
                />
                {pMeta.label}
              </span>
            </div>

            {/* Segmented Memory Composition Bar */}
            <div className="space-y-2.5">
              <div className="h-3.5 w-full rounded-full bg-[var(--s2)] overflow-hidden flex border hair">
                <div
                  style={{ width: `${appPct}%`, background: '#7c6cff' }}
                  title={`App 内存: ${formatBytes(memory.appBytes)}`}
                  className="h-full transition-all duration-300"
                />
                <div
                  style={{ width: `${wiredPct}%`, background: '#f59e0b' }}
                  title={`联动内存 (Wired): ${formatBytes(memory.wiredBytes)}`}
                  className="h-full transition-all duration-300"
                />
                <div
                  style={{ width: `${compPct}%`, background: '#ec4899' }}
                  title={`已压缩: ${formatBytes(memory.compressedBytes)}`}
                  className="h-full transition-all duration-300"
                />
                <div
                  style={{ width: `${cachedPct}%`, background: '#38bdf8', opacity: 0.65 }}
                  title={`文件缓存 (可回收): ${formatBytes(memory.cachedBytes)}`}
                  className="h-full transition-all duration-300"
                />
              </div>

              <div className="grid grid-cols-2 sm:grid-cols-4 gap-2">
                {[
                  ['App 内存', formatBytes(memory.appBytes), '#7c6cff'],
                  [isWinLocal ? '内核非分页' : '联动 Wired', formatBytes(memory.wiredBytes), '#f59e0b'],
                  [isWinLocal ? '内核分页池' : '已压缩', formatBytes(memory.compressedBytes), '#ec4899'],
                  ['文件缓存', formatBytes(memory.cachedBytes), '#38bdf8'],
                ].map(([label, val, color]) => (
                  <div key={label} className="rounded-lg bg-[var(--s1)] border hair px-2.5 py-2">
                    <div className="text-[11px] text-[var(--mut)] flex items-center gap-1.5">
                      <i className="w-2 h-2 rounded-full shrink-0" style={{ background: color }} />
                      <span className="truncate">{label}</span>
                    </div>
                    <div className="mt-1 text-[13.5px] font-semibold mono num">{val}</div>
                  </div>
                ))}
              </div>
            </div>
          </div>

          {/* Swap & Paging */}
          <div className="pt-3 border-t hair space-y-2">
            <div className="flex items-center justify-between text-[12px]">
              <span className="text-[var(--mut)]">Swap 交换区</span>
              <span className="mono num">
                {formatBytes(memory.swapUsedBytes)} / {formatBytes(memory.swapTotalBytes)}
                {memory.swapTotalBytes > 0 && (
                  <span className="text-[var(--mut)] ml-1.5">({swapPct.toFixed(0)}%)</span>
                )}
              </span>
            </div>
            <div className="h-1.5 w-full rounded-full bg-[var(--s2)] overflow-hidden">
              <div
                className="h-full rounded-full transition-all duration-300"
                style={{
                  width: `${swapPct}%`,
                  background: swapPct >= 80 ? 'var(--warn)' : '#38bdf8',
                }}
              />
            </div>
            <div className="flex items-center justify-between text-[11.5px] text-[var(--mut)] num">
              <span>可用空闲：{formatBytes(memory.freeBytes)}</span>
              <span>
                Page-in <span className="mono text-[var(--txt)]">{memory.pageInsPerSec.toFixed(0)}/s</span>
                <span className="mx-1.5 opacity-40">·</span>
                Page-out <span className="mono text-[var(--txt)]">{memory.pageOutsPerSec.toFixed(0)}/s</span>
              </span>
            </div>
          </div>
        </section>
      </div>

      {/* Row 2: Network & Disk I/O */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        {/* Network Panel */}
        <section className="panel p-4 space-y-3.5">
          <div className="flex items-start justify-between gap-3">
            <div>
              <div className="text-[12px] text-[var(--mut)] flex items-center gap-1.5">
                <Icon name="wifi" className="w-3.5 h-3.5 text-[#38bdf8]" />
                <span>网络实时吞吐</span>
              </div>
              <div className="mt-1 flex flex-wrap items-baseline gap-x-4 gap-y-1">
                <span className="text-[18px] font-semibold mono num" style={{ color: '#38bdf8' }}>
                  ↓ {formatRate(network.rxBytesSec)}
                </span>
                <span className="text-[18px] font-semibold mono num" style={{ color: '#a855f7' }}>
                  ↑ {formatRate(network.txBytesSec)}
                </span>
              </div>
            </div>
            <div className="text-right text-[11.5px] text-[var(--mut)] mono num">
              <div>累计 ↓ {formatBytes(network.totalRx)}</div>
              <div>累计 ↑ {formatBytes(network.totalTx)}</div>
            </div>
          </div>

          <DualAreaChart
            seriesA={history.map((h) => h.netRx)}
            seriesB={history.map((h) => h.netTx)}
            colorA="#38bdf8"
            colorB="#a855f7"
            height={72}
            unitLabel={(m) => formatRate(m)}
            gradId="netChart"
          />

          {interfaces.length > 0 && (
            <div className="pt-2 border-t hair space-y-1 max-h-[140px] overflow-y-auto scroll">
              {interfaces.map((iface) => (
                <div
                  key={iface.name}
                  className="flex items-center justify-between gap-2 text-[12px] py-1 px-2 rounded-lg hover:bg-[var(--s1)]"
                >
                  <div className="flex items-center gap-2 min-w-0">
                    <span
                      className={`dot dot-still ${iface.up ? 'dot-ok' : 'dot-off'}`}
                    />
                    <span className="mono font-medium">{iface.name}</span>
                    <span className="text-[10.5px] px-1.5 py-0.2 rounded bg-[var(--s2)] text-[var(--mut)]">
                      {iface.kind === 'tun' ? 'TUN' : '物理'}
                    </span>
                    {iface.ipv4 && (
                      <span className="mono text-[11.5px] text-[var(--mut)] truncate">
                        {iface.ipv4}
                      </span>
                    )}
                  </div>
                  <div className="flex items-center gap-3 mono text-[11.5px] num shrink-0">
                    <span style={{ color: '#38bdf8' }}>↓ {formatRate(iface.rxBytesSec)}</span>
                    <span style={{ color: '#a855f7' }}>↑ {formatRate(iface.txBytesSec)}</span>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>

        {/* Disk I/O & Volumes Panel */}
        <section className="panel p-4 space-y-3.5">
          <div className="flex items-start justify-between gap-3">
            <div>
              <div className="text-[12px] text-[var(--mut)] flex items-center gap-1.5">
                <Icon name="hardDrive" className="w-3.5 h-3.5 text-[#10b981]" />
                <span>磁盘 I/O 与存储卷</span>
              </div>
              <div className="mt-1 flex flex-wrap items-baseline gap-x-4 gap-y-1">
                <span className="text-[18px] font-semibold mono num" style={{ color: '#10b981' }}>
                  读 {formatRate(disk.readBytesSec)}
                </span>
                <span className="text-[18px] font-semibold mono num" style={{ color: '#f59e0b' }}>
                  写 {formatRate(disk.writeBytesSec)}
                </span>
              </div>
            </div>
            <div className="text-right text-[11.5px] text-[var(--mut)] mono num">
              <div>读 IOPS {disk.readOpsSec.toFixed(0)}/s</div>
              <div>写 IOPS {disk.writeOpsSec.toFixed(0)}/s</div>
            </div>
          </div>

          <DualAreaChart
            seriesA={history.map((h) => h.diskR)}
            seriesB={history.map((h) => h.diskW)}
            colorA="#10b981"
            colorB="#f59e0b"
            height={72}
            unitLabel={(m) => formatRate(m)}
            gradId="diskChart"
          />

          {volumes.length > 0 && (
            <div className="pt-2 border-t hair space-y-2 max-h-[140px] overflow-y-auto scroll">
              {volumes.map((v) => (
                <div key={v.mountPoint} className="space-y-1">
                  <div className="flex items-center justify-between gap-2 text-[12px]">
                    <div className="flex items-center gap-2 min-w-0">
                      <span className="font-medium truncate">{v.name}</span>
                      <span className="text-[10.5px] uppercase px-1.5 py-0.2 rounded bg-[var(--s2)] text-[var(--mut)]">
                        {v.fsType}
                      </span>
                    </div>
                    <span className="mono text-[11.5px] text-[var(--mut)] num shrink-0">
                      {formatBytes(v.usedBytes)} / {formatBytes(v.totalBytes)} · 剩{' '}
                      <span className="text-[var(--txt)]">{formatBytes(v.availBytes)}</span>
                    </span>
                  </div>
                  <div className="h-1.5 w-full rounded-full bg-[var(--s2)] overflow-hidden">
                    <div
                      className="h-full rounded-full"
                      style={{
                        width: `${Math.min(100, v.usedPct)}%`,
                        background:
                          v.usedPct >= 90
                            ? 'var(--err)'
                            : v.usedPct >= 75
                              ? 'var(--warn)'
                              : '#10b981',
                      }}
                    />
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      </div>

      {/* Row 3: Hardware Cards (GPU / Thermal / Battery) */}
      {hasHardwareCards && (
        <div
          className={`grid grid-cols-1 gap-4 ${
            hwCardCount === 3
              ? 'md:grid-cols-3'
              : hwCardCount === 2
                ? 'md:grid-cols-2'
                : 'md:grid-cols-1'
          }`}
        >
          {gpu.available && (
            <section className="panel p-4 space-y-3">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="text-[12px] text-[var(--mut)] flex items-center gap-1.5">
                    <Icon name="zap" className="w-3.5 h-3.5 text-[#a855f7]" />
                    <span>GPU 图形处理器</span>
                  </div>
                  <div className="mt-1 flex items-baseline gap-2">
                    <span className="text-[22px] font-semibold num">
                      {gpu.deviceUtilPct.toFixed(0)}%
                    </span>
                    <span className="text-[12px] text-[var(--mut)] truncate">{gpu.name}</span>
                  </div>
                </div>
              </div>
              <div className="bar">
                <i style={{ width: `${Math.min(100, gpu.deviceUtilPct)}%` }} />
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2 text-[11.5px] text-[var(--mut)] mono num">
                {gpu.rendererUtilPct > 0 || gpu.tilerUtilPct > 0 ? (
                  <span>
                    Renderer {gpu.rendererUtilPct.toFixed(0)}% · Tiler {gpu.tilerUtilPct.toFixed(0)}%
                  </span>
                ) : (
                  <span>算力占用 {gpu.deviceUtilPct.toFixed(0)}%</span>
                )}
                {gpu.inUseMemBytes > 0 && (
                  <span>
                    显存 {formatBytes(gpu.inUseMemBytes)}
                    {gpu.allocMemBytes > 0 ? ` / ${formatBytes(gpu.allocMemBytes)}` : ''}
                  </span>
                )}
              </div>
            </section>
          )}

          {/* Thermal & Temperature */}
          <section className="panel p-4 space-y-3">
            <div className="flex items-start justify-between gap-2">
              <div className="text-[12px] text-[var(--mut)] flex items-center gap-1.5">
                <Icon name="thermometer" className="w-3.5 h-3.5 text-[#f59e0b]" />
                <span>温度与热压力</span>
              </div>
              <span className={`pill ${tMeta.cls}`}>{tMeta.label}</span>
            </div>
            {tempChips.length > 0 ? (
              <div className="grid grid-cols-2 sm:grid-cols-3 gap-2">
                {tempChips.map((chip) => (
                  <div key={chip.label} className="rounded-lg bg-[var(--s1)] border hair px-2.5 py-2">
                    <div className="text-[11px] text-[var(--mut)]">{chip.label}</div>
                    <div
                      className="mt-0.5 text-[16px] font-semibold mono num"
                      style={{ color: tempColor(chip.val) }}
                    >
                      {chip.val.toFixed(1)}°C
                    </div>
                  </div>
                ))}
              </div>
            ) : (
              <div className="text-[12.5px] text-[var(--mut)] py-2">
                当前机型未暴露免权限温度传感器，仅显示系统热压力状态。
              </div>
            )}
          </section>

          {/* Battery (Laptops only) */}
          {battery.present && (
            <section className="panel p-4 space-y-3">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="text-[12px] text-[var(--mut)] flex items-center gap-1.5">
                    <Icon name="battery" className="w-3.5 h-3.5 text-[#10b981]" />
                    <span>电池与电源</span>
                  </div>
                  <div className="mt-1 flex items-baseline gap-2">
                    <span className="text-[22px] font-semibold num">{battery.percent}%</span>
                    <span className="text-[12px] text-[var(--mut)]">
                      {battery.isCharging
                        ? '充电中'
                        : battery.externalPower
                          ? '已接电源'
                          : `预计剩余 ${formatMinutes(battery.timeRemainMin)}`}
                    </span>
                  </div>
                </div>
                {battery.powerWatts !== 0 && (
                  <span className="pill mono text-[11.5px]">
                    {battery.powerWatts > 0 ? '+' : ''}
                    {battery.powerWatts.toFixed(1)} W
                  </span>
                )}
              </div>
              <div className="bar">
                <i style={{ width: `${Math.min(100, battery.percent)}%` }} />
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2 text-[11.5px] text-[var(--mut)] mono num">
                <span>健康度 {battery.healthPct > 0 ? `${battery.healthPct}%` : '—'}</span>
                <span>循环 {battery.cycleCount} 次</span>
                {battery.temperatureC > 0 && <span>{battery.temperatureC.toFixed(1)}°C</span>}
              </div>
            </section>
          )}
        </div>
      )}

      {/* Row 4: Top Processes */}
      <section className="panel overflow-hidden">
        <div className="px-4 py-3 border-b hair flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-[13.5px] font-semibold flex items-center gap-1.5">
              <Icon name="activity" className="w-4 h-4 text-[var(--acc)]" />
              <span>活跃进程 TOP</span>
            </span>

            <div className="inline-flex items-center rounded-[9px] bg-[var(--s2)] border hair p-0.5 text-[12px]">
              <button
                onClick={() => setProcSort('cpu')}
                className={`px-2.5 py-0.5 rounded-[7px] cursor-pointer ${
                  procSort === 'cpu'
                    ? 'bg-[var(--card)] text-[var(--txt)] font-medium'
                    : 'text-[var(--mut)]'
                }`}
              >
                按 CPU
              </button>
              <button
                onClick={() => setProcSort('mem')}
                className={`px-2.5 py-0.5 rounded-[7px] cursor-pointer ${
                  procSort === 'mem'
                    ? 'bg-[var(--card)] text-[var(--txt)] font-medium'
                    : 'text-[var(--mut)]'
                }`}
              >
                按内存
              </button>
            </div>

            <div className="flex flex-wrap items-center gap-1 text-[11.5px]">
              {[
                ['all', '全部'],
                ['db', '数据库'],
                ['container', '容器'],
                ['runtime', '运行时'],
                ['web', 'Web'],
                ['app', '应用'],
              ].map(([id, label]) => (
                <button
                  key={id}
                  onClick={() => setProcCat(id)}
                  className={`px-2 py-0.5 rounded-md border cursor-pointer transition ${
                    procCat === id
                      ? 'bg-[var(--acc-s)] border-[var(--acc)]/40 text-[var(--txt)] font-medium'
                      : 'border-transparent text-[var(--mut)] hover:bg-[var(--s2)]'
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>
          </div>

          <div className="relative w-full sm:w-56">
            <Icon
              name="search"
              className="w-3.5 h-3.5 text-[var(--mut)] absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none"
            />
            <input
              value={procQuery}
              onChange={(e) => setProcQuery(e.target.value)}
              placeholder="搜索进程名 / PID / 命令"
              className="field pl-8 h-8 text-[12.5px]"
            />
          </div>
        </div>

        <div className="max-h-[420px] overflow-y-auto scroll">
          <table className="w-full text-left border-collapse">
            <thead className="sticky top-0 bg-[var(--s1)] border-b hair text-[11.5px] text-[var(--mut)] z-10">
              <tr>
                <th className="py-2 px-4 font-medium">进程 / 命令</th>
                <th className="py-2 px-3 font-medium w-[74px]">PID</th>
                <th className="py-2 px-3 font-medium w-[124px]">CPU %</th>
                <th className="py-2 px-3 font-medium w-[130px]">内存 (RSS)</th>
                <th className="py-2 px-4 font-medium text-right w-[132px]">操作</th>
              </tr>
            </thead>
            <tbody className="divide text-[12.5px]">
              {filteredProcs.length === 0 ? (
                <tr>
                  <td colSpan={5} className="py-8 text-center text-[var(--mut)]">
                    没有匹配的进程
                  </td>
                </tr>
              ) : (
                filteredProcs.map((proc) => {
                  const cat = CAT_META[proc.category] || CAT_META.app;
                  const cpuBarW = Math.min(100, proc.cpuPct / Math.max(1, system.logicalCores / 2));
                  return (
                    <tr key={proc.pid} className="group row-hover">
                      <td className="py-2 px-4 max-w-0 w-full">
                        <div className="flex items-center gap-2 min-w-0">
                          <span className="font-medium truncate">{proc.name}</span>
                          {proc.category !== 'app' && (
                            <span
                              className="text-[10.5px] px-1.5 py-0.2 rounded shrink-0"
                              style={{
                                color: cat.color,
                                background: `color-mix(in srgb, ${cat.color} 14%, transparent)`,
                              }}
                            >
                              {cat.label}
                            </span>
                          )}
                        </div>
                        <div
                          className="text-[11px] mono text-[var(--mut)] truncate mt-0.5 selectable"
                          title={proc.command}
                        >
                          {proc.command}
                        </div>
                      </td>
                      <td className="py-2 px-3 mono text-[12px] text-[var(--mut)] num whitespace-nowrap">
                        {proc.pid}
                      </td>
                      <td className="py-2 px-3 whitespace-nowrap">
                        <div className="flex items-center gap-2">
                          <span
                            className="mono num font-medium w-12 text-right"
                            style={{
                              color:
                                proc.cpuPct >= 80
                                  ? 'var(--err)'
                                  : proc.cpuPct >= 30
                                    ? 'var(--warn)'
                                    : 'var(--txt)',
                            }}
                          >
                            {proc.cpuPct.toFixed(1)}%
                          </span>
                          <div className="w-12 h-1.5 rounded-full bg-[var(--s2)] overflow-hidden hidden sm:block">
                            <div
                              className="h-full rounded-full"
                              style={{
                                width: `${Math.min(100, Math.max(2, cpuBarW))}%`,
                                background:
                                  proc.cpuPct >= 80
                                    ? 'var(--err)'
                                    : proc.cpuPct >= 30
                                      ? 'var(--warn)'
                                      : '#7c6cff',
                              }}
                            />
                          </div>
                        </div>
                      </td>
                      <td className="py-2 px-3 mono num whitespace-nowrap">
                        <span>{formatBytes(proc.memBytes)}</span>
                        <span className="text-[11px] text-[var(--mut)] ml-1.5">
                          ({proc.memPct.toFixed(1)}%)
                        </span>
                      </td>
                      <td className="py-2 px-4 text-right whitespace-nowrap">
                        <div className="inline-flex items-center gap-1 reveal">
                          <button
                            disabled={killingPid === proc.pid}
                            onClick={() => handleKillProcess(proc, false)}
                            className="btn btn-secondary btn-sm h-6 px-2 text-[11.5px]"
                            title="发送 SIGTERM 优雅退出"
                          >
                            终止
                          </button>
                          <button
                            disabled={killingPid === proc.pid}
                            onClick={() => handleKillProcess(proc, true)}
                            className="btn btn-danger btn-sm h-6 px-2 text-[11.5px]"
                            title="发送 SIGKILL 强制结束"
                          >
                            强杀
                          </button>
                        </div>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
};
