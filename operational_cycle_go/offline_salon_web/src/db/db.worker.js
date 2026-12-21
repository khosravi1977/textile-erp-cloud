/* SQLite WASM DB worker. Owns ALL SQL execution for the offline salon app.
 *
 * Primary storage: OPFS VFS (`OpfsDb`, no SharedArrayBuffer/COOP-COEP needed).
 * Fallback: in-memory SQLite persisted to IndexedDB after every mutation via
 * `sqlite3_js_db_export` / `sqlite3_deserialize`.
 *
 * RPC: {id, op, args} -> {id, ok, result} | {id, ok:false, error:{code,message}} */

import sqlite3InitModule from '@sqlite.org/sqlite-wasm';
import wasmUrl from '@sqlite.org/sqlite-wasm/sqlite3.wasm?url';
import { SCHEMA_VERSION, applySchema } from './schema.js';
import * as metaStore from './meta.js';
import * as refsStore from './refs.js';
import * as leaseStore from './leases.js';
import * as rollStore from './rolls.js';
import * as outboxStore from './outbox.js';
import { buildRollPayload, canonicalJson, randomUuid, sha256Hex } from '../sync/protocol.js';
import { validateRollDraft } from '../domain/validation.js';
import { stockError } from '../ui/stockEstimate.js';
import { ERROR_MESSAGES } from '../domain/errors.js';

const IDB_NAME = 'offline-salon-store';
const IDB_STORE = 'kv';
const IDB_SNAPSHOT_KEY = 'snapshot';
const OPFS_FILENAME = '/offline-salon-v1.sqlite3';

let sqlite3 = null;
let db = null;
let storageMode = 'memory-idb';
let idbAvailable = true;
let idbPromise = null;
let ready = false;
let persistedSnapshot = null;
let requestQueue = Promise.resolve();

function appError(code, message) {
  return { __app: true, code, message: message || ERROR_MESSAGES[code] || ERROR_MESSAGES.DB_ERROR };
}

function toRpcError(err) {
  if (err && err.__app && err.code) return { code: String(err.code), message: String(err.message) };
  if (err && typeof err === 'object' && typeof err.code === 'string' && typeof err.message === 'string') {
    if (/[\u0600-\u06FF]/.test(err.message)) return { code: String(err.code), message: err.message };
  }
  return { code: 'DB_ERROR', message: ERROR_MESSAGES.DB_ERROR };
}

/* ------------------------------------------------------- IndexedDB fallback */

function getIdb() {
  if (!idbPromise) {
    idbPromise = new Promise((resolve, reject) => {
      if (typeof indexedDB === 'undefined') {
        reject(new Error('indexedDB is unavailable'));
        return;
      }
      const request = indexedDB.open(IDB_NAME, 1);
      request.onupgradeneeded = () => {
        const idb = request.result;
        if (!idb.objectStoreNames.contains(IDB_STORE)) idb.createObjectStore(IDB_STORE);
      };
      request.onsuccess = () => resolve(request.result);
      request.onerror = () => reject(request.error || new Error('indexedDB open failed'));
    });
  }
  return idbPromise;
}

async function idbGet(key) {
  const idb = await getIdb();
  return new Promise((resolve, reject) => {
    const tx = idb.transaction(IDB_STORE, 'readonly');
    const request = tx.objectStore(IDB_STORE).get(key);
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error || new Error('indexedDB read failed'));
  });
}

async function idbPut(key, value) {
  const idb = await getIdb();
  return new Promise((resolve, reject) => {
    const tx = idb.transaction(IDB_STORE, 'readwrite');
    tx.objectStore(IDB_STORE).put(value, key);
    tx.oncomplete = () => resolve(true);
    tx.onerror = () => reject(tx.error || new Error('indexedDB write failed'));
    tx.onabort = () => reject(tx.error || new Error('indexedDB write aborted'));
  });
}

/* ------------------------------------------------------------ sqlite helpers */

