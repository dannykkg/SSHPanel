import { useEffect, useRef } from 'react';

// Stack of open dialogs that close on Escape; only the topmost one reacts.
const stack: number[] = [];
let nextId = 1;

/** Close the calling dialog with Escape while `enabled` is true. */
export function useEscape(onEscape: () => void, enabled = true) {
  const cb = useRef(onEscape);
  cb.current = onEscape;
  useEffect(() => {
    if (!enabled) return;
    const id = nextId++;
    stack.push(id);
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing) return;
      if (stack[stack.length - 1] !== id) return;
      // Let xterm keep Escape for the shell.
      const el = e.target as HTMLElement | null;
      if (el?.closest?.('.xterm')) return;
      e.preventDefault();
      e.stopPropagation();
      cb.current();
    };
    window.addEventListener('keydown', onKey);
    return () => {
      window.removeEventListener('keydown', onKey);
      const i = stack.indexOf(id);
      if (i >= 0) stack.splice(i, 1);
    };
  }, [enabled]);
}
