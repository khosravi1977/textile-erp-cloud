/* Small accessible toast helper (no dependencies). */
const HOST_ID = 'offline-salon-toast-host';

function ensureHost() {
  let host = document.getElementById(HOST_ID);
  if (host) return host;
  host = document.createElement('div');
  host.id = HOST_ID;
  host.className = 'toast-host';
  host.setAttribute('aria-live', 'polite');
  host.setAttribute('aria-atomic', 'false');
  document.body.appendChild(host);
  return host;
}

export function createToast() {
  return function toast(message, kind = 'info', timeoutMs = 4200) {
    const text = String(message == null ? '' : message).trim();
    if (!text) return;
    const host = ensureHost();
    const node = document.createElement('div');
    node.className = `toast toast-${kind || 'info'}`;
    node.setAttribute('role', kind === 'error' ? 'alert' : 'status');
    node.textContent = text;
    host.appendChild(node);
    const life = Number.isFinite(Number(timeoutMs)) ? Math.max(1400, Number(timeoutMs)) : 4200;
    window.setTimeout(() => {
      node.classList.add('toast-out');
      window.setTimeout(() => node.remove(), 260);
    }, life);
  };
}