function transaction(fn) {
  db.exec('BEGIN IMMEDIATE');
  try {
    const result = fn();
    db.exec('COMMIT');
    return result;
  } catch (err) {
    try {
      db.exec('ROLLBACK');
    } catch (rollbackErr) {
      /* ignore: SQLite may already have rolled back */
    }
    throw err;
  }
}

function restoreSnapshot(memory, bytes) {
  const ptr = sqlite3.wasm.allocFromTypedArray(bytes);
  const freeOnClose = sqlite3.capi.SQLITE_DESERIALIZE_FREEONCLOSE || 1;
  const resizeable = sqlite3.capi.SQLITE_DESERIALIZE_RESIZEABLE || 2;
  const rc = sqlite3.capi.sqlite3_deserialize(memory.pointer, 'main', ptr, bytes.byteLength, bytes.byteLength, freeOnClose | resizeable);
  if (rc !== 0) throw new Error('sqlite3_deserialize failed rc=' + rc);
}

async function openMemoryDb() {
  const memory = new sqlite3.oo1.DB(':memory:');
  try {
    const saved = await idbGet(IDB_SNAPSHOT_KEY);
    let bytes = null;
    if (saved instanceof Uint8Array) bytes = saved;
    else if (saved instanceof ArrayBuffer) bytes = new Uint8Array(saved);
    if (bytes && bytes.byteLength) {
      try {
        restoreSnapshot(memory, bytes);
      } catch (err) {
        console.warn('[sqlite] could not restore snapshot; starting fresh', err);
      }
    }
  } catch (err) {
    console.warn('[sqlite] IndexedDB unavailable; running without persistence', err);
    idbAvailable = false;
    storageMode = 'memory';
  }
  return memory;
}

async function persist() {
  if (!db || !sqlite3 || !ready) return;
  if (storageMode !== 'memory-idb' || !idbAvailable) return;
  try {
    const bytes = sqlite3.capi.sqlite3_js_db_export(db.pointer);
    const snapshot = bytes.slice();
    await idbPut(IDB_SNAPSHOT_KEY, snapshot);
    persistedSnapshot = snapshot;
  } catch (err) {
    console.warn('[sqlite] persist failed', err);
    if (persistedSnapshot) {
      try {
        restoreSnapshot(db, persistedSnapshot);
      } catch (restoreError) {
        ready = false;
        console.error('[sqlite] recovery failed', restoreError);
      }
    } else {
      ready = false;
    }
    throw appError('DB_ERROR', ERROR_MESSAGES.DB_ERROR);
  }
}

function initInfo() {
  return {
    storageMode,
    schemaVersion: SCHEMA_VERSION,
    deviceId: metaStore.getMeta(db, 'device_id') || '',
    ready,
  };
}

async function init() {
  if (ready) return initInfo();
  sqlite3 = await sqlite3InitModule({
    locateFile: () => wasmUrl,
    print: () => {},
    printErr: (message) => console.warn('[sqlite]', message),
  });
  let opened = null;
  storageMode = 'memory-idb';
  if (sqlite3.oo1.OpfsDb && sqlite3.capi.sqlite3_vfs_find('opfs')) {
    try {
      opened = new sqlite3.oo1.OpfsDb(OPFS_FILENAME);
      storageMode = 'opfs';
    } catch (err) {
      console.warn('[sqlite] OPFS open failed; falling back to memory+IndexedDB', err);
      opened = null;
    }
  }
  if (!opened) {
    storageMode = 'memory-idb';
    opened = await openMemoryDb();
  }
  db = opened;
  db.exec('PRAGMA foreign_keys = ON');
  applySchema(db);
  metaStore.ensureDeviceId(db);
  ready = true;
  await persist();
  return initInfo();
}

/* ------------------------------------------------------------------ handlers */

function snapshotMeta() {
  const all = metaStore.getAllMeta(db);
  const active = leaseStore.getActiveLease(db, leaseStore.DEFAULT_ENTITY_TYPE);
  return {
    snapshotVersion: all.snapshot_version || '',
    snapshotLoadedAt: all.snapshot_loaded_at || '',
    deviceId: all.device_id || '',
    storageMode,
    activeLease: active,
    remaining: leaseStore.remainingOf(active),
    schemaVersion: all.schema_version || String(SCHEMA_VERSION),
    lastSyncAt: all.last_sync_at || '',
    lastSyncError: all.last_sync_error || '',
    backoffUntil: Number(all.backoff_until || 0) || 0,
    syncAttempts: Number(all.sync_attempts || 0) || 0,
    lastUser: metaStore.getLastUser(db),
    ready,
  };
}

