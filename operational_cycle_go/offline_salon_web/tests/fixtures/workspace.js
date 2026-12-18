import { mountApp } from '../../src/ui/app.js';

const now = new Date().toISOString();
const refs = {
  machines: [{ machine: '5', active_chelle: { chelle_id: 1 } }, { machine: '8', active_chelle: { chelle_id: 2 } }],
  products: [{ id: 1, name: 'پارچه جودون' }, { id: 2, name: 'پارچه تایر' }],
  chelles: [
    { chelle_id: 1, machine: '5', shom_chelle: '20028', hambaft: 'هم‌بافت تار نمونه', warp_balance: 425, weft_balance: 280 },
    { chelle_id: 2, machine: '8', shom_chelle: '20029', hambaft: 'هم‌بافت تار دوم', warp_balance: 380, weft_balance: 190 },
  ],
  podOptions: [
    { machine: '5', chelle_id: 1, hambaft: 'هم‌بافت پود نمونه', yarn: 'پلی‌استر ۱۵۰', owner: 'آزمایشی', balance: 280, available: 280 },
    { machine: '8', chelle_id: 2, hambaft: 'هم‌بافت پود دوم', yarn: 'نخ پنبه', owner: 'آزمایشی', balance: 190, available: 190 },
  ],
  machineFormulas: [{ machine: '5', tar_percent: 60, pod_percent: 40 }],
};
const meta = {
  device_id: 'preview-device-only', storage_mode: 'memory', snapshot_version: 'preview-snapshot',
  snapshot_loaded_at: now, last_sync_at: now,
};
const rows = [];
let nextCode = 14025;
const listeners = new Set();
const db = {
  getMeta: async (key) => meta[key],
  setMeta: async (key, value) => { meta[key] = value; },
  getAllMeta: async () => ({ ...meta }),
  listRefsForMachine: async () => refs,
  getActiveLease: async () => ({ start_code: 14000, end_code: 14100, next_code: nextCode, status: 'active' }),
  listRolls: async () => rows,
  listRejected: async () => [],
  listSyncLog: async () => [],
  outboxCounts: async () => ({ pending: rows.length, sending: 0, rejected: 0, synced: 0, total: rows.length }),
  onDbChange: (listener) => { listeners.add(listener); return () => listeners.delete(listener); },
  allocateCodeAndEnqueue: async (payload) => {
    const code = nextCode++;
    const uuid = `preview-${code}`;
    rows.unshift({ ...payload, id: code, roll_code: code, client_uuid: uuid, payload_json: JSON.stringify(payload), status: 'pending', created_at: now });
    for (const listener of listeners) listener();
    return { ok: true, roll_code: code, client_uuid: uuid };
  },
};
const sync = {
  getState: () => ({ online: true, running: false, lastSyncAt: now }),
  requestSync: () => {},
  refreshBootstrap: async () => true,
  subscribe: () => () => {},
};
await mountApp(document.getElementById('app'), {
  db, sync, config: { APP_VERSION: 'preview', BROADCAST_CHANNEL: 'offline-salon-preview' },
  api: { getSession: async () => ({ ok: true, user: { id: 1, username: 'کاربر آزمایشی', role: 'operator' } }) },
});
