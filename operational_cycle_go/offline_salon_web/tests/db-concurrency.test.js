import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest';

vi.mock('@sqlite.org/sqlite-wasm', async (importOriginal) => {
  const { default: initialize } = await importOriginal();
  return { default: () => initialize() };
});

describe('SQLite worker concurrent requests', () => {
  const responses = new Map();
  let requestId = 0;
  let worker;
  let warning;
  const draft = {
    machine: '5', kala_id: 12, kala: 'پارچه', metr: 100, weight: 41,
    ham_pod: 'پود', ham_chelle: 'چله', shom_chelle: '200',
    tar_percent: 60, pod_percent: 40, tarikh: '1405/09/27',
  };

  function rpc(op, args = []) {
    const id = ++requestId;
    return new Promise((resolve, reject) => {
      responses.set(id, { resolve, reject });
      worker.onmessage({ data: { id, op, args } });
    });
  }

  beforeAll(async () => {
    worker = {
      postMessage(message) {
        const response = responses.get(message.id);
        responses.delete(message.id);
        if (message.ok) response.resolve(message.result);
        else response.reject(Object.assign(new Error(message.error.message), message.error));
      },
    };
    vi.stubGlobal('self', worker);
    vi.stubGlobal('indexedDB', undefined);
    warning = vi.spyOn(console, 'warn').mockImplementation(() => {});
    await import('../src/db/db.worker.js');
    const initialized = await rpc('init');
    expect(initialized.storageMode).toBe('memory');
    await rpc('ensureLocalLease', [{
      lease_id: 'concurrency-test', device_id: 'isolated-test-device',
      start_code: 100, end_code: 199, next_code: 100,
    }]);
  }, 60000);

  afterAll(() => {
    warning?.mockRestore();
    vi.unstubAllGlobals();
  });

  it('allocates distinct codes for four simultaneous submissions', async () => {
    const results = await Promise.all(Array.from({ length: 4 }, () => rpc('allocateCodeAndEnqueue', [draft])));
    expect(results.every((result) => result.ok)).toBe(true);
    expect(results.map((result) => result.roll_code).sort()).toEqual([100, 101, 102, 103]);
    const counts = await rpc('outboxCounts');
    expect(counts.pending).toBe(4);
    const lease = await rpc('getActiveLease');
    expect(lease.next_code).toBe(104);
  }, 60000);

  it('accepts only one replacement when four requests resubmit the same rejection', async () => {
    const old = await rpc('allocateCodeAndEnqueue', [draft]);
    await rpc('applySyncResults', [[{
      client_uuid: old.client_uuid, status: 'rejected', error_code: 'VALIDATION_FAILED',
    }]]);
    const results = await Promise.all(Array.from({ length: 4 }, () => rpc('resubmitRejected', [old.client_uuid, draft])));
    expect(results.filter((result) => result.ok)).toHaveLength(1);
    expect(results.filter((result) => result.code === 'NOT_REJECTED')).toHaveLength(3);
    const counts = await rpc('outboxCounts');
    expect(counts.pending).toBe(5);
    expect(counts.total).toBe(6);
    const replacements = await rpc('claimBatch', [50]);
    expect(replacements.filter((row) => row.roll_code === old.roll_code)).toHaveLength(1);
    const repeated = await rpc('resubmitRejected', [old.client_uuid, draft]);
    expect(repeated).toMatchObject({ ok: false, code: 'NOT_REJECTED' });
  }, 60000);

  it('allocates only when the caller expects the current next code', async () => {
    const before = await rpc('getActiveLease');
    const stale = await rpc('allocateCodeAndEnqueue', [draft, before.next_code - 1]);
    expect(stale).toMatchObject({ ok: false, code: 'LEASE_CHANGED' });
    const invalid = await rpc('allocateCodeAndEnqueue', [draft, 'abc']);
    expect(invalid).toMatchObject({ ok: false, code: 'VALIDATION_FAILED' });
    const unchanged = await rpc('getActiveLease');
    expect(unchanged.next_code).toBe(before.next_code);

    const ok = await rpc('allocateCodeAndEnqueue', [draft, before.next_code]);
    expect(ok).toMatchObject({ ok: true, roll_code: before.next_code });
    const after = await rpc('getActiveLease');
    expect(after.next_code).toBe(before.next_code + 1);
  }, 60000);
});
