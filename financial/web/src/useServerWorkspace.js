import { useCallback, useEffect, useRef, useState } from 'react';

import { mergeWorkspace3Way } from './workspaceMerge.js';

// Last-resort local copy of unsaved workspace changes, written when the page
// is being closed/refreshed. The PUT is a full-document save; if it is lost
// (refresh cancels the in-flight request, keepalive bodies over 64KB are
// rejected by the browser) the snapshot lets the next session offer an
// explicit recovery instead of silently dropping the accountant's work.
const PENDING_SNAPSHOT_KEY = 'textile-finance-pending-v1';
const PENDING_SNAPSHOT_MAX_AGE_MS = 3 * 24 * 60 * 60 * 1000;

const transientSaveError = error => {
  if (!error.status) return true;        // network failure / aborted request
  if (error.status === 401) return true; // token refresh keeps retrying while the portal session lives
  return error.status >= 500;
};

function useServerWorkspace(initialValue, enabled, writable = true, io = {}) {

  const { apiJSON, hasFinanceData } = io;

  const [value, setValue] = useState(initialValue);

  const [status, setStatus] = useState({ ready: false, saving: false, error: '', errorKind: '', revision: 0 });

  const [recovery, setRecovery] = useState(null);

  const loadedRef = useRef(false);

  const revisionRef = useRef(0);

  const valueRef = useRef(value);
  const dirtyRef = useRef(false);
  const committingRef = useRef(false);
  valueRef.current = value;

  const savingRef = useRef(false);

  const baseDocRef = useRef(null);

  const conflictAttemptsRef = useRef(0);

  const recoveryRef = useRef(null);
  const setTrackedRecovery = next => {
    recoveryRef.current = next;
    setRecovery(next);
  };

  const hasUnsavedChanges = () => loadedRef.current && JSON.stringify(valueRef.current) !== JSON.stringify(baseDocRef.current);

  const adoptServerState = next => {

    baseDocRef.current = next;

    conflictAttemptsRef.current = 0;

    setValue(next);

  };

  const writePendingSnapshot = () => {
    try {
      if (!loadedRef.current || !hasUnsavedChanges()) { localStorage.removeItem(PENDING_SNAPSHOT_KEY); return; }
      localStorage.setItem(PENDING_SNAPSHOT_KEY, JSON.stringify({ state: valueRef.current, base: baseDocRef.current, revision: revisionRef.current, savedAt: Date.now() }));
    } catch {}
  };

  const detectPendingSnapshotRecovery = serverValue => {
    try {
      const raw = localStorage.getItem(PENDING_SNAPSHOT_KEY);
      if (!raw) return;
      const snapshot = JSON.parse(raw);
      if (!snapshot || !snapshot.state || typeof snapshot.state !== 'object') { localStorage.removeItem(PENDING_SNAPSHOT_KEY); return; }
      if (Date.now() - Number(snapshot.savedAt || 0) > PENDING_SNAPSHOT_MAX_AGE_MS) { localStorage.removeItem(PENDING_SNAPSHOT_KEY); return; }
      const base = snapshot.base && typeof snapshot.base === 'object' ? snapshot.base : serverValue;
      const merged = mergeWorkspace3Way(base, serverValue, snapshot.state);
      if (JSON.stringify(merged) === JSON.stringify(serverValue)) { localStorage.removeItem(PENDING_SNAPSHOT_KEY); return; }
      setTrackedRecovery({ state: merged, savedAt: Number(snapshot.savedAt || Date.now()) });
    } catch {
      localStorage.removeItem(PENDING_SNAPSHOT_KEY);
    }
  };

  const acceptRecovery = useCallback(() => {
    const current = recoveryRef.current;
    if (!current) return;
    setTrackedRecovery(null);
    // The user's live edits (if any) win over the recovered snapshot; on fields
    // they never touched, the recovered changes are applied.
    const merged = JSON.stringify(valueRef.current) === JSON.stringify(baseDocRef.current)
      ? current.state
      : mergeWorkspace3Way(baseDocRef.current, current.state, valueRef.current);
    setValue(merged);
  }, []);

  const discardRecovery = useCallback(() => {
    localStorage.removeItem(PENDING_SNAPSHOT_KEY);
    setTrackedRecovery(null);
  }, []);

  useEffect(() => {

    if (!enabled) {
      // Logout/teardown wipes the in-memory document; snapshot any unsaved
      // edits first so the next session can offer them for recovery.
      writePendingSnapshot();
      dirtyRef.current = false;
      loadedRef.current = false;

      revisionRef.current = 0;

      adoptServerState(initialValue);
      setTrackedRecovery(null);

      setStatus({ ready: false, saving: false, error: '', errorKind: '', revision: 0 });

      return;

    }

    let cancelled = false;

    setStatus(current => ({ ...current, ready: false, error: '', errorKind: '' }));

    apiJSON('/workspace')

      .then(document => {

        if (cancelled) return;

        const serverState = document.state && typeof document.state === 'object' ? document.state : {};

        let next = { ...initialValue, ...serverState };

        if (!hasFinanceData(next)) {

          try {

            const legacy = JSON.parse(localStorage.getItem('textile-finance-v3') || 'null');

            if (hasFinanceData(legacy)) next = { ...initialValue, ...legacy };

          } catch {}

        }

        revisionRef.current = Number(document.revision || 0);

        adoptServerState(next);

        loadedRef.current = true;

        setStatus({ ready: true, saving: false, error: '', errorKind: '', revision: revisionRef.current });

        detectPendingSnapshotRecovery(next);

      })

      .catch(error => {

        if (!cancelled) setStatus({ ready: false, saving: false, error: error.message || 'خطا در دریافت اطلاعات مالی', errorKind: 'transient', revision: 0 });

      });

    return () => { cancelled = true; };

  }, [enabled]);

  useEffect(() => {

    if (!enabled) return;

    const timer = window.setInterval(async () => {
      if (!loadedRef.current || dirtyRef.current || committingRef.current || savingRef.current) return;
      try {

        const document = await apiJSON('/workspace');
        if (dirtyRef.current || committingRef.current) return;
        const revision = Number(document.revision || 0);

        if (revision <= revisionRef.current) return;

        const serverState = { ...initialValue, ...(document.state || {}) };

        if (hasUnsavedChanges()) {

          const merged = mergeWorkspace3Way(baseDocRef.current, serverState, valueRef.current);

          revisionRef.current = revision;

          // Base on the fresh server state, keep the local delta unsaved: the
          // auto-save effect then persists it instead of treating it as saved.
          baseDocRef.current = serverState;
          conflictAttemptsRef.current = 0;
          setValue(merged);

          setStatus(current => ({ ...current, ready: true, error: '', errorKind: '', revision }));

          return;

        }

        revisionRef.current = revision;

        adoptServerState(serverState);

        setStatus({ ready: true, saving: false, error: '', errorKind: '', revision });

      } catch {}

    }, 10000);

    return () => window.clearInterval(timer);

  }, [enabled]);

  const debounceTimerRef = useRef(null);
  const retryTimerRef = useRef(null);
  const performSaveRef = useRef(() => {});
  const flushPendingSaveRef = useRef(() => {});
  const writePendingSnapshotRef = useRef(() => {});

  const scheduleRetry = (delay = 3000) => {
    if (retryTimerRef.current) return;
    retryTimerRef.current = setTimeout(() => {
      retryTimerRef.current = null;
      performSaveRef.current();
    }, delay);
  };

  const performSave = async ({ keepalive = false } = {}) => {
    if (!loadedRef.current || committingRef.current) return;
    while (savingRef.current) await new Promise(resolve => setTimeout(resolve, 100));
    if (!hasUnsavedChanges()) { dirtyRef.current = false; return; }
    savingRef.current = true;
    setStatus(current => ({ ...current, saving: true, error: '', errorKind: '' }));
    try {
      do {
        const sentValue = valueRef.current;
        const document = await apiJSON('/workspace', {
          method: 'PUT',
          keepalive,
          body: { state: sentValue, revision: revisionRef.current },
        });
        revisionRef.current = Number(document.revision || revisionRef.current);
        if (valueRef.current === sentValue) dirtyRef.current = false;
      } while (dirtyRef.current);
      localStorage.removeItem('textile-finance-v3');
      localStorage.removeItem(PENDING_SNAPSHOT_KEY);
      conflictAttemptsRef.current = 0;
      baseDocRef.current = valueRef.current;
      setStatus({ ready: true, saving: false, error: '', errorKind: '', revision: revisionRef.current });
    } catch (error) {
      if (error.status === 409 && error.data?.current) {
        const current = error.data.current;
        const serverState = current.state && typeof current.state === 'object' ? { ...initialValue, ...current.state } : { ...initialValue };
        const merged = mergeWorkspace3Way(baseDocRef.current, serverState, valueRef.current);
        revisionRef.current = Number(current.revision || 0);
        baseDocRef.current = serverState;
        conflictAttemptsRef.current += 1;
        if (conflictAttemptsRef.current <= 5) {
          setValue(merged);
          setStatus({ ready: true, saving: false, error: '', errorKind: '', revision: revisionRef.current });
        } else {
          setStatus(current => ({ ...current, ready: true, saving: false, error: 'ذخیره چند بار با تضاد نسخه مواجه شد؛ چند لحظه دیگر دوباره تلاش می‌شود.', errorKind: 'transient', revision: revisionRef.current }));
          scheduleRetry(5000);
        }
        return;
      }
      if (transientSaveError(error)) {
        setStatus(current => ({ ...current, ready: true, saving: false, error: error.message || 'ذخیره اطلاعات مالی ناموفق بود؛ به‌صورت خودکار دوباره تلاش می‌شود.', errorKind: 'transient' }));
        scheduleRetry(3000);
        return;
      }
      // The server rejected this document (validation, permissions, payload).
      // Retrying the exact same bytes cannot succeed, so stop the loop and
      // keep the work visibly unsaved — it must never look persisted.
      setStatus(current => ({ ...current, ready: true, saving: false, error: error.message || 'ذخیره اطلاعات مالی توسط سرور رد شد.', errorKind: 'permanent', revision: revisionRef.current }));
    } finally {
      savingRef.current = false;
    }
  };

  const flushPendingSave = ({ keepalive = false } = {}) => {
    if (debounceTimerRef.current) { clearTimeout(debounceTimerRef.current); debounceTimerRef.current = null; }
    return performSaveRef.current({ keepalive });
  };

  performSaveRef.current = performSave;
  flushPendingSaveRef.current = flushPendingSave;
  writePendingSnapshotRef.current = writePendingSnapshot;

  useEffect(() => {

    if (!enabled || !writable || !loadedRef.current) return;

    // Gate on a real diff against the last server-agreed state. Adopting
    // server state re-renders with a fresh object; the old skipSaveRef flag
    // could be left unconsumed and silently swallow the next user edit.
    if (!hasUnsavedChanges()) return;

    debounceTimerRef.current = setTimeout(() => {

      debounceTimerRef.current = null;

      performSaveRef.current();

    }, 120);

    return () => {

      if (debounceTimerRef.current) { clearTimeout(debounceTimerRef.current); debounceTimerRef.current = null; }

    };

  }, [enabled, writable, value]);

  useEffect(() => {

    if (!enabled) return;

    const onVisibility = () => {

      if (document.visibilityState === 'hidden') {
        writePendingSnapshotRef.current();
        flushPendingSaveRef.current();
      }

    };

    const onPageHide = () => {
      writePendingSnapshotRef.current();
      flushPendingSaveRef.current({ keepalive: true });
    };

    const onUnload = event => {

      if (!hasUnsavedChanges()) return;

      writePendingSnapshotRef.current();
      flushPendingSaveRef.current({ keepalive: true });

      event.preventDefault();

      event.returnValue = '';

    };

    document.addEventListener('visibilitychange', onVisibility);

    window.addEventListener('pagehide', onPageHide);
    window.addEventListener('beforeunload', onUnload);

    return () => {

      document.removeEventListener('visibilitychange', onVisibility);

      window.removeEventListener('pagehide', onPageHide);
      window.removeEventListener('beforeunload', onUnload);

    };

  }, [enabled]);

  const updateValue = useCallback(next => {
    setValue(current => {
      const updated = typeof next === 'function' ? next(current) : next;
      if (updated !== current) dirtyRef.current = true;
      return updated;
    });
  }, []);
  const reviewedSave = async (state, review = null) => {
    if (!loadedRef.current || !writable || dirtyRef.current || committingRef.current || savingRef.current || status.error) throw new Error('ابتدا ذخیره تغییرات جاری و تازه‌سازی اطلاعات را تکمیل کنید.');
    if (!review) return apiJSON('/supervisor/preview', { method: 'POST', body: { state, revision: revisionRef.current } });
    if (review.revision !== revisionRef.current) throw new Error('اطلاعات تغییر کرده است؛ بررسی دوباره لازم است.');
    committingRef.current = true;
    setStatus(current => ({ ...current, saving: true }));
    try {
      const document = await apiJSON('/supervisor/commit', { method: 'POST', body: { state, revision: review.revision, approval: review.approval } });
      revisionRef.current = Number(document.revision);
      const serverValue = { ...initialValue, ...(document.state || {}) };
      // Edits made while the commit was in flight are merged on top of the
      // committed state (never dropped); the auto-save effect persists the
      // delta right after. The base must follow the committed state so the
      // workspace is not permanently "unsaved" after every commit.
      const nextValue = hasUnsavedChanges() ? mergeWorkspace3Way(baseDocRef.current, serverValue, valueRef.current) : serverValue;
      baseDocRef.current = serverValue;
      setValue(nextValue);
      setStatus({ ready: true, saving: false, error: '', errorKind: '', revision: revisionRef.current });
      return document;
    } catch (error) {
      setStatus(current => ({ ...current, saving: false }));
      throw error;
    } finally { committingRef.current = false; }
  };
  return [value, updateValue, status, reviewedSave, flushPendingSave, { recovery, acceptRecovery, discardRecovery }];
}


export default useServerWorkspace;
