/* sync_meta and sync_log accessors. Worker-side only (receives an oo1 DB). */

import { randomUuid } from '../sync/protocol.js';

export function getMeta(db, key) {
  const row = db.selectObject('SELECT value FROM sync_meta WHERE key = ?', [String(key)]);
  return row ? String(row.value) : null;
}

export function setMeta(db, key, value) {
  const text = value == null ? '' : String(value);
  db.exec({
    sql: `INSERT INTO sync_meta(key, value) VALUES(?, ?)
          ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
    bind: [String(key), text],
  });
  return text;
}

export function getAllMeta(db) {
  const out = {};
  for (const row of db.selectObjects('SELECT key, value FROM sync_meta')) out[String(row.key)] = row.value;
  return out;
}

export function ensureDeviceId(db) {
  let deviceId = getMeta(db, 'device_id');
  if (!deviceId) {
    deviceId = randomUuid();
    setMeta(db, 'device_id', deviceId);
  }
  return deviceId;
}

export function getLastUser(db) {
  const raw = getMeta(db, 'last_user_json');
  if (!raw) return null;
  try {
    return JSON.parse(raw);
  } catch (err) {
    return null;
  }
}

export function setLastUser(db, user) {
  if (!user) return setMeta(db, 'last_user_json', '');
  return setMeta(db, 'last_user_json', JSON.stringify(user));
}

export function appendSyncLog(db, entry = {}) {
  const at = entry.at || new Date().toISOString();
  db.exec({
    sql: `INSERT INTO sync_log(at, kind, batch_id, sent, synced, rejected, error)
          VALUES(?, ?, ?, ?, ?, ?, ?)`,
    bind: [
      String(at),
      String(entry.kind || 'sync'),
      entry.batchId || entry.batch_id || null,
      Number(entry.sent || 0),
      Number(entry.synced || 0),
      Number(entry.rejected || 0),
      entry.error || null,
    ],
  });
  return Number(db.selectValue('SELECT last_insert_rowid()') || 0);
}

export function listSyncLog(db, limit = 20) {
  const max = Math.max(1, Math.min(200, Number(limit) || 20));
  return db.selectObjects('SELECT * FROM sync_log ORDER BY id DESC LIMIT ?', [max]);
}

export default {
  getMeta,
  setMeta,
  getAllMeta,
  ensureDeviceId,
  getLastUser,
  setLastUser,
  appendSyncLog,
  listSyncLog,
};
