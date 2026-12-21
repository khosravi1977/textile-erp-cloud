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
    ham_pod: 'پود', ham_chelle: 'چله', shom_chelle: '200', chelle_id: 21,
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
    await rpc('replaceRefSnapshot', [{ chelles: [{
      ...draft, warp_balance: 500, weft_balance: 500,
      pod_options: [{ hambaft: draft.ham_pod, available: 500 }],
    }] }]);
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

  it('keeps the next Excel code and rejected original when stock runs out', async () => {
    const record = { ...draft, machine: '13', chelle_id: 9, shom_chelle: '3713', ham_pod: '85160',
      weight: 20, tar_percent: 40, pod_percent: 60 };
    const snapshot = (warp, weft) => rpc('replaceRefSnapshot', [{ chelles: [{
      ...record, warp_balance: warp, weft_balance: weft,
      pod_options: [{ hambaft: record.ham_pod, available: weft }],
    }] }]);
    const before = await rpc('getActiveLease');
    await snapshot(6.13, 143.55);
    const blocked = await rpc('allocateCodeAndEnqueue', [record, before.next_code]);
    expect(blocked).toMatchObject({ ok: false, code: 'STOCK_INSUFFICIENT' });
    expect(blocked.message).toContain('6.130');
    expect(blocked.message).toContain('8.000');
    expect((await rpc('getActiveLease')).next_code).toBe(before.next_code);
    await snapshot(20, 12);
    const attempts = await Promise.all(Array.from({ length: 4 }, () => rpc('allocateCodeAndEnqueue', [record])));
    const accepted = attempts.filter((result) => result.ok);
    expect(accepted).toHaveLength(1);
    expect(attempts.filter((result) => result.code === 'STOCK_INSUFFICIENT')).toHaveLength(3);
    expect((await rpc('getActiveLease')).next_code).toBe(before.next_code + 1);
    const uuid = accepted[0].client_uuid;
    await rpc('applySyncResults', [[{ client_uuid: uuid, status: 'rejected', error_code: 'STOCK_INSUFFICIENT' }]]);
    await snapshot(20, 7.3);
    expect(await rpc('resubmitRejected', [uuid, record])).toMatchObject({ ok: false, code: 'STOCK_INSUFFICIENT' });
    await snapshot(20, 12);
    expect(await rpc('resubmitRejected', [uuid, record])).toMatchObject({ ok: true, roll_code: before.next_code });
    expect((await rpc('getActiveLease')).next_code).toBe(before.next_code + 1);
  }, 60000);
});