function replaceRefSnapshot(snapshot) {
  return transaction(() => {
    const counts = refsStore.replaceRefSnapshot(db, snapshot || {});
    metaStore.setMeta(db, 'snapshot_version', String((snapshot && snapshot.snapshot_version) || ''));
    metaStore.setMeta(db, 'snapshot_loaded_at', new Date().toISOString());
    return counts;
  });
}

function ensureLocalLease(lease) {
  return transaction(() => {
    const row = leaseStore.ensureLocalLease(db, lease || {});
    if (row) metaStore.setMeta(db, 'active_lease_production_roll', String(row.lease_id));
    return row;
  });
}

function checkLocalStock(payload) {
  const machine = refsStore.canonicalMachine(payload.machine);
  const chelle = db.selectObjects('SELECT * FROM ref_chelles WHERE chelle_id = ?', [payload.chelle_id])
    .find((row) => refsStore.canonicalMachine(row.machine) === machine);
  if (!chelle) return stockError(payload, {});
  const podOptions = db.selectObjects('SELECT * FROM ref_pod_options WHERE chelle_id = ? AND machine = ?',
    [chelle.chelle_id, chelle.machine]);
  const rolls = db.selectObjects(
    `SELECT machine, chelle_id, shom_chelle, weight, tar_percent, pod_percent, ham_pod, status, synced_at, updated_at, captured_at
     FROM rolls WHERE (chelle_id = ? OR (COALESCE(chelle_id, 0) = 0 AND shom_chelle = ?))
       AND status IN ('pending','sending','synced')`, [chelle.chelle_id, chelle.shom_chelle]);
  return stockError(payload, { chelle, rolls, podOptions, snapshotLoadedAt: metaStore.getMeta(db, 'snapshot_loaded_at') });
}

function allocateCodeAndEnqueue(draft, expectedCode) {
  const input = draft || {};
  const expected = expectedCode == null || expectedCode === '' ? null : Number(expectedCode);
  if (expected != null && !Number.isFinite(expected)) {
    return { ok: false, code: 'VALIDATION_FAILED', message: 'کد طاقه مورد انتظار نامعتبر است.' };
  }
  const check = validateRollDraft(input);
  if (!check.ok) return { ok: false, code: check.code, message: check.message, validation: true };
  const entityType = String(input.entity_type || input.entityType || leaseStore.DEFAULT_ENTITY_TYPE);
  const payload = buildRollPayload(input);
  const payloadJson = canonicalJson(payload);
  return sha256Hex(payloadJson).then((payloadHash) => {
    const clientUuid = randomUuid();
    const stamp = new Date().toISOString();
    return transaction(() => {
      if (expected != null) {
        const lease = leaseStore.getActiveLease(db, entityType);
        if (!lease) return { ok: false, code: 'LEASE_EXHAUSTED', message: ERROR_MESSAGES.LEASE_EXHAUSTED };
        if (Number(lease.next_code) !== expected) {
          return { ok: false, code: 'LEASE_CHANGED', message: 'کد طاقه بعدی تغییر کرد؛ فهرست را به‌روزرسانی و دوباره تلاش کنید.' };
        }
      }
      const shortage = checkLocalStock(payload);
      if (shortage) return shortage;
      const allocated = leaseStore.allocateNextCode(db, entityType, stamp);
      if (!allocated.ok) return allocated;
      rollStore.insertRoll(db, {
        roll_code: allocated.roll_code,
        client_uuid: clientUuid,
        entity_type: entityType,
        lease_id: allocated.lease_id,
        machine: payload.machine,
        kala_id: payload.kala_id,
        kala: payload.kala,
        metr: payload.metr,
        weight: payload.weight,
        ham_pod: payload.ham_pod,
        ham_chelle: payload.ham_chelle,
        shom_chelle: payload.shom_chelle,
        chelle_id: payload.chelle_id,
        tar_percent: payload.tar_percent,
        pod_percent: payload.pod_percent,
        tarikh: payload.tarikh,
        captured_at: stamp,
        created_by: input.created_by || input.createdBy || input.username || null,
        status: 'pending',
        updated_at: stamp,
      });
      outboxStore.insertOutbox(db, {
        client_uuid: clientUuid,
        entity_type: entityType,
        roll_code: allocated.roll_code,
        lease_id: allocated.lease_id,
        payload_json: payloadJson,
        payload_hash: payloadHash,
        status: 'pending',
        created_at: stamp,
        updated_at: stamp,
      });
      return {
        ok: true,
        roll_code: allocated.roll_code,
        lease_id: allocated.lease_id,
        client_uuid: clientUuid,
        payload,
        payload_json: payloadJson,
        payload_hash: payloadHash,
        created_at: stamp,
      };
    });
  });
}

