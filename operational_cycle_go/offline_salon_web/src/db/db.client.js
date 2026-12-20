/* Main-thread RPC client for the SQLite worker, plus cross-tab DB change
 * notifications over BroadcastChannel.
 *
 * Every exported call returns a Promise and rejects with an Error carrying
 * `{code, message}` in Persian; UI code should read `err.code` / `err.message`. */

import { config } from '../config.js';
import { ERROR_MESSAGES } from '../domain/errors.js';

const RPC_TIMEOUT_MS = 60000;
const TAB_ID = `tab-${Math.random().toString(36).slice(2)}-${Date.now().toString(36)}`;

let worker = null;
let ready = false;
let initPromise = null;
let seq = 0;
const pending = new Map();
let ownerState = 'pending'; // 'owner' | 'blocked' | 'unsupported' | 'pending'
let channel = null;
const listeners = new Set();

function dbError(code, message) {
  const err = new Error(message || ERROR_MESSAGES[code] || ERROR_MESSAGES.DB_ERROR);
  err.code = code || 'DB_ERROR';
  return err;
}

function ensureChannel() {
  if (channel) return channel;
  if (typeof BroadcastChannel === 'undefined') return null;
  try {
    channel = new BroadcastChannel(config.BROADCAST_CHANNEL);
    channel.onmessage = (event) => {
      const data = event.data || {};
      if (data.type === 'db-change' && data.source !== TAB_ID) {
        for (const fn of Array.from(listeners)) {
          try {
            fn({ op: data.op || '', remote: true, detail: data.detail || null });
          } catch (err) {
            console.warn('[db] change listener failed', err);
          }
        }
      }
    };
  } catch (err) {
    channel = null;
  }
  return channel;
}

function notify(op, detail = null) {
  for (const fn of Array.from(listeners)) {
    try {
      fn({ op, remote: false, detail });
    } catch (err) {
      console.warn('[db] change listener failed', err);
    }
  }
  const ch = ensureChannel();
  if (ch) {
    try {
      ch.postMessage({ type: 'db-change', source: TAB_ID, op, detail });
      if (op === 'allocateCodeAndEnqueue' || op === 'resubmitRejected') {
        ch.postMessage({ type: 'enqueued', source: TAB_ID, op });
      }
    } catch (err) {
      /* channel closed */
    }
  }
}

function handleMessage(event) {
  const data = event.data || {};
  const entry = pending.get(data.id);
  if (!entry) return;
  pending.delete(data.id);
  clearTimeout(entry.timer);
  if (data.ok) {
    entry.resolve(data.result);
    return;
  }
  const code = (data.error && data.error.code) || 'DB_ERROR';
  const message = (data.error && data.error.message) || ERROR_MESSAGES[code] || ERROR_MESSAGES.DB_ERROR;
  entry.reject(dbError(code, message));
}

function handleWorkerError(event) {
  const message = event && event.message ? String(event.message) : '';
  console.error('[db] worker error', message || event);
  for (const entry of pending.values()) {
    clearTimeout(entry.timer);
    entry.reject(dbError('DB_ERROR', ERROR_MESSAGES.DB_ERROR));
  }
  pending.clear();
}

function send(op, args) {
  return new Promise((resolve, reject) => {
    if (!worker) {
      reject(dbError('DB_NOT_READY'));
      return;
    }
    const id = ++seq;
    const timer = setTimeout(() => {
      if (pending.has(id)) {
        pending.delete(id);
        reject(dbError('DB_ERROR', ERROR_MESSAGES.DB_ERROR));
      }
    }, RPC_TIMEOUT_MS);
    pending.set(id, { resolve, reject, timer, op });
    try {
      worker.postMessage({ id, op, args: Array.isArray(args) ? args : [args] });
    } catch (err) {
      pending.delete(id);
      clearTimeout(timer);
      reject(dbError('DB_ERROR', ERROR_MESSAGES.DB_ERROR));
    }
  });
}

function call(op, args = []) {
  if (!ready) return Promise.reject(dbError('DB_NOT_READY'));
  return send(op, args);
}

async function mutate(op, args = []) {
  const result = await call(op, args);
  notify(op);
  return result;
}

/* ---------------------------------------------------------------- lifecycle */

