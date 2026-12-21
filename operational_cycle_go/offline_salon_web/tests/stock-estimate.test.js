import { describe, expect, it } from 'vitest';
import { estimateStock, stockError } from '../src/ui/stockEstimate.js';

const snapshotLoadedAt = '2026-12-20T10:00:00Z';
const chelle = { chelle_id: 21, machine: '5', shom_chelle: '201', warp_balance: 100, weft_balance: 20 };
const roll = { chelle_id: 21, machine: '5', weight: 8, tar_percent: 50, pod_percent: 50, ham_pod: 'W1', captured_at: '2026-12-19T10:00:00Z' };

describe('offline machine stock after refreshing origin references', () => {
  it('shares warp on a transferred beam and charges only the assigned machine and weft batch', () => {
    const context = { chelle, snapshotLoadedAt, rolls: [
      { ...roll, machine: '15', status: 'pending' },
      { ...roll, machine: '۵.۰', status: 'sending', ham_pod: 'W2' },
    ], podOptions: [
      { machine: '15', hambaft: 'W1', available: 110 },
      { machine: '5', hambaft: 'W1', available: 7.30 },
      { machine: '5', hambaft: 'W2', available: 12.70 },
    ] };
    const result = estimateStock(context);
    expect(result.warpRemaining).toBe(92);
    expect(result.weftRemaining).toBe(16);
    expect(result.pod.map(option => option.available)).toEqual([7.3, 8.7]);
    const payload = { ...roll, shom_chelle: '201', weight: 20 };
    expect(stockError(payload, context).code).toBe('STOCK_INSUFFICIENT');
    expect(stockError({ ...payload, machine: '15' }, context).code).toBe('CHELLE_MISMATCH');
  });

  it('rounds each consumed share to the hundredth before summing as on the server', () => {
    const result = estimateStock({ chelle, rolls: Array(4).fill({ ...roll, weight: 1.008, status: 'pending' }) });
    expect(result.warpRemaining).toBe(98);
    expect(result.weftRemaining).toBe(18);
  });

  it.each(['pending', 'sending'])('keeps older %s consumption after refreshing the snapshot', status => {
    const result = estimateStock({ chelle, snapshotLoadedAt, rolls: [{ ...roll, status }], podOptions: [{ hambaft: 'W1', available: 20 }] });
    expect(result.warpRemaining).toBe(96);
    expect(result.weftRemaining).toBe(16);
    expect(result.pod[0].available).toBe(16);
  });

  it('counts an old capture acknowledged after the snapshot until the next refresh', () => {
    const result = estimateStock({ chelle, snapshotLoadedAt, rolls: [{ ...roll, status: 'synced', synced_at: '2026-12-20T10:01:00Z' }] });
    expect(result.weftRemaining).toBe(16);
  });

  it('does not count synchronized consumption already included in the snapshot', () => {
    const result = estimateStock({ chelle, snapshotLoadedAt, rolls: [{ ...roll, status: 'synced', synced_at: '2026-12-20T09:59:00Z' }] });
    expect(result.weftRemaining).toBe(20);
  });

  it('counts consumption conservatively if the acknowledgement timestamp is missing', () => {
    const result = estimateStock({ chelle, snapshotLoadedAt, rolls: [{ ...roll, status: 'synced', captured_at: '' }] });
    expect(result.weftRemaining).toBe(16);
  });

  it('excludes other beams and rejected records and disables an exhausted batch', () => {
    const result = estimateStock({ chelle, snapshotLoadedAt, rolls: [
      { ...roll, status: 'pending' },
      { ...roll, status: 'pending', chelle_id: 22 },
      { ...roll, status: 'rejected' },
    ], podOptions: [{ hambaft: 'W1', available: 4 }] });
    expect(result.weftRemaining).toBe(16);
    expect(result.pod[0]).toEqual({ hambaft: 'W1', available: 0, selectable: false });
  });
});