async function resubmitRejected(oldClientUuid, draft) {
  const input = draft || {};
  const check = validateRollDraft(input);
  if (!check.ok) return { ok: false, code: check.code, message: check.message, validation: true };

  const payload = buildRollPayload(input);
  const payloadJson = canonicalJson(payload);
  const payloadHash = await sha256Hex(payloadJson);
  const clientUuid = randomUuid();
  const stamp = new Date().toISOString();

  return transaction(() => {
    const old = outboxStore.getOutboxByUuid(db, oldClientUuid);
    if (!old) return { ok: false, code: 'NOT_REJECTED', message: ERROR_MESSAGES.NOT_REJECTED };
    if (old.status === 'synced') return { ok: false, code: 'ALREADY_SYNCED', message: ERROR_MESSAGES.ALREADY_SYNCED };
    if (old.status !== 'rejected' || old.superseded_by) {
      return { ok: false, code: 'NOT_REJECTED', message: ERROR_MESSAGES.NOT_REJECTED };
    }
    const roll = rollStore.getRollByCode(db, old.roll_code);
    if (roll && roll.status === 'synced') {
      return { ok: false, code: 'ALREADY_SYNCED', message: ERROR_MESSAGES.ALREADY_SYNCED };
    }
    const shortage = checkLocalStock(payload);
    if (shortage) return shortage;
    const entityType = String(old.entity_type || leaseStore.DEFAULT_ENTITY_TYPE);
    if (outboxStore.markSuperseded(db, old.client_uuid, clientUuid, stamp) !== 1) {
      return { ok: false, code: 'NOT_REJECTED', message: ERROR_MESSAGES.NOT_REJECTED };
    }
    const outboxId = outboxStore.insertOutbox(db, {
      client_uuid: clientUuid,
      entity_type: entityType,
      roll_code: old.roll_code,
      lease_id: old.lease_id,
      payload_json: payloadJson,
      payload_hash: payloadHash,
      status: 'pending',
      resubmit_of: old.client_uuid,
      created_at: stamp,
      updated_at: stamp,
    });
    db.exec({
      sql: `UPDATE rolls
            SET client_uuid = ?, entity_type = ?, status = 'pending',
                machine = ?, kala_id = ?, kala = ?, metr = ?, weight = ?,
                ham_pod = ?, ham_chelle = ?, shom_chelle = ?, chelle_id = ?,
                tar_percent = ?, pod_percent = ?, tarikh = ?,
                server_id = NULL, error_code = NULL, error_message = NULL, synced_at = NULL,
                updated_at = ?
            WHERE roll_code = ?`,
      bind: [
        clientUuid,
        entityType,
        payload.machine,
        payload.kala_id,
        payload.kala,
        payload.metr,
        payload.weight,
        payload.ham_pod,
        payload.ham_chelle,
        payload.shom_chelle,
        payload.chelle_id,
        payload.tar_percent,
        payload.pod_percent,
        payload.tarikh,
        stamp,
        Number(old.roll_code),
      ],
    });
    return { ok: true, roll_code: Number(old.roll_code), client_uuid: clientUuid, outbox_id: outboxId, payload };
  });
}

