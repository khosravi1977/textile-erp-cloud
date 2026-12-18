import { afterEach, describe, expect, it, vi } from 'vitest';
import { createSyncEngine } from '../src/sync/syncEngine.js';
import { buildRollPayload, canonicalJson, payloadHashOf } from '../src/sync/protocol.js';

const engines = [];

afterEach(() => {
  for (const engine of engines.splice(0)) engine.stop();
  vi.unstubAllGlobals();
});

function createSharedServer() {
  const receipts = new Map();
  const batches = [];
  const lostResponses = new Set(['isolated-device-2']);
  let activeRequests = 0;
  let maximumConcurrentRequests = 0;
  let firstWaveArrivals = 0;
  let releaseFirstWave;
  const firstWave = new Promise((resolve) => { releaseFirstWave = resolve; });
  const api = {
    getSession: vi.fn(async () => ({ ok: true, user: { username: 'isolated-test-user' } })),
    requestCodeLease: vi.fn(async () => ({})),
    fetchBootstrap: vi.fn(async (deviceId) => ({
      snapshot_version: `updated-${deviceId}`,
      products: [{ id: 100, name: `product-for-${deviceId}` }],
      leases: [],
    })),
    postSync: vi.fn(async (batch) => {
      batches.push(JSON.parse(canonicalJson(batch)));
      activeRequests += 1;
      maximumConcurrentRequests = Math.max(maximumConcurrentRequests, activeRequests);
      if (firstWaveArrivals < 4) {
        firstWaveArrivals += 1;
        if (firstWaveArrivals === 4) releaseFirstWave();
        await firstWave;
      }
      try {
        const results = batch.records.map((record) => {
          const accepted = receipts.get(record.client_uuid);
          if (accepted) {
            expect(accepted.deviceId).toBe(batch.device_id);
            expect(accepted.record).toEqual(record);
          } else {
            receipts.set(record.client_uuid, {
              deviceId: batch.device_id,
              serverId: receipts.size + 1,
              record: JSON.parse(canonicalJson(record)),
            });
          }
          return {
            client_uuid: record.client_uuid,
            status: 'synced',
            server_id: receipts.get(record.client_uuid).serverId,
          };
        });
        if (lostResponses.delete(batch.device_id)) {
          throw Object.assign(new Error('Isolated response loss after acceptance'), { kind: 'network' });
        }
        return { results };
      } finally {
        activeRequests -= 1;
      }
    }),
  };
  return { api, receipts, batches, maximumConcurrency: () => maximumConcurrentRequests };
}

function createDevice(deviceNumber, api) {
  const deviceId = `isolated-device-${deviceNumber}`;
  const firstCode = 100000 + deviceNumber * 1000;
  const lease = {
    lease_id: `lease-${deviceId}`, start_code: firstCode,
    next_code: firstCode, end_code: firstCode + 999,
  };
  const rows = [];
  const meta = new Map();
  const refs = { snapshot_version: `initial-${deviceId}`, products: [] };
  const db = {
    getMeta: vi.fn(async (key) => meta.get(key)),
    setMeta: vi.fn(async (key, value) => meta.set(key, value)),
    setLastUser: vi.fn(async () => {}),
    getRefSnapshotMeta: vi.fn(async () => ({
      deviceId, storageMode: 'isolated-test',
      snapshotVersion: refs.snapshot_version,
      snapshotLoadedAt: new Date().toISOString(),
    })),
    getActiveLease: vi.fn(async () => ({ ...lease })),
    ensureLocalLease: vi.fn(async () => {}),
    replaceRefSnapshot: vi.fn(async (snapshot) => {
      refs.snapshot_version = snapshot.snapshot_version;
      refs.products = snapshot.products.map((product) => ({ ...product }));
    }),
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
        if (!row || result.status !== 'synced') continue;
        row.status = 'synced';
        row.server_id = result.server_id;
        synced += 1;
      }
      return { synced, rejected: 0, pending: 0 };
    }),
    outboxCounts: vi.fn(async () => ({ pending: rows.filter((row) => row.status === 'pending').length })),
    appendSyncLog: vi.fn(async () => {}),
  };
  const engine = createSyncEngine({
    api, db, dbInfo: { deviceId, storageMode: 'isolated-test' },
    config: {
      APP_VERSION: 'isolated-multidevice-test', SYNC_LOCK: `sync-${deviceId}`,
      SYNC_INTERVAL_MS: 600000, SNAPSHOT_STALE_MS: 600000,
      LEASE_LOW_WATER: 5, BATCH_LIMIT: 25, MAX_BATCHES_PER_RUN: 4,
    },
  });
  engines.push(engine);
  async function capture(sequence) {
    const payload = buildRollPayload({
      machine: String(deviceNumber), kala_id: deviceNumber, kala: `کالای آزمایشی ${deviceNumber}`,
      metr: 100 + sequence, weight: 40 + sequence, chelle_id: deviceNumber,
      shom_chelle: String(20000 + deviceNumber), ham_chelle: `تار ${deviceNumber}`,
      ham_pod: `پود ${deviceNumber}`, tar_percent: 60, pod_percent: 40,
      formula_confirmed: true, tarikh: '1405/09/27',
    });
    const payloadHash = await payloadHashOf(payload);
    const rollCode = lease.next_code++;
    rows.push({
      id: rows.length + 1, client_uuid: `${deviceId}-record-${rollCode}`,
      entity_type: 'production_roll', roll_code: rollCode, lease_id: lease.lease_id,
      payload_json: canonicalJson(payload), payload_hash: payloadHash,
      created_at: '2026-12-18T00:00:00.000Z', status: 'pending',
    });
  }
  return { deviceId, lease, rows, refs, db, engine, capture };
}

