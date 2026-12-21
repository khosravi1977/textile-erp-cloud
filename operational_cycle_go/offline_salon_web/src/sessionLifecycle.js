import { randomUuid } from './sync/protocol.js';

export function createSessionLifecycle({ api, deviceId, onPause, onStart, network = window, page = document }) {
  let active = null;
  let paused = false;
  let username = '';

  function close() {
    const current = active;
    if (!current) return;
    active = null;
    clearInterval(current.timer);
    void api.postPresence({ ...current.payload, action: 'close' }).catch(() => {});
  }

  function heartbeat() {
    const current = active;
    if (!current || network.navigator.onLine === false) return Promise.resolve(false);
    if (current.check) return current.check;
    current.check = api.postPresence({ ...current.payload, action: 'heartbeat' })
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
