/* Refreshes reference data from the server when the operator enters a machine
 * number, so the beam list, the weft hambaft options («هم‌بافت نخ پود») and the
 * machine's previous roll reflect the latest server state without pressing
 * «همگام‌سازی اکنون». Offline, or when the sync engine is unavailable, the
 * local snapshot stays in use. Concurrent calls share one in-flight fetch
 * because bootstrap always returns the full snapshot for every machine. */

export function createMachineRefsRefresher({ sync, onRefreshed, isOnline } = {}) {
  let running = null;

  function online() {
    if (typeof isOnline === 'function') return Boolean(isOnline());
    return typeof navigator === 'undefined' || navigator.onLine !== false;
  }

  function refresh() {
    if (!sync || typeof sync.refreshBootstrap !== 'function' || !online()) return Promise.resolve(false);
    if (running) return running;
    running = (async () => {
      let ok = false;
      try {
        ok = await sync.refreshBootstrap();
      } catch (err) {
        ok = false;
      }
      if (ok && typeof onRefreshed === 'function') {
        try {
          await onRefreshed();
        } catch (err) {
          /* keep the locally loaded references */
        }
      }
      return ok;
    })();
    return running.finally(() => {
      running = null;
    });
  }

  return { refresh, isPending: () => Boolean(running) };
}

export default createMachineRefsRefresher;
