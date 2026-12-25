import { beforeEach, afterEach, describe, expect, it, vi } from 'vitest';
import { createSessionLifecycle } from '../src/sessionLifecycle.js';

function fixture(extra = {}) {
  const network = Object.assign(new EventTarget(), { navigator: { onLine: true } });
  const page = Object.assign(new EventTarget(), { visibilityState: 'visible' });
  const api = {
    postPresence: vi.fn().mockResolvedValue({ success: true, pause: false }),
    postSync: vi.fn().mockResolvedValue({ success: true }),
    getSession: vi.fn().mockResolvedValue({ ok: true, user: { username: 'operator' } }),
    requestCodeLease: vi.fn(), fetchBootstrap: vi.fn(),
  };
  const onPause = vi.fn();
  const onStart = vi.fn();
  const lifecycle = createSessionLifecycle({ network, page, api, onPause, onStart, deviceId: 'device-01', ...extra });
  return { ...lifecycle, network, page, api, onPause, onStart };
}

describe('offline salon ownership heartbeat', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it('uses one heartbeat timer and keeps a pause until explicit reopening with a new ID', async () => {
    const { authenticate, api, syncApi, onStart, onPause, network } = fixture();
    authenticate({ username: 'operator' });
    authenticate({ username: 'operator' });
    const first = api.postPresence.mock.calls[0][0];
    expect(first).toMatchObject({ device_id: 'device-01', username: 'operator', action: 'heartbeat' });
    await vi.advanceTimersByTimeAsync(29000);
    expect(api.postPresence).toHaveBeenCalledTimes(1);
    api.postPresence.mockResolvedValueOnce({ success: true, pause: true });
    await vi.advanceTimersByTimeAsync(1000);
    expect(onPause).toHaveBeenCalledTimes(1);
    expect(api.postPresence).toHaveBeenLastCalledWith({ ...first, action: 'close' });
    await expect(syncApi.postSync({})).rejects.toThrow();
    network.dispatchEvent(new Event('online'));
    await vi.advanceTimersByTimeAsync(90000);
    expect(api.postPresence).toHaveBeenCalledTimes(3);
    expect(api.postSync).not.toHaveBeenCalled();
    onPause.mock.calls[0][0]();
    expect(onStart).toHaveBeenCalledTimes(2);
    expect(api.postPresence.mock.calls[3][0].session_id).not.toBe(first.session_id);
    await syncApi.postSync({});
    expect(api.postSync).toHaveBeenCalledTimes(1);
  });

  it('checks for pause before allocating codes on reconnect', async () => {
    const { authenticate, network, api, syncApi, onPause } = fixture();
    network.navigator.onLine = false;
    authenticate({ username: 'operator' });
    expect(api.postPresence).not.toHaveBeenCalled();
    api.postPresence.mockResolvedValueOnce({ success: true, pause: true });
    network.navigator.onLine = true;
    network.dispatchEvent(new Event('online'));
    await expect(syncApi.requestCodeLease({})).rejects.toThrow();
    expect(api.requestCodeLease).not.toHaveBeenCalled();
    expect(onPause).toHaveBeenCalledTimes(1);
  });

  it('ignores late pause replies from a previous page and does not renew a closed page', async () => {
    const { authenticate, network, api, syncApi, onPause } = fixture();
    let finish;
    api.postPresence.mockReturnValueOnce(new Promise(resolve => { finish = resolve; }));
    authenticate({ username: 'operator' });
    network.dispatchEvent(new Event('pagehide'));
    await vi.advanceTimersByTimeAsync(65000);
    expect(api.postPresence).toHaveBeenCalledTimes(2);
    network.dispatchEvent(Object.assign(new Event('pageshow'), { persisted: true }));
    finish({ success: true, pause: true });
    await syncApi.postSync({});
    expect(onPause).not.toHaveBeenCalled();
    expect(api.postSync).toHaveBeenCalledTimes(1);
  });

  it('does not sync a different operator’s queue or send without presence confirmation', async () => {
    const { authenticate, api, syncApi } = fixture();
    api.postPresence.mockRejectedValue(new Error('offline'));
    authenticate({ username: 'operator' });
    await expect(syncApi.postSync({})).rejects.toThrow();
    expect(api.postSync).not.toHaveBeenCalled();
    api.getSession.mockResolvedValue({ ok: true, user: { username: 'other' } });
    await expect(syncApi.getSession()).resolves.toMatchObject({ ok: false, authRequired: true });
  });

  it('reports the local queue snapshot on heartbeat and keeps the last snapshot on read failure', async () => {
    const getQueueSummary = vi.fn()
      .mockResolvedValueOnce({ pending: 2, sending: 1, rejected: 3 })
      .mockRejectedValueOnce(new Error('db unavailable'));
    const { authenticate, api } = fixture({ getQueueSummary });
    authenticate({ username: 'operator' });
    await vi.advanceTimersByTimeAsync(0);
    expect(api.postPresence.mock.calls[0][0]).toMatchObject({
      action: 'heartbeat', queue_pending: 2, queue_sending: 1, queue_rejected: 3,
    });
    await vi.advanceTimersByTimeAsync(30000);
    expect(api.postPresence.mock.calls[1][0]).toMatchObject({
      action: 'heartbeat', queue_pending: 2, queue_sending: 1, queue_rejected: 3,
    });
  });
});
