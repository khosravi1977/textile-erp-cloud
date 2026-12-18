/* Sync engine (main thread).
 *
 * Triggers: boot, window 'online', visibilitychange -> visible, manual button,
 * 5-minute interval (when pending > 0 or references are stale), after local enqueue.
 * Single-flight across tabs with Web Lock `offline-salon-sync`
 * (`ifAvailable: true`). Backoff (5s * 2^(attempt-1), jitter 0.75-1.25, cap 5m)
 * pauses automatic triggers; manual sync ignores it. 401/403 pauses sync with
 * `authRequired` (no backoff) until a later trigger re-authenticates. */

import { backoffDelay, nextAttempt, shouldWaitForBackoff } from './backoff.js';
import { buildSyncBatch, randomUuid } from './protocol.js';
import { ERROR_MESSAGES } from '../domain/errors.js';
import { config as defaultConfig } from '../config.js';

const TAB_ID = `sync-${Math.random().toString(36).slice(2)}-${Date.now().toString(36)}`;

export function createSyncEngine({ config = defaultConfig, api, db, dbInfo = null } = {}) {
  const state = {
    running: false,
    online: typeof navigator !== 'undefined' ? navigator.onLine !== false : true,
    authRequired: false,
    lastError: null,
    lastSyncAt: null,
    nextRetryAt: null,
    backoffUntil: null,
    updateAvailable: false,
    deviceId: dbInfo && dbInfo.deviceId ? String(dbInfo.deviceId) : '',
    storageMode: dbInfo && dbInfo.storageMode ? String(dbInfo.storageMode) : '',
    lastReason: null,
  };
  let started = false;
  let inFlight = false;
  let attempts = 0;
  let intervalId = null;
  let channel = null;
  const listeners = new Set();
  const cleanups = [];

  function snapshotState() {
    return { ...state };
  }

  function emit(patch = {}) {
    Object.assign(state, patch);
    const snapshot = snapshotState();
    for (const fn of Array.from(listeners)) {
      try {
        fn(snapshot);
      } catch (err) {
        console.warn('[sync] listener failed', err);
      }
    }
  }

  function subscribe(fn) {
    if (typeof fn !== 'function') return () => {};
    listeners.add(fn);
    return () => listeners.delete(fn);
  }

  function getState() {
    return snapshotState();
  }

  function isOnline() {
    return typeof navigator === 'undefined' ? true : navigator.onLine !== false;
  }

  function ensureChannel() {
    if (channel) return channel;
    if (typeof BroadcastChannel === 'undefined') return null;
    try {
      channel = new BroadcastChannel(config.BROADCAST_CHANNEL || 'offline-salon');
      channel.onmessage = (event) => {
        const data = event.data || {};
        if (data.type === 'enqueued' && data.source !== TAB_ID) requestSync('enqueue');
      };
    } catch (err) {
      channel = null;
    }
    return channel;
  }

  function broadcastState() {
    const ch = ensureChannel();
    if (!ch) return;
    try {
      ch.postMessage({ type: 'sync-state', source: TAB_ID, state: snapshotState() });
    } catch (err) {
      /* channel closed */
    }
  }

  async function persistMeta(key, value) {
    try {
      await db.setMeta(key, value);
    } catch (err) {
      /* meta persistence is best effort */
    }
  }

  async function restoreState() {
    try {
      const meta = (await db.getRefSnapshotMeta()) || {};
      state.deviceId = meta.deviceId || state.deviceId;
      state.storageMode = meta.storageMode || state.storageMode;
      const lastSyncAt = meta.lastSyncAt || null;
      const until = Number(meta.backoffUntil || 0);
      attempts = Number.isFinite(Number(meta.syncAttempts)) ? Number(meta.syncAttempts) : 0;
      emit({
        lastSyncAt,
        lastError: meta.lastSyncError || null,
        backoffUntil: until > 0 ? until : null,
        nextRetryAt: until > Date.now() ? until : null,
        online: isOnline(),
      });
    } catch (err) {
      console.warn('[sync] could not read local meta', err);
    }
  }

  async function applyBackoff(message) {
    let stored = 0;
    try {
      stored = Number((await db.getMeta('sync_attempts')) || 0);
    } catch (err) {
      stored = 0;
    }
    const attempt = nextAttempt(Math.max(attempts, Number.isFinite(stored) ? stored : 0));
    attempts = attempt;
    const until = Date.now() + backoffDelay(attempt);
    await persistMeta('sync_attempts', String(attempt));
    await persistMeta('backoff_until', String(until));
    await persistMeta('last_sync_error', message || '');
    emit({ backoffUntil: until, nextRetryAt: until, lastError: message || ERROR_MESSAGES.NETWORK_ERROR });
    return until;
  }

  async function resetBackoff() {
    attempts = 0;
    await persistMeta('sync_attempts', '0');
    await persistMeta('backoff_until', '0');
    await persistMeta('last_sync_error', '');
    emit({ backoffUntil: null, nextRetryAt: null, lastError: null });
  }

  async function safeRevert(ids, message) {
    try {
      await db.revertSending(ids, message);
    } catch (err) {
      console.warn('[sync] revertSending failed', err);
    }
  }

  async function log(kind, batchId, sent, synced, rejected, error) {
    try {
      await db.appendSyncLog({ kind, batchId, sent, synced, rejected, error });
    } catch (err) {
      /* best effort */
    }
  }

  async function rememberUser(session) {
    try {
      if (session && session.user) await db.setLastUser(session.user);
    } catch (err) {
      /* best effort */
    }
  }

  function emitAuthRequired(message) {
    const text = message || ERROR_MESSAGES.AUTH_REQUIRED;
    emit({ authRequired: true, lastError: text });
    persistMeta('last_sync_error', text);
  }

  /* Step 2: session check with one portal SSO retry on 401. */
  async function ensureSession() {
    const first = await api.getSession();
    if (first && first.ok) {
      emit({ authRequired: false, lastError: null, online: true });
      await rememberUser(first);
      return first;
    }
    if (first && first.authRequired) {
      if (typeof api.refreshPortalSession === 'function') {
        const refreshed = await api.refreshPortalSession();
        if (refreshed) {
          const second = await api.getSession();
          if (second && second.ok) {
            emit({ authRequired: false, lastError: null, online: true });
            await rememberUser(second);
            return second;
          }
          if (second && second.authRequired) {
            emitAuthRequired(second.message);
            return null;
          }
          emit({ online: false, lastError: (second && second.message) || ERROR_MESSAGES.NETWORK_ERROR });
          return null;
        }
      }
      emitAuthRequired(first.message);
      return null;
    }
    /* Network / timeout: treat as offline; backoff pauses automatic triggers. */
    const message = (first && first.message) || ERROR_MESSAGES.NETWORK_ERROR;
    emit({ online: false, lastError: message });
    await applyBackoff(message);
    return null;
  }

  /* Step 3: make sure the device holds an active lease with enough codes. */
  async function ensureLease() {
    let lease = null;
    try {
      lease = await db.getActiveLease('production_roll');
    } catch (err) {
      return;
    }
    const remaining = lease ? Math.max(0, Number(lease.end_code) - Number(lease.next_code) + 1) : 0;
    const lowWater = Number(config.LEASE_LOW_WATER) || 5;
    const batchLimit = Number(config.BATCH_LIMIT) || 25;
    const needsMore = !lease || (remaining <= lowWater && remaining < batchLimit);
    if (!needsMore) return;
    try {
      if (!state.deviceId) state.deviceId = (await db.getMeta('device_id')) || '';
      const result = await api.requestCodeLease({
        device_id: state.deviceId,
        entity_type: 'production_roll',
        need: lease ? 'more' : 'ensure',
        existing_lease_id: lease ? lease.lease_id : '',
        client_next_code: lease ? Number(lease.next_code) : 0,
        count: batchLimit,
      });
      if (result && result.lease && result.lease.lease_id) {
        await db.ensureLocalLease(result.lease);
      }
    } catch (err) {
      /* Keep syncing pending rolls with the existing lease; lease retried next run. */
      if (err && err.kind === 'auth') emit({ authRequired: true, lastError: err.message });
      console.warn('[sync] code lease request failed', err && err.message);
    }
  }

  function snapshotIsStale(meta) {
    const loadedMs = meta && meta.snapshotLoadedAt ? Date.parse(meta.snapshotLoadedAt) : NaN;
    const staleMs = Number(config.SNAPSHOT_STALE_MS) || 600000;
    return !Number.isFinite(loadedMs) || Date.now() - loadedMs > staleMs;
  }

  /* Step 4: best-effort reference snapshot refresh. */
  async function refreshBootstrap({ reason = '', force = false } = {}) {
    let meta = null;
    try {
      meta = await db.getRefSnapshotMeta();
    } catch (err) {
      return false;
    }
    if (!meta) return false;
    if (meta.deviceId && !state.deviceId) state.deviceId = meta.deviceId;
    if (reason === 'batch') {
      /* internal hint: only refresh when the stored snapshot is stale */
    }
    const stale = snapshotIsStale(meta);
    const should = force || stale || reason === 'boot';
    if (!should) return false;
    try {
      const snapshot = await api.fetchBootstrap(state.deviceId || meta.deviceId || '');
      if (!snapshot || snapshot.success === false) return false;
      const incoming = String(snapshot.snapshot_version || '');
      if (!meta.snapshotVersion || incoming !== String(meta.snapshotVersion)) {
        await db.replaceRefSnapshot(snapshot);
      } else {
        await db.setMeta('snapshot_loaded_at', new Date().toISOString());
      }
      if (Array.isArray(snapshot.leases)) {
        for (const lease of snapshot.leases) {
          if (lease && lease.lease_id) {
            try {
              await db.ensureLocalLease(lease);
            } catch (err) {
              /* ignore malformed lease */
            }
          }
        }
      }
      await resetBackoff();
      emit({ online: true, lastError: null, authRequired: false });
      return true;
    } catch (err) {
      if (err && err.kind === 'auth') emit({ authRequired: true, lastError: err.message });
      console.warn('[sync] bootstrap refresh failed', err && err.message);
      return false;
    }
  }

  async function runSync(reason) {
    /* Accumulated outcome so manual sync buttons can report what actually happened. */
    const outcome = { status: 'done', synced: 0, rejected: 0, pending: 0 };
    const fail = (status, message) => ({ ...outcome, status, message: message || '' });
    emit({ running: true, online: isOnline(), lastReason: reason });
    try {
      if (!isOnline()) return fail('offline');
      const session = await ensureSession();
      if (!session) {
        if (state.authRequired) return fail('auth', state.lastError || ERROR_MESSAGES.AUTH_REQUIRED);
        if (state.online === false) return fail('offline', state.lastError || ERROR_MESSAGES.NETWORK_ERROR);
        return fail('error', state.lastError || ERROR_MESSAGES.UNKNOWN);
      }

      /* Step 6: recover rows left in `sending` by a crashed/closed tab. */
      try {
        await db.recoverStaleSending();
      } catch (err) {
        console.warn('[sync] recoverStaleSending failed', err);
      }

      await ensureLease();
      await refreshBootstrap({ reason });

      const maxBatches = Math.max(1, Number(config.MAX_BATCHES_PER_RUN) || 4);
      const limit = Number(config.BATCH_LIMIT) || 25;
      let refreshedAfterBatch = false;

      for (let iteration = 0; iteration < maxBatches; iteration += 1) {
        let rows = [];
        try {
          rows = await db.claimBatch(limit);
        } catch (err) {
          const message = (err && err.message) || ERROR_MESSAGES.DB_ERROR;
          emit({ lastError: message });
          await applyBackoff(message);
          return fail('error', message);
        }
        if (!Array.isArray(rows) || rows.length === 0) break;
        const ids = rows.map((row) => row.id);
        const batchId = randomUuid();
        const batch = buildSyncBatch({
          deviceId: state.deviceId || '',
          appVersion: config.APP_VERSION,
          batchId,
          rows,
        });

        let response = null;
        try {
          response = await api.postSync(batch);
        } catch (err) {
          const message = (err && err.message) || ERROR_MESSAGES.NETWORK_ERROR;
          await safeRevert(ids, message);
          if (err && err.kind === 'auth') {
            emitAuthRequired(message);
            return fail('auth', message);
          }
          await applyBackoff(message);
          await log('error', batchId, ids.length, 0, 0, message);
          return fail('error', message);
        }

        if (!response || !Array.isArray(response.results)) {
          const message = ERROR_MESSAGES.SERVER_ERROR;
          await safeRevert(ids, message);
          await applyBackoff(message);
          await log('error', batchId, ids.length, 0, 0, message);
          return fail('error', message);
        }

        let summary = { synced: 0, rejected: 0, pending: 0 };
        try {
          summary = await db.applySyncResults(response.results);
        } catch (err) {
          const message = (err && err.message) || ERROR_MESSAGES.DB_ERROR;
          /* Local write failed: rows stay `sending`; next run recovers them. */
          emit({ lastError: message });
          await applyBackoff(message);
          return fail('error', message);
        }

        outcome.synced += Number(summary.synced || 0);
        outcome.rejected += Number(summary.rejected || 0);
        await resetBackoff();
        const syncAt = new Date().toISOString();
        emit({ authRequired: false, lastError: null, lastSyncAt: syncAt, backoffUntil: null, nextRetryAt: null });

        if (!refreshedAfterBatch && (summary.synced > 0 || summary.rejected > 0)) {
          refreshedAfterBatch = true;
          await refreshBootstrap({ reason: 'after-batch' });
        }

        if (rows.length < limit) break;
        let counts = null;
        try {
          counts = await db.outboxCounts();
        } catch (err) {
          counts = null;
        }
        if (!counts || counts.pending === 0) break;
      }

      if (state.authRequired) emit({ authRequired: false });
      try {
        const counts = await db.outboxCounts();
        outcome.pending = Number(counts && counts.pending ? counts.pending : 0) + Number(counts && counts.sending ? counts.sending : 0);
      } catch (err) {
        outcome.pending = 0;
      }
      return outcome;
    } catch (err) {
      const message = (err && err.message) || ERROR_MESSAGES.UNKNOWN;
      console.warn('[sync] unexpected failure', err);
      emit({ lastError: message });
      await applyBackoff(message);
      return fail('error', message);
    } finally {
      const until = state.backoffUntil && state.backoffUntil > Date.now() ? state.backoffUntil : null;
      emit({ running: false, nextRetryAt: until });
      broadcastState();
    }
  }

  /* Public trigger. Never throws. `manual` ignores backoff; `interval` returns
   * immediately when the queue is empty and references are still fresh. */
  async function requestSync(reason = 'manual') {
    if (!started) return { skipped: 'not-started' };
    const online = isOnline();
    if (!online) {
      emit({ online: false });
      return { skipped: 'offline' };
    }
    if (inFlight) return { skipped: 'busy' };
    if (reason !== 'manual' && shouldWaitForBackoff(state.backoffUntil)) {
      return { skipped: 'backoff' };
    }
    if (reason === 'interval') {
      try {
        const counts = await db.outboxCounts();
        if (!counts || Number(counts.pending || 0) === 0) {
          const meta = await db.getRefSnapshotMeta();
          if (!snapshotIsStale(meta)) return { skipped: 'idle' };
        }
      } catch (err) {
        return { skipped: 'error' };
      }
    }
    const locks = typeof navigator !== 'undefined' ? navigator.locks : null;
    if (!locks || typeof locks.request !== 'function') {
      emit({ lastError: 'مرورگر از همگام‌سازی چندتبی پشتیبانی نمی‌کند؛ فقط یک تب باز باشد' });
      return { skipped: 'no-locks' };
    }
    let outcome = null;
    try {
      await locks.request(config.SYNC_LOCK, { ifAvailable: true }, async (lock) => {
        if (!lock || inFlight) return;
        inFlight = true;
        try {
          outcome = await runSync(reason);
        } finally {
          inFlight = false;
        }
      });
    } catch (err) {
      console.warn('[sync] lock request failed', err);
      return { skipped: 'lock-error' };
    }
    if (!outcome) return { skipped: 'busy' };
    return { ok: outcome.status === 'done', ...outcome };
  }

  function start() {
    if (started) return;
    started = true;
    state.online = isOnline();
    ensureChannel();

    const onOnline = () => {
      emit({ online: true });
      requestSync('online');
    };
    const onOffline = () => emit({ online: false });
    const onVisible = () => {
      if (typeof document !== 'undefined' && document.visibilityState === 'visible') {
        emit({ online: isOnline() });
        requestSync('visible');
      }
    };
    if (typeof window !== 'undefined') {
      window.addEventListener('online', onOnline);
      window.addEventListener('offline', onOffline);
      cleanups.push(() => window.removeEventListener('online', onOnline));
      cleanups.push(() => window.removeEventListener('offline', onOffline));
    }
    if (typeof document !== 'undefined') {
      document.addEventListener('visibilitychange', onVisible);
      cleanups.push(() => document.removeEventListener('visibilitychange', onVisible));
    }
    const intervalMs = Number(config.SYNC_INTERVAL_MS) || 300000;
    intervalId = setInterval(() => {
      requestSync('interval');
    }, intervalMs);
    cleanups.push(() => clearInterval(intervalId));

    restoreState()
      .catch(() => {})
      .finally(() => {
        requestSync('boot');
      });
  }

  function stop() {
    if (!started) return;
    started = false;
    for (const fn of cleanups.splice(0)) {
      try {
        fn();
      } catch (err) {
        /* ignore */
      }
    }
    if (channel) {
      try {
        channel.close();
      } catch (err) {
        /* ignore */
      }
      channel = null;
    }
  }

  function setUpdateAvailable(flag) {
    emit({ updateAvailable: Boolean(flag) });
  }

  async function refreshBootstrapNow() {
    const session = await ensureSession();
    if (!session) return false;
    const ok = await refreshBootstrap({ force: true, reason: 'manual-bootstrap' });
    emit({ online: isOnline() });
    return ok;
  }

  return {
    start,
    stop,
    requestSync,
    refreshBootstrap: refreshBootstrapNow,
    getState,
    subscribe,
    setUpdateAvailable,
  };
}

export default createSyncEngine;
