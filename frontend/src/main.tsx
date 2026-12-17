import React from 'react';
import ReactDOM from 'react-dom/client';
import './style.css';
import App from './App';

// Disable macOS WKWebView auto-capitalization, auto-correction, and spellcheck on all inputs/editors.
function disableAutoTextHelpers(el: Element) {
  if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) {
    el.setAttribute('autocapitalize', 'off');
    el.setAttribute('autocorrect', 'off');
    el.setAttribute('spellcheck', 'false');
    el.spellcheck = false;
  } else if (el.getAttribute('contenteditable') === 'true') {
    el.setAttribute('autocapitalize', 'off');
    el.setAttribute('autocorrect', 'off');
    el.setAttribute('spellcheck', 'false');
  }
}

function patchSubtree(root: Node) {
  if (!(root instanceof Element)) return;
  disableAutoTextHelpers(root);
  root.querySelectorAll('input, textarea, [contenteditable="true"]').forEach(disableAutoTextHelpers);
}

const observer = new MutationObserver((mutations) => {
  for (const m of mutations) {
    m.addedNodes.forEach(patchSubtree);
  }
});
observer.observe(document.documentElement, { childList: true, subtree: true });
document.addEventListener(
  'focusin',
  (e) => {
    if (e.target instanceof Element) disableAutoTextHelpers(e.target);
  },
  true,
);

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
