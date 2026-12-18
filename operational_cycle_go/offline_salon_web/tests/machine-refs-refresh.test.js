import { describe, expect, it, vi } from 'vitest';
import { createMachineRefsRefresher } from '../src/ui/machineRefsRefresh.js';

describe('machine reference auto refresh', () => {
  it('fetches fresh references on demand and notifies the form only on success', async () => {
    const sync = { refreshBootstrap: vi.fn().mockResolvedValue(true) };
    const onRefreshed = vi.fn();
    const refresher = createMachineRefsRefresher({ sync, onRefreshed, isOnline: () => true });

    await expect(refresher.refresh()).resolves.toBe(true);
    expect(sync.refreshBootstrap).toHaveBeenCalledTimes(1);
    expect(onRefreshed).toHaveBeenCalledTimes(1);

    sync.refreshBootstrap.mockResolvedValueOnce(false);
    await expect(refresher.refresh()).resolves.toBe(false);
    expect(onRefreshed).toHaveBeenCalledTimes(1);

    sync.refreshBootstrap.mockRejectedValueOnce(new Error('network'));
    await expect(refresher.refresh()).resolves.toBe(false);
    expect(onRefreshed).toHaveBeenCalledTimes(1);
  });

  it('does nothing offline, without a sync engine, or without bootstrap support', async () => {
    const offlineSync = { refreshBootstrap: vi.fn().mockResolvedValue(true) };
    const offline = createMachineRefsRefresher({ sync: offlineSync, isOnline: () => false });
    await expect(offline.refresh()).resolves.toBe(false);
    expect(offlineSync.refreshBootstrap).not.toHaveBeenCalled();

    const missing = createMachineRefsRefresher({ isOnline: () => true });
    await expect(missing.refresh()).resolves.toBe(false);

    const unsupported = createMachineRefsRefresher({ sync: {}, isOnline: () => true });
    await expect(unsupported.refresh()).resolves.toBe(false);
  });

  it('coalesces concurrent triggers into one in-flight fetch', async () => {
    let release;
    const sync = {
      refreshBootstrap: vi.fn(() => new Promise((resolve) => { release = resolve; })),
    };
    const onRefreshed = vi.fn();
    const refresher = createMachineRefsRefresher({ sync, onRefreshed, isOnline: () => true });

    const first = refresher.refresh();
    expect(refresher.isPending()).toBe(true);
    const second = refresher.refresh();
    expect(sync.refreshBootstrap).toHaveBeenCalledTimes(1);

    release(true);
    await expect(first).resolves.toBe(true);
    await expect(second).resolves.toBe(true);
    await vi.waitFor(() => expect(onRefreshed).toHaveBeenCalledTimes(1));
    expect(sync.refreshBootstrap).toHaveBeenCalledTimes(1);
    expect(refresher.isPending()).toBe(false);
  });
});
