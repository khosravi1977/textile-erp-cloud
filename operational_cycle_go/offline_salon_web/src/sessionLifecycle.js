import { randomUuid } from './sync/protocol.js';

export function createSessionLifecycle({ api, deviceId, onPause, onStart, getQueueSummary, network = window, page = document }) {
  let active = null;
  let paused = false;
  let username = '';
  let queueSummary = {};

  async function readQueueSummary() {
    if (typeof getQueueSummary !== 'function') return queueSummary;
    try {
      const counts = await getQueueSummary();
      if (!counts || typeof counts !== 'object') return queueSummary;
      const value = raw => Math.max(0, Math.floor(Number(raw) || 0));
      queueSummary = {
        queue_pending: value(counts.pending),
        queue_sending: value(counts.sending),
        queue_rejected: value(counts.rejected),
      };
    } catch {
      // Keep the last confirmed snapshot; never turn a local read failure into a false zero report.
    }
    return queueSummary;
  }

  function close() {
    const current = active;
    if (!current) return;
    active = null;
    clearInterval(current.timer);
    void api.postPresence({ ...current.payload, ...queueSummary, action: 'close' }).catch(() => {});
  }

  function heartbeat() {
    const current = active;
    if (!current || network.navigator.onLine === false) return Promise.resolve(false);
    if (current.check) return current.check;
    const request = typeof getQueueSummary === 'function'
      ? readQueueSummary().then(summary => api.postPresence({ ...current.payload, ...summary, action: 'heartbeat' }))
      : api.postPresence({ ...current.payload, ...queueSummary, action: 'heartbeat' });
    current.check = request
      .then(response => {
        if (active !== current) return false;
        if (response?.pause === true) {
          paused = true;
          close();
          onPause(reopen);
          return false;
        }
        current.confirmed = response?.success === true;
        return current.confirmed;
      })
      .catch(() => {
        current.confirmed = false;
        return false;
      })
      .finally(() => { current.check = null; });
    return current.check;
  }

  function begin() {
    if (active || paused || !username || !deviceId) return;
    active = {
      payload: { username, device_id: deviceId, session_id: randomUuid() },
      timer: setInterval(heartbeat, 30000),
      confirmed: false,
    };
    heartbeat();
    onStart();
  }

  function reopen() {
    if (!paused) return;
    paused = false;
    begin();
  }

  function authenticate(user) {
    const next = String(user?.username || '').trim();
    if (!next || next === username) return;
    close();
    username = next;
    begin();
  }

  const syncApi = { ...api };
  syncApi.getSession = async () => {
    const session = await api.getSession();
    if (session.ok && (!active || session.user?.username !== username)) {
      return { ok: false, authRequired: true, message: 'کاربر فعال تغییر کرده است؛ برنامه را دوباره باز کنید.' };
    }
    return session;
  };
  for (const name of ['requestCodeLease', 'fetchBootstrap', 'postSync']) {
    syncApi[name] = async (...args) => {
      const current = active;
      if (current?.check) await current.check;
      else if (current && !current.confirmed) await heartbeat();
      if (!current || current !== active || !current.confirmed) {
        throw new Error('ارتباط با مدیریت نشست برقرار نشد؛ اطلاعات در صف محفوظ است.');
      }
      return api[name](...args);
    };
  }

  network.addEventListener('offline', () => { if (active) active.confirmed = false; });
  network.addEventListener('online', heartbeat);
  network.addEventListener('pagehide', close);
  network.addEventListener('pageshow', event => { if (event.persisted) begin(); });
  page.addEventListener('visibilitychange', () => {
    if (page.visibilityState === 'visible') heartbeat();
  });
  return { authenticate, syncApi };
}
