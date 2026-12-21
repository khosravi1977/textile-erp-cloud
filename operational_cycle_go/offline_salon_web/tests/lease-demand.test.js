import { afterEach, describe, expect, it, vi } from 'vitest';
import { normalizeLeaseDemandCount, requestCodeLeaseForDemand } from '../src/ui/codeLeaseDemand.js';

describe('explicit offline code demand', () => {
  afterEach(() => vi.restoreAllMocks());

  it('defaults to one and accepts Persian digits inside the configured bound', () => {
    expect(normalizeLeaseDemandCount('1')).toBe(1);
    expect(normalizeLeaseDemandCount('۱۲')).toBe(12);
    expect(normalizeLeaseDemandCount('١٠٠')).toBe(100);
  });

  it('rejects blank, fractional, zero, and over-limit quantities', () => {
    for (const value of ['', '0', '1.5', '101']) {
      expect(() => normalizeLeaseDemandCount(value)).toThrow();
    }
  });

  it('coalesces simultaneous controls into one request and saves the returned lease', async () => {
    let resolveRequest;
    const requestCodeLease = vi.fn(() => new Promise(resolve => { resolveRequest = resolve; }));
    const lease = { lease_id: 'lease-1', start_code: 40, end_code: 40, next_code: 40 };
    const db = {
      getMeta: vi.fn().mockResolvedValue('device-one'),
      getActiveLease: vi.fn().mockResolvedValue(null),
      ensureLocalLease: vi.fn().mockResolvedValue(lease),
    };
    const first = requestCodeLeaseForDemand({ db, requestCodeLease, count: 1 });
    const second = requestCodeLeaseForDemand({ db, requestCodeLease, count: 9 });
    await vi.waitFor(() => expect(requestCodeLease).toHaveBeenCalledTimes(1));
    resolveRequest({ lease });
    await expect(Promise.all([first, second])).resolves.toEqual([lease, lease]);
    expect(requestCodeLease).toHaveBeenCalledWith(expect.objectContaining({ device_id: 'device-one', count: 1 }));
    expect(db.ensureLocalLease).toHaveBeenCalledTimes(1);
  });
});
