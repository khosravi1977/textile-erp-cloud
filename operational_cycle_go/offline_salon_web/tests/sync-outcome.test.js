import { afterEach, describe, expect, it, vi } from 'vitest';
import { createSyncEngine } from '../src/sync/syncEngine.js';
import { buildRollPayload, canonicalJson, payloadHashOf } from '../src/sync/protocol.js';

const engines = [];

afterEach(() => {
  for (const engine of engines.splice(0)) engine.stop();
  vi.unstubAllGlobals();
});

async function createHarness({ session } = {}) {
  const navigatorState = {
    onLine: false,
    locks: { request: vi.fn(async (_name, _options, callback) => callback({ name: 'sync-outcome' })) },
  };
  vi.stubGlobal('navigator', navigatorState);
  vi.stubGlobal('BroadcastChannel', undefined);

  const payload = buildRollPayload({
    machine: '5', kala_id: 12, kala: 'پارچه', metr: 100, weight: 41,
    chelle_id: 8, shom_chelle: '20028', ham_chelle: 'تار', ham_pod: 'پود',
    tar_percent: 50, pod_percent: 50, formula_confirmed: true, tarikh: '1405/09/27',
  });
  const rows = [{
    id: 1, client_uuid: 'outcome-record-1', entity_type: 'production_roll',
    roll_code: 900001, lease_id: 'outcome-lease',
    payload_json: canonicalJson(payload), payload_hash: await payloadHashOf(payload),
    created_at: '2026-12-18T00:00:00.000Z', status: 'pending',
  }];
  const meta = new Map();
  const db = {
    getRefSnapshotMeta: vi.fn(async () => ({
      deviceId: 'outcome-device', storageMode: 'test', snapshotVersion: 'outcome-snapshot',
      snapshotLoadedAt: new Date().toISOString(),
    })),
    getMeta: vi.fn(async (key) => meta.get(key)),
    setMeta: vi.fn(async (key, value) => meta.set(key, value)),
    getActiveLease: vi.fn(async () => ({ lease_id: 'outcome-lease', next_code: 900002, end_code: 901000 })),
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
          synced += 1;
        }
      }
      return { synced, rejected: 0, pending: 0 };
    }),
    outboxCounts: vi.fn(async () => ({ pending: rows.filter((row) => row.status === 'pending').length })),
    appendSyncLog: vi.fn(async () => {}),
  };
  const api = {
    getSession: vi.fn(async () => session || ({ ok: true, user: { username: 'outcome-user' } })),
    requestCodeLease: vi.fn(async () => ({})),
    fetchBootstrap: vi.fn(async () => ({ snapshot_version: 'outcome-snapshot', leases: [] })),
    postSync: vi.fn(async (batch) => ({
      results: batch.records.map((record) => ({ client_uuid: record.client_uuid, status: 'synced', server_id: 17 })),
    })),
  };
  const engine = createSyncEngine({
    api,
    db,
    dbInfo: { deviceId: 'outcome-device', storageMode: 'test' },
    config: {
      APP_VERSION: 'sync-outcome-test', SYNC_LOCK: 'sync-outcome-lock', SYNC_INTERVAL_MS: 600000,
      SNAPSHOT_STALE_MS: 600000, LEASE_LOW_WATER: 5, BATCH_LIMIT: 25, MAX_BATCHES_PER_RUN: 4,
    },
  });
  engines.push(engine);
  engine.start();
  for (let turn = 0; turn < 8; turn += 1) await Promise.resolve();
  return { engine, api, db, rows, navigatorState };
}

describe('manual sync outcome reporting', () => {
  it('returns the accepted and rejected counts of the completed run', async () => {
    const { engine, navigatorState } = await createHarness();
    navigatorState.onLine = true;
    const result = await engine.requestSync('manual');
    expect(result).toMatchObject({ ok: true, status: 'done', synced: 1, rejected: 0, pending: 0 });
  });

  it('reports rejected records and still-pending records separately', async () => {
    const { engine, db, rows, navigatorState } = await createHarness();
    navigatorState.onLine = true;
    db.applySyncResults.mockImplementationOnce(async () => {
      rows[0].status = 'rejected';
      return { synced: 0, rejected: 1, pending: 0 };
    });
    const rejected = await engine.requestSync('manual');
    expect(rejected).toMatchObject({ ok: true, status: 'done', synced: 0, rejected: 1, pending: 0 });

    const second = await createHarness();
    second.navigatorState.onLine = true;
    second.db.applySyncResults.mockImplementationOnce(async () => {
      second.rows[0].status = 'pending';
      return { synced: 0, rejected: 0, pending: 1 };
    });
    const pending = await second.engine.requestSync('manual');
    expect(pending).toMatchObject({ ok: true, status: 'done', synced: 0, rejected: 0, pending: 1 });
  });

  it('applies only the first receipt for a submitted record and ignores foreign receipts', async () => {
    const { engine, api, db, rows, navigatorState } = await createHarness();
    api.postSync.mockImplementationOnce(async (batch) => ({ results: [
      { client_uuid: batch.records[0].client_uuid, status: 'synced', server_id: 17 },
      { client_uuid: batch.records[0].client_uuid, status: 'rejected', error_code: 'CONFLICT' },
      { client_uuid: 'another-queue-record', status: 'synced', server_id: 99 },
    ] }));
    navigatorState.onLine = true;
    await engine.requestSync('manual');
    expect(db.applySyncResults).toHaveBeenCalledWith([
      expect.objectContaining({ client_uuid: rows[0].client_uuid, status: 'synced', server_id: 17 }),
    ]);
    expect(rows[0].status).toBe('synced');
  });

  it('reports an expired session as auth instead of success', async () => {
    const { engine, navigatorState } = await createHarness({
      session: { ok: false, authRequired: true, message: 'نشست منقضی شد' },
    });
    navigatorState.onLine = true;
    const result = await engine.requestSync('manual');
    expect(result).toMatchObject({ ok: false, status: 'auth', message: 'نشست منقضی شد' });
  });

  it('reports a local database failure as an error with the operator message', async () => {
    const { engine, db, navigatorState } = await createHarness();
    navigatorState.onLine = true;
    db.claimBatch.mockRejectedValueOnce(new Error('ذخیره‌سازی محلی انجام نشد'));
    const result = await engine.requestSync('manual');
    expect(result).toMatchObject({ ok: false, status: 'error', message: 'ذخیره‌سازی محلی انجام نشد' });
  });
});