async function createFourDevices() {
  const navigatorState = {
    onLine: false,
    locks: { request: vi.fn(async (name, _options, callback) => callback({ name })) },
  };
  vi.stubGlobal('navigator', navigatorState);
  vi.stubGlobal('BroadcastChannel', undefined);
  const server = createSharedServer();
  const devices = Array.from({ length: 4 }, (_, index) => createDevice(index + 1, server.api));
  for (const device of devices) device.engine.start();
  for (let turn = 0; turn < 12; turn += 1) await Promise.resolve();
  return { devices, server, navigatorState };
}

describe('user D: four isolated device sync engines against a simulated shared server', () => {
  it('preserves twelve offline captures and retries a lost response without changing record identity', async () => {
    const { devices, server, navigatorState } = await createFourDevices();
    await Promise.all(devices.map(async (device) => {
      await Promise.all([1, 2, 3].map((sequence) => device.capture(sequence)));
      await expect(device.engine.requestSync('manual')).resolves.toEqual({ skipped: 'offline' });
    }));
    expect(server.api.postSync).not.toHaveBeenCalled();
    expect(server.api.getSession).not.toHaveBeenCalled();
    const originalRecords = devices.flatMap((device) => device.rows.map((row) => ({ ...row })));
    expect(new Set(originalRecords.map((row) => row.roll_code)).size).toBe(12);
    expect(new Set(originalRecords.map((row) => row.client_uuid)).size).toBe(12);
    navigatorState.onLine = true;
    await Promise.all(devices.map((device) => device.engine.requestSync('manual')));
    expect(server.maximumConcurrency()).toBe(4);
    expect(server.receipts.size).toBe(12);
    expect(devices[1].rows.every((row) => row.status === 'pending')).toBe(true);
    expect(devices.filter((device) => device !== devices[1]).every((device) => device.rows.every((row) => row.status === 'synced'))).toBe(true);
    await devices[1].engine.requestSync('manual');
    expect(server.api.postSync).toHaveBeenCalledTimes(5);
    expect(server.receipts.size).toBe(12);
    expect(server.batches.filter((batch) => batch.device_id === devices[1].deviceId).map((batch) => batch.records)[1]).toEqual(
      server.batches.find((batch) => batch.device_id === devices[1].deviceId).records
    );
    for (const device of devices) {
      expect(device.rows.every((row) => row.status === 'synced')).toBe(true);
      expect(device.engine.getState()).toMatchObject({ running: false, lastError: null });
      for (const row of device.rows) {
        const original = originalRecords.find((record) => record.client_uuid === row.client_uuid);
        expect(row.roll_code).toBe(original.roll_code);
        expect(row.payload_hash).toBe(original.payload_hash);
        expect(row.payload_json).toBe(original.payload_json);
        expect(row.roll_code).toBeGreaterThanOrEqual(device.lease.start_code);
        expect(row.roll_code).toBeLessThanOrEqual(device.lease.end_code);
        expect(server.receipts.get(row.client_uuid).deviceId).toBe(device.deviceId);
      }
    }
  });

  it('keeps reference snapshots, leases and queues independent when all four devices refresh together', async () => {
    const { devices, server, navigatorState } = await createFourDevices();
    navigatorState.onLine = true;
    await expect(Promise.all(devices.map((device) => device.engine.refreshBootstrap()))).resolves.toEqual([true, true, true, true]);
    expect(server.api.fetchBootstrap).toHaveBeenCalledTimes(4);
    for (const device of devices) {
      expect(device.refs.snapshot_version).toBe(`updated-${device.deviceId}`);
      expect(device.refs.products).toEqual([{ id: 100, name: `product-for-${device.deviceId}` }]);
      expect(device.db.replaceRefSnapshot).toHaveBeenCalledTimes(1);
      expect(device.rows).toEqual([]);
      expect(device.lease.lease_id).toBe(`lease-${device.deviceId}`);
    }
    expect(new Set(devices.map((device) => device.refs)).size).toBe(4);
    expect(new Set(devices.map((device) => device.rows)).size).toBe(4);
    expect(new Set(devices.map((device) => device.lease)).size).toBe(4);
    expect(server.api.postSync).not.toHaveBeenCalled();
  });
});
