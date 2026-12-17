import { describe, expect, it } from 'vitest';
import {
  buildRollPayload,
  buildSyncBatch,
  canonicalJson,
  isValidJalaliDate,
  payloadHashOf,
  sha256HexFallback,
} from '../src/sync/protocol.js';

describe('offline sync protocol', () => {
  it('canonicalizes object key order before hashing', async () => {
    expect(canonicalJson({ b: 2, a: 1 })).toBe('{"a":1,"b":2}');
    expect(await payloadHashOf({ b: 2, a: 1 })).toBe(await payloadHashOf({ a: 1, b: 2 }));
    expect(sha256HexFallback('abc')).toBe('ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad');
  });

  it('normalizes a roll payload and preserves valid Jalali dates', () => {
    const payload = buildRollPayload({ tarikh: '1405/09/26', kala_id: '12', metr: '100.5', weight: '41.12' });
    expect(payload.tarikh).toBe('1405/09/26');
    expect(payload.kala_id).toBe(12);
    expect(payload.metr).toBe(100.5);
    expect(isValidJalaliDate(payload.tarikh)).toBe(true);
  });

  it('builds a bounded sync envelope with a batch id', () => {
    const batch = buildSyncBatch({ deviceId: 'device-1', appVersion: '1.0.0', batchId: 'batch-1', records: [{ client_uuid: 'u1' }] });
    expect(batch).toMatchObject({ device_id: 'device-1', app_version: '1.0.0', batch_id: 'batch-1' });
    expect(batch.records).toHaveLength(1);
  });
});
