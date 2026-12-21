import { afterAll, beforeAll, describe, expect, it, vi } from 'vitest';

vi.mock('@sqlite.org/sqlite-wasm', async (importOriginal) => {
  const { default: initialize } = await importOriginal();
  return { default: () => initialize() };
});

describe('user C fallback persistence failure', () => {
  const responses = new Map();
  const snapshots = new Map();
  let requestId = 0;
  let worker;
  let failNextWrite = false;
  let warning;
  const draft = {
    machine: '5', kala_id: 12, kala: 'پارچه آزمایشی', metr: 100, weight: 41,
    ham_pod: 'پود آزمایشی', ham_chelle: 'چله آزمایشی', shom_chelle: '200', chelle_id: 21,
    tar_percent: 60, pod_percent: 40, tarikh: '1405/09/27',
  };

  const indexedDb = {
    open() {
      const request = {};
      queueMicrotask(() => {
        request.result = {
          objectStoreNames: { contains: () => true },
          transaction() {
            const transaction = {
              objectStore: () => ({
                get(key) {
                  const read = {};
                  queueMicrotask(() => {
                    read.result = snapshots.get(key)?.slice();
                    read.onsuccess?.();
                  });
                  return read;
                },
                put(value, key) {
                  queueMicrotask(() => {
                    if (failNextWrite) {
                      failNextWrite = false;
                      transaction.error = new Error('injected IndexedDB quota failure');
                      transaction.onerror?.();
                      return;
                    }
                    snapshots.set(key, value.slice());
                    transaction.oncomplete?.();
                  });
                },
              }),
            };
            return transaction;
          },
        };
        request.onsuccess?.();
      });
      return request;
    },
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
    vi.stubGlobal('indexedDB', indexedDb);
    warning = vi.spyOn(console, 'warn').mockImplementation(() => {});
    await import('../src/db/db.worker.js');
    expect((await rpc('init')).storageMode).toBe('memory-idb');
    await rpc('replaceRefSnapshot', [{ chelles: [{
      ...draft, warp_balance: 500, weft_balance: 500,
      pod_options: [{ hambaft: draft.ham_pod, available: 500 }],
    }] }]);
    await rpc('ensureLocalLease', [{
      lease_id: 'persistence-fault-test', device_id: 'isolated-user-c',
      start_code: 700, end_code: 799, next_code: 700,
    }]);
  }, 60000);

  afterAll(() => {
    warning?.mockRestore();
    vi.unstubAllGlobals();
  });

  it('rolls back an unpersisted submission so retry keeps one roll and one code', async () => {
    const savedBefore = snapshots.get('snapshot').slice();
    failNextWrite = true;
    await expect(rpc('allocateCodeAndEnqueue', [draft])).rejects.toMatchObject({ code: 'DB_ERROR' });
    expect(snapshots.get('snapshot')).toEqual(savedBefore);
    expect((await rpc('outboxCounts')).pending).toBe(0);
    expect((await rpc('getActiveLease')).next_code).toBe(700);

    const retried = await rpc('allocateCodeAndEnqueue', [draft]);
    expect(retried).toMatchObject({ ok: true, roll_code: 700 });
    expect((await rpc('outboxCounts')).pending).toBe(1);
    expect((await rpc('getActiveLease')).next_code).toBe(701);
  }, 60000);
});