function claimBatch(limit) {
  return transaction(() => outboxStore.claimBatch(db, Number(limit) || 25));
}

function applySyncResults(results) {
  return transaction(() => outboxStore.applySyncResults(db, Array.isArray(results) ? results : []));
}

function revertSending(ids, errorText) {
  return transaction(() => outboxStore.revertSending(db, ids, errorText));
}

function recoverStaleSending() {
  return transaction(() => outboxStore.recoverStaleSending(db));
}

function archiveRejected(clientUuid) {
  return transaction(() => outboxStore.archiveRejected(db, clientUuid));
}

const MUTATING_OPS = new Set([
  'setMeta',
  'replaceRefSnapshot',
  'ensureLocalLease',
  'allocateCodeAndEnqueue',
  'claimBatch',
  'applySyncResults',
  'revertSending',
  'recoverStaleSending',
  'resubmitRejected',
  'archiveRejected',
  'appendSyncLog',
  'setLastUser',
]);

const handlers = {
  init: () => init(),
  isDbReady: () => ready,
  getMeta: ([key]) => metaStore.getMeta(db, key),
  setMeta: ([key, value]) => metaStore.setMeta(db, key, value),
  getAllMeta: () => metaStore.getAllMeta(db),
  getRefSnapshotMeta: () => snapshotMeta(),
  replaceRefSnapshot: ([snapshot]) => replaceRefSnapshot(snapshot),
  ensureLocalLease: ([lease]) => ensureLocalLease(lease),
  allocateCodeAndEnqueue: ([draft, expectedCode]) => allocateCodeAndEnqueue(draft, expectedCode),
  listRefsForMachine: ([machine]) => refsStore.listRefsForMachine(db, machine),
  listRolls: ([filter]) => rollStore.listRolls(db, filter),
  getLocalRollByCode: ([rollCode]) => rollStore.getRollByCode(db, rollCode),
  outboxCounts: () => outboxStore.outboxCounts(db),
  listRejected: () => outboxStore.listRejected(db),
  listSyncLog: ([limit]) => outboxStore.listSyncLog(db, limit),
  claimBatch: ([limit]) => claimBatch(limit),
  applySyncResults: ([results]) => applySyncResults(results),
  revertSending: ([ids, errorText]) => revertSending(ids, errorText),
  recoverStaleSending: () => recoverStaleSending(),
  getActiveLease: ([entityType]) => leaseStore.getActiveLease(db, entityType || leaseStore.DEFAULT_ENTITY_TYPE),
  resubmitRejected: ([oldClientUuid, draft]) => resubmitRejected(oldClientUuid, draft),
  archiveRejected: ([clientUuid]) => archiveRejected(clientUuid),
  appendSyncLog: ([entry]) => metaStore.appendSyncLog(db, entry),
  getLastUser: () => metaStore.getLastUser(db),
  setLastUser: ([user]) => metaStore.setLastUser(db, user),
};

async function handle(op, args) {
  if (op !== 'init' && !ready) {
    throw appError('DB_NOT_READY', ERROR_MESSAGES.DB_NOT_READY);
  }
  const handler = handlers[op];
  if (!handler) throw appError('DB_ERROR', 'عملیات نامعتبر پایگاه‌داده');
  const list = Array.isArray(args) ? args : args === undefined ? [] : [args];
  const result = await handler(list);
  if (MUTATING_OPS.has(op)) await persist();
  return result === undefined ? null : result;
}

self.onmessage = (event) => {
  const data = event.data || {};
  const id = data.id;
  if (id === undefined || id === null) return;
  const pending = requestQueue.then(async () => {
    try {
      const result = await handle(data.op, data.args);
      self.postMessage({ id, ok: true, result });
    } catch (err) {
      if (!err || !err.__app) console.error('[db.worker]', data.op, err);
      self.postMessage({ id, ok: false, error: toRpcError(err) });
    }
  });
  requestQueue = pending.catch(() => {});
  return pending;
};
