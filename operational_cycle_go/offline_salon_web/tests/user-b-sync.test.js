import { afterEach, describe, expect, it, vi } from 'vitest';
import { createSyncEngine } from '../src/sync/syncEngine.js';
import { buildRollPayload, canonicalJson, payloadHashOf } from '../src/sync/protocol.js';

const activeEngines = [];

afterEach(() => {
  for (const engine of activeEngines.splice(0)) engine.stop();
  vi.unstubAllGlobals();
});

async function createHarness() {
  const navigatorState = {
    onLine: false,
    locks: { request: vi.fn(async (_name, _options, callback) => callback({ name: 'user-b-sync' })) },
  };
  vi.stubGlobal('navigator', navigatorState);
  vi.stubGlobal('BroadcastChannel', undefined);

  const payload = buildRollPayload({
    machine: '5', kala_id: 12, kala: 'کالای آزمایشی', metr: 100, weight: 41,
    chelle_id: 8, shom_chelle: '20028', ham_chelle: 'تار آزمایشی', ham_pod: 'پود آزمایشی',
    tar_percent: 50, pod_percent: 50, formula_confirmed: true, tarikh: '1405/09/27',
  });
  const rows = [{
    id: 1, client_uuid: 'user-b-offline-record-1', entity_type: 'production_roll',
    roll_code: 900001, lease_id: 'isolated-user-b-lease',
    payload_json: canonicalJson(payload), payload_hash: await payloadHashOf(payload),
    created_at: '2026-12-18T00:00:00.000Z', status: 'pending',
  }];
  const meta = new Map();
  const db = {
    getRefSnapshotMeta: vi.fn(async () => ({
      deviceId: 'isolated-user-b', storageMode: 'test', snapshotVersion: 'snapshot-user-b',
      snapshotLoadedAt: new Date().toISOString(),
      backoffUntil: meta.get('backoff_until'), lastSyncError: meta.get('last_sync_error'),
      syncAttempts: meta.get('sync_attempts'),
    })),
    getMeta: vi.fn(async (key) => meta.get(key)),
    setMeta: vi.fn(async (key, value) => meta.set(key, value)),
    setLastUser: vi.fn(async () => {}),
    getActiveLease: vi.fn(async () => ({
      lease_id: 'isolated-user-b-lease', next_code: 900002, end_code: 901000,
    })),
    ensureLocalLease: vi.fn(async () => {}),
    replaceRefSnapshot: vi.fn(async () => {}),
    recoverStaleSending: vi.fn(async () => {
      for (const row of rows) if (row.status === 'sending') row.status = 'pending';
    }),
    claimBatch: vi.fn(async (limit) => {
      const claimed = rows.filter((row) => row.status === 'pending').slice(0, limit);
      for (const row of claimed) row.status = 'sending';
      return claimed.map((row) => ({ ...row }));
    }),
    revertSending: vi.fn(async (ids) => {
      for (const row of rows) if (ids.includes(row.id) && row.status === 'sending') row.status = 'pending';
    }),
    applySyncResults: vi.fn(async (results) => {
      let synced = 0;
      for (const result of results) {
        const row = rows.find((candidate) => candidate.client_uuid === result.client_uuid);
        if (row && result.status === 'synced') {
          row.status = 'synced';
          row.server_id = result.server_id;
          synced += 1;
        }
      }
      return { synced, rejected: 0, pending: 0 };
    }),
    outboxCounts: vi.fn(async () => ({ pending: rows.filter((row) => row.status === 'pending').length })),
    appendSyncLog: vi.fn(async () => {}),
  };
  const api = {
    getSession: vi.fn(async () => ({ ok: true, user: { username: 'isolated-user-b' } })),
    requestCodeLease: vi.fn(async () => ({})),
    fetchBootstrap: vi.fn(async () => ({ snapshot_version: 'snapshot-user-b', leases: [] })),
    postSync: vi.fn(async (batch) => ({
      results: batch.records.map((record) => ({ client_uuid: record.client_uuid, status: 'synced', server_id: 17 })),
    })),
  };
  const engine = createSyncEngine({
    api, db, dbInfo: { deviceId: 'isolated-user-b', storageMode: 'test' },
    config: {
      APP_VERSION: 'test-user-b', SYNC_LOCK: 'isolated-user-b-sync', SYNC_INTERVAL_MS: 600000,
      SNAPSHOT_STALE_MS: 600000, LEASE_LOW_WATER: 5, BATCH_LIMIT: 25, MAX_BATCHES_PER_RUN: 4,
    },
  });
  activeEngines.push(engine);
  engine.start();
  await Promise.resolve();
  await Promise.resolve();
  await Promise.resolve();
  return { engine, api, db, rows, navigatorState, meta };
}