export async function initDb() {
  if (initPromise) return initPromise;
  initPromise = (async () => {
    if (typeof Worker === 'undefined') {
      throw dbError('DB_ERROR', 'مرورگر از پایگاه‌داده محلی پشتیبانی نمی‌کند');
    }
    worker = new Worker(new URL('./db.worker.js', import.meta.url), {
      type: 'module',
      name: 'offline-salon-db',
    });
    worker.onmessage = handleMessage;
    worker.onerror = handleWorkerError;
    const info = await send('init', []);
    ready = true;
    return info || { storageMode: 'memory', schemaVersion: 1, deviceId: '' };
  })();
  try {
    return await initPromise;
  } catch (err) {
    initPromise = null;
    throw err;
  }
}

export function isDbReady() {
  return ready;
}

export function setOwnerState(state) {
  ownerState = String(state || 'pending');
  return ownerState;
}

export function getOwnerState() {
  return ownerState;
}

export function onDbChange(fn) {
  if (typeof fn !== 'function') return () => {};
  listeners.add(fn);
  return () => listeners.delete(fn);
}

/* ----------------------------------------------------------------- meta RPC */

export function getMeta(key) {
  return call('getMeta', [String(key)]);
}

export function setMeta(key, value) {
  return mutate('setMeta', [String(key), value == null ? '' : String(value)]);
}

export function getAllMeta() {
  return call('getAllMeta');
}

export function getRefSnapshotMeta() {
  return call('getRefSnapshotMeta');
}

export function getLastUser() {
  return call('getLastUser');
}

export function setLastUser(user) {
  return mutate('setLastUser', [user || null]);
}

export function appendSyncLog(entry) {
  return mutate('appendSyncLog', [entry || {}]);
}

export function listSyncLog(limit = 20) {
  return call('listSyncLog', [limit]);
}

/* ------------------------------------------------------------------ ref RPC */

export function replaceRefSnapshot(snapshot) {
  return mutate('replaceRefSnapshot', [snapshot || {}]);
}

export function listRefsForMachine(machine = '') {
  return call('listRefsForMachine', [String(machine || '')]);
}

/* ----------------------------------------------------------------- lease RPC */

export function ensureLocalLease(lease) {
  return mutate('ensureLocalLease', [lease || {}]);
}

export function getActiveLease(entityType = 'production_roll') {
  return call('getActiveLease', [String(entityType || 'production_roll')]);
}

/* ------------------------------------------------------------- roll / outbox */

/* Optional `expectedCode` makes allocation conditional on the lease still
 * being at that code, so bulk import can never record an Excel row under a
 * different roll code than its column A. */
export function allocateCodeAndEnqueue(payloadDraft, expectedCode) {
  return mutate('allocateCodeAndEnqueue', [payloadDraft || {}, expectedCode == null ? null : Number(expectedCode)]);
}

export function listRolls(filter = 'all') {
  return call('listRolls', [String(filter || 'all')]);
}

export function getLocalRollByCode(rollCode) {
  return call('getLocalRollByCode', [Number(rollCode)]);
}

export function outboxCounts() {
  return call('outboxCounts');
}

export function listRejected() {
  return call('listRejected');
}

export function claimBatch(limit = config.BATCH_LIMIT) {
  return mutate('claimBatch', [Number(limit) || config.BATCH_LIMIT]);
}

export function applySyncResults(results) {
  return mutate('applySyncResults', [Array.isArray(results) ? results : []]);
}

export function revertSending(ids, errorText = '') {
  return mutate('revertSending', [Array.isArray(ids) ? ids : [], String(errorText || '')]);
}

export function recoverStaleSending() {
  return mutate('recoverStaleSending', []);
}

export function resubmitRejected(oldClientUuid, newPayloadDraft) {
  return mutate('resubmitRejected', [String(oldClientUuid || ''), newPayloadDraft || {}]);
}

export function archiveRejected(clientUuid) {
  return mutate('archiveRejected', [String(clientUuid || '')]);
}

export default {
  initDb,
  isDbReady,
  setOwnerState,
  getOwnerState,
  onDbChange,
  getMeta,
  setMeta,
  getAllMeta,
  getRefSnapshotMeta,
  getLastUser,
  setLastUser,
  appendSyncLog,
  listSyncLog,
  replaceRefSnapshot,
  listRefsForMachine,
  ensureLocalLease,
  getActiveLease,
  allocateCodeAndEnqueue,
  listRolls,
  getLocalRollByCode,
  outboxCounts,
  listRejected,
  claimBatch,
  applySyncResults,
  revertSending,
  recoverStaleSending,
  resubmitRejected,
  archiveRejected,
};
