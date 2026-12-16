export interface DiffLine {
  kind: 'context' | 'add' | 'del';
  oldLineNo: number | null;
  newLineNo: number | null;
  text: string;
}

export interface DiffHunk {
  lines: DiffLine[];
  collapsedBefore: number;
}

export interface LineDiffResult {
  hasChanges: boolean;
  added: number;
  removed: number;
  lines: DiffLine[];
  hunks: DiffHunk[];
}

function splitLines(src: string): string[] {
  if (src === '') return [];
  const normalized = src.replace(/\r\n/g, '\n');
  const arr = normalized.split('\n');
  if (arr.length > 0 && arr[arr.length - 1] === '') {
    arr.pop();
  }
  return arr;
}

/**
 * Computes a clean line-level diff using prefix/suffix trimming + LCS dynamic programming
 * (falling back gracefully on huge files > 3000 diffed lines to avoid O(N*M) memory spikes).
 */
export function computeLineDiff(oldText: string, newText: string, contextLines = 3): LineDiffResult {
  const a = splitLines(oldText);
  const b = splitLines(newText);

  // Trim identical prefix & suffix to keep DP matrix tiny on typical config edits
  let prefix = 0;
  while (prefix < a.length && prefix < b.length && a[prefix] === b[prefix]) {
    prefix++;
  }
  let suffix = 0;
  while (
    suffix < a.length - prefix &&
    suffix < b.length - prefix &&
    a[a.length - 1 - suffix] === b[b.length - 1 - suffix]
  ) {
    suffix++;
  }

  const midA = a.slice(prefix, a.length - suffix);
  const midB = b.slice(prefix, b.length - suffix);

  const lines: DiffLine[] = [];
  for (let i = 0; i < prefix; i++) {
    lines.push({ kind: 'context', oldLineNo: i + 1, newLineNo: i + 1, text: a[i] });
  }

  let oldNo = prefix + 1;
  let newNo = prefix + 1;

  if (midA.length === 0 && midB.length === 0) {
    // identical
  } else if (midA.length * midB.length > 2_000_000) {
    // Fallback for extraordinarily huge diffs
    for (const line of midA) {
      lines.push({ kind: 'del', oldLineNo: oldNo++, newLineNo: null, text: line });
    }
    for (const line of midB) {
      lines.push({ kind: 'add', oldLineNo: null, newLineNo: newNo++, text: line });
    }
  } else {
    const m = midA.length;
    const n = midB.length;
    const dp: Int32Array[] = Array.from({ length: m + 1 }, () => new Int32Array(n + 1));

    for (let i = m - 1; i >= 0; i--) {
      const row = dp[i];
      const next = dp[i + 1];
      for (let j = n - 1; j >= 0; j--) {
        if (midA[i] === midB[j]) {
          row[j] = next[j + 1] + 1;
        } else {
          row[j] = next[j] >= row[j + 1] ? next[j] : row[j + 1];
        }
      }
    }

    let i = 0;
    let j = 0;
    while (i < m && j < n) {
      if (midA[i] === midB[j]) {
        lines.push({ kind: 'context', oldLineNo: oldNo++, newLineNo: newNo++, text: midA[i] });
        i++;
        j++;
      } else if (dp[i + 1][j] >= dp[i][j + 1]) {
        lines.push({ kind: 'del', oldLineNo: oldNo++, newLineNo: null, text: midA[i] });
        i++;
      } else {
        lines.push({ kind: 'add', oldLineNo: null, newLineNo: newNo++, text: midB[j] });
        j++;
      }
    }
    while (i < m) {
      lines.push({ kind: 'del', oldLineNo: oldNo++, newLineNo: null, text: midA[i++] });
    }
    while (j < n) {
      lines.push({ kind: 'add', oldLineNo: null, newLineNo: newNo++, text: midB[j++] });
    }
  }

  for (let k = 0; k < suffix; k++) {
    const idx = a.length - suffix + k;
    lines.push({
      kind: 'context',
      oldLineNo: idx + 1,
      newLineNo: b.length - suffix + k + 1,
      text: a[idx],
    });
  }

  let added = 0;
  let removed = 0;
  for (const l of lines) {
    if (l.kind === 'add') added++;
    else if (l.kind === 'del') removed++;
  }

  const hunks = buildHunks(lines, contextLines);
  return {
    hasChanges: added > 0 || removed > 0 || oldText !== newText,
    added,
    removed,
    lines,
    hunks,
  };
}

function buildHunks(lines: DiffLine[], ctx: number): DiffHunk[] {
  const keep = new Uint8Array(lines.length);
  for (let i = 0; i < lines.length; i++) {
    if (lines[i].kind !== 'context') {
      const start = Math.max(0, i - ctx);
      const end = Math.min(lines.length - 1, i + ctx);
      for (let k = start; k <= end; k++) keep[k] = 1;
    }
  }

  const hunks: DiffHunk[] = [];
  let i = 0;
  while (i < lines.length) {
    let skipped = 0;
    while (i < lines.length && !keep[i]) {
      skipped++;
      i++;
    }
    if (i >= lines.length) break;
    const chunk: DiffLine[] = [];
    while (i < lines.length && keep[i]) {
      chunk.push(lines[i]);
      i++;
    }
    hunks.push({ lines: chunk, collapsedBefore: skipped });
  }
  return hunks;
}

export interface SplitDiffRow {
  left: DiffLine | null;
  right: DiffLine | null;
}

export function buildSplitRows(lines: DiffLine[]): SplitDiffRow[] {
  const rows: SplitDiffRow[] = [];
  let i = 0;
  while (i < lines.length) {
    if (lines[i].kind === 'context') {
      rows.push({ left: lines[i], right: lines[i] });
      i++;
      continue;
    }
    const dels: DiffLine[] = [];
    const adds: DiffLine[] = [];
    while (i < lines.length && lines[i].kind === 'del') dels.push(lines[i++]);
    while (i < lines.length && lines[i].kind === 'add') adds.push(lines[i++]);
    const count = Math.max(dels.length, adds.length);
    for (let k = 0; k < count; k++) {
      rows.push({ left: dels[k] || null, right: adds[k] || null });
    }
  }
  return rows;
}