describe('isolated user B: interrupted offline synchronization', () => {
  it('uses the last remaining code instead of replacing the block early', async () => {
    const { engine, api, db, navigatorState } = await createHarness();
    db.getActiveLease.mockResolvedValue({ lease_id: 'last-code-block', next_code: 42, end_code: 42 });
    navigatorState.onLine = true;
    await engine.requestSync('manual');
    expect(api.requestCodeLease).not.toHaveBeenCalled();
  });

  it('refreshes stale source data on an idle interval without submitting a roll', async () => {
    const { engine, api, db, rows, navigatorState } = await createHarness();
    rows.splice(0);
    db.getRefSnapshotMeta.mockResolvedValue({
      deviceId: 'isolated-user-b', snapshotVersion: 'old-snapshot',
      snapshotLoadedAt: new Date(Date.now() - 900000).toISOString(),
    });
    api.fetchBootstrap.mockResolvedValue({ snapshot_version: 'new-snapshot', leases: [] });
    navigatorState.onLine = true;
    await engine.requestSync('interval');
    expect(api.fetchBootstrap).toHaveBeenCalledTimes(1);
    expect(db.replaceRefSnapshot).toHaveBeenCalledWith({ snapshot_version: 'new-snapshot', leases: [] });
    expect(api.postSync).not.toHaveBeenCalled();
  });

  it('avoids network traffic on idle intervals when source data is fresh', async () => {
    const { engine, api, rows, navigatorState } = await createHarness();
    rows.splice(0);
    navigatorState.onLine = true;
    await expect(engine.requestSync('interval')).resolves.toEqual({ skipped: 'idle' });
    expect(api.getSession).not.toHaveBeenCalled();
    expect(api.fetchBootstrap).not.toHaveBeenCalled();
    expect(api.postSync).not.toHaveBeenCalled();
  });

  it('keeps captured data pending and makes no network requests while offline', async () => {
    const { engine, api, rows } = await createHarness();
    const before = canonicalJson(rows);
    await expect(engine.requestSync('manual')).resolves.toEqual({ skipped: 'offline' });
    expect(canonicalJson(rows)).toBe(before);
    expect(api.getSession).not.toHaveBeenCalled();
    expect(api.postSync).not.toHaveBeenCalled();
    expect(engine.getState()).toMatchObject({ online: false, running: false });
  });

  it('retries identical record identity after server acceptance followed by a lost response', async () => {
    const { engine, api, rows, navigatorState } = await createHarness();
    const acceptedRecords = new Map();
    let loseResponse = true;
    api.postSync.mockImplementation(async (batch) => {
      const results = batch.records.map((record) => {
        if (!acceptedRecords.has(record.client_uuid)) acceptedRecords.set(record.client_uuid, { serverId: 17, record });
        const accepted = acceptedRecords.get(record.client_uuid);
        expect(record.payload_hash).toBe(accepted.record.payload_hash);
        return { client_uuid: record.client_uuid, status: 'synced', server_id: accepted.serverId };
      });
      if (loseResponse) {
        loseResponse = false;
        throw Object.assign(new Error('Simulated response lost after acceptance'), { kind: 'network' });
      }
      return { results };
    });
    navigatorState.onLine = true;
    await engine.requestSync('manual');
    expect(rows[0].status).toBe('pending');
    expect(acceptedRecords.size).toBe(1);
    expect(engine.getState().backoffUntil).toBeGreaterThan(Date.now());
    await expect(engine.requestSync('enqueue')).resolves.toEqual({ skipped: 'backoff' });
    expect(api.postSync).toHaveBeenCalledTimes(1);
    engine.stop();
    engine.start();
    for (let turn = 0; turn < 8; turn += 1) await Promise.resolve();
    expect(api.postSync).toHaveBeenCalledTimes(1);
    await engine.requestSync('manual');
    expect(api.postSync).toHaveBeenCalledTimes(2);
    const [first, retry] = api.postSync.mock.calls.map(([batch]) => batch);
    expect(retry.records).toEqual(first.records);
    expect(retry.device_id).toBe(first.device_id);
    expect(retry.batch_id).not.toBe(first.batch_id);
    expect(acceptedRecords.size).toBe(1);
    expect(rows[0]).toMatchObject({ status: 'synced', roll_code: 900001, server_id: 17 });
    expect(engine.getState()).toMatchObject({ running: false, lastError: null, backoffUntil: null });
  });

  it('recovers a sending record after local acknowledgement persistence fails', async () => {
    const { engine, api, db, rows, navigatorState } = await createHarness();
    db.applySyncResults.mockRejectedValueOnce(new Error('Simulated local acknowledgement write failure'));
    navigatorState.onLine = true;
    await engine.requestSync('manual');
    expect(rows[0].status).toBe('sending');
    expect(engine.getState().lastError).toContain('acknowledgement write failure');
    await engine.requestSync('manual');
    expect(db.recoverStaleSending).toHaveBeenCalledTimes(2);
    expect(api.postSync).toHaveBeenCalledTimes(2);
    expect(api.postSync.mock.calls[1][0].records).toEqual(api.postSync.mock.calls[0][0].records);
    expect(rows[0].status).toBe('synced');
  });

  it('prevents overlapping triggers from submitting the same claimed record twice', async () => {
    const { engine, api, navigatorState } = await createHarness();
    let releaseResponse;
    const responseGate = new Promise((resolve) => { releaseResponse = resolve; });
    let markSubmitted;
    const submitted = new Promise((resolve) => { markSubmitted = resolve; });
    api.postSync.mockImplementation(async (batch) => {
      markSubmitted();
      await responseGate;
      return { results: batch.records.map((record) => ({ client_uuid: record.client_uuid, status: 'synced', server_id: 17 })) };
    });
    navigatorState.onLine = true;
    const firstRequest = engine.requestSync('manual');
    await submitted;
    const overlappingResults = await Promise.all(Array.from({ length: 4 }, () => engine.requestSync('manual')));
    expect(overlappingResults).toEqual(Array.from({ length: 4 }, () => ({ skipped: 'busy' })));
    expect(api.postSync).toHaveBeenCalledTimes(1);
    releaseResponse();
    await firstRequest;
    expect(engine.getState().running).toBe(false);
  });
});
