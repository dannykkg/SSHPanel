import React, { useState } from 'react';
import { Icon } from './Icons';
import { useI18n } from '../i18n';

export const JsonTreeView: React.FC<{
  label?: string;
  value: any;
  depth?: number;
  onCopy?: (text: string) => void;
}> = ({ label, value, depth = 0, onCopy }) => {
  const { t } = useI18n();
  const isObj = value !== null && typeof value === 'object';
  const [open, setOpen] = useState(depth < 2);

  if (!isObj) {
    const valClass =
      typeof value === 'string'
        ? 'c-str'
        : typeof value === 'number'
        ? 'c-num'
        : typeof value === 'boolean'
        ? 'c-var'
        : 'c-com';
    const display = typeof value === 'string' ? JSON.stringify(value) : String(value);
    return (
      <div className="flex items-start gap-1.5 leading-[1.6] group/jn">
        {label !== undefined && <span className="c-key shrink-0">{label}:</span>}
        <span className={`${valClass} break-all whitespace-pre-wrap`}>{display}</span>
        {onCopy && (
          <button
            type="button"
            onClick={() => onCopy(typeof value === 'string' ? value : String(value))}
            className="opacity-0 group-hover/jn:opacity-80 hover:!opacity-100 text-[#8a94a8] cursor-pointer ml-1"
            title={t('components.json.copyValue')}
          >
            <Icon name="copy" className="w-3 h-3" />
          </button>
        )}
      </div>
    );
  }

  const isArr = Array.isArray(value);
  const entries = isArr ? value.map((v, i) => [String(i), v] as const) : Object.entries(value);

  return (
    <div className="leading-[1.6]">
      <button
        type="button"
        onClick={() => setOpen((p) => !p)}
        className="inline-flex items-center gap-1 text-left cursor-pointer hover:text-white"
      >
        <Icon name={open ? 'chevronDown' : 'chevronRight'} className="w-3 h-3 opacity-60" />
        {label !== undefined && <span className="c-key">{label}:</span>}
        <span className="text-[#8a94a8] text-[11.5px]">
          {isArr ? `[${entries.length}]` : `{${entries.length}}`}
        </span>
      </button>
      {open && (
        <div className="pl-4 border-l border-white/[0.08] ml-1.5 space-y-0.5">
          {entries.map(([k, v]) => (
            <JsonTreeView
              key={k}
              label={isArr ? `[${k}]` : k}
              value={v}
              depth={depth + 1}
              onCopy={onCopy}
            />
          ))}
        </div>
      )}
    </div>
  );
};
