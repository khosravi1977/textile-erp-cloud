import { describe, expect, it } from 'vitest';
import { buildShellNotice, syncFlags } from '../src/ui/shellNotice.js';
import { syncFeedback } from '../src/ui/syncFeedback.js';

const NOW = Date.parse('2026-12-19T10:00:00.000Z');

function snapshotAt(ms) {
  return {
    snapshotVersion: 'v1',
    snapshotLoadedAt: new Date(ms).toISOString(),
  };
}

describe('persistent shell notice', () => {
  it('asks for re-login when the session expired', () => {
    const notice = buildShellNotice({ flags: { authRequired: true }, online: true, snapshot: snapshotAt(NOW), now: NOW });
    expect(notice.key).toBe('auth-required');
    expect(notice.tone).toBe('danger');
    expect(notice.action).toEqual({ id: 'relogin', label: 'ورود مجدد' });
  });

  it('warns that volatile memory storage loses unsent rolls', () => {
    const notice = buildShellNotice({
      flags: { storageMode: 'memory' },
      online: true,
      snapshot: snapshotAt(NOW),
      now: NOW,
    });
    expect(notice.key).toBe('storage-memory');
    expect(notice.tone).toBe('danger');
    expect(notice.text).toContain('از بین می‌رود');
  });

  it('warns when the browser cannot run the service worker', () => {
    const notice = buildShellNotice({
      flags: {},
      online: true,
      snapshot: snapshotAt(NOW),
      swSupported: false,
      now: NOW,
    });
    expect(notice.key).toBe('sw-unsupported');
    expect(notice.tone).toBe('warn');
  });

  it('offers a refresh action when reference data is missing online', () => {
    const onlineNotice = buildShellNotice({
      flags: {},
      online: true,
      snapshot: { snapshotVersion: '', snapshotLoadedAt: '' },
      now: NOW,
    });
    expect(onlineNotice.key.startsWith('snapshot:')).toBe(true);
    expect(onlineNotice.text).toContain('هنوز روی این دستگاه دریافت نشده');
    expect(onlineNotice.action).toEqual({ id: 'refresh-refs', label: 'به‌روزرسانی اطلاعات مرجع' });

    const offlineNotice = buildShellNotice({
      flags: {},
      online: false,
      snapshot: { snapshotVersion: '', snapshotLoadedAt: '' },
      now: NOW,
    });
    expect(offlineNotice.text).toContain('به اینترنت وصل شوید');
    expect(offlineNotice.action).toBeNull();
  });

  it('warns when the reference snapshot is stale and keeps the last load time', () => {
    const stale = snapshotAt(NOW - 40 * 60 * 1000);
    const notice = buildShellNotice({ flags: {}, online: true, snapshot: stale, now: NOW });
    expect(notice.key.startsWith('snapshot:')).toBe(true);
    expect(notice.text).toContain('اطلاعات مرجع قدیمی است');
    expect(notice.text).toContain('دقیقه پیش');
    expect(notice.action.id).toBe('refresh-refs');

    const fresh = buildShellNotice({ flags: {}, online: true, snapshot: snapshotAt(NOW - 60 * 1000), now: NOW });
    expect(fresh).toEqual({ key: '', tone: '', text: '', action: null });
  });

  it('surfaces a new release outside the status tab with an apply action', () => {
    const notice = buildShellNotice({
      flags: { updateAvailable: true },
      online: true,
      snapshot: snapshotAt(NOW),
      now: NOW,
    });
    expect(notice.key).toBe('update-available');
    expect(notice.action.id).toBe('apply-update');
  });

  it('shows the last sync error when online and prefers auth/storage warnings first', () => {
    const error = buildShellNotice({
      flags: { lastError: 'ارتباط با سرور برقرار نشد' },
      online: true,
      snapshot: snapshotAt(NOW),
      now: NOW,
    });
    expect(error.text).toBe('ارتباط با سرور برقرار نشد');
    expect(error.tone).toBe('warn');

    const hiddenOffline = buildShellNotice({
      flags: { lastError: 'ارتباط با سرور برقرار نشد' },
      online: false,
      snapshot: snapshotAt(NOW),
      now: NOW,
    });
    expect(hiddenOffline.key).toBe('');
  });

  it('normalizes the engine state shape', () => {
    expect(
      syncFlags({
        running: true,
        auth_required: true,
        last_sync_at: 'x',
        last_error: 'y',
        backoff_until: 5,
        online: false,
        storage_mode: 'opfs',
        update_available: true,
      })
    ).toEqual({
      running: true,
      authRequired: true,
      lastSyncAt: 'x',
      lastError: 'y',
      backoffUntil: 5,
      onlineFlag: false,
      storageMode: 'opfs',
      updateAvailable: true,
    });
  });
});

describe('manual sync feedback', () => {
  it('reports offline, busy and lock failures instead of claiming success', () => {
    expect(syncFeedback({ skipped: 'offline' })).toMatchObject({ kind: 'error' });
    expect(syncFeedback({ skipped: 'busy' })).toMatchObject({ kind: 'info' });
    expect(syncFeedback({ skipped: 'no-locks' })).toMatchObject({ kind: 'error' });
    expect(syncFeedback({ skipped: 'idle' })).toMatchObject({ kind: 'info' });
  });

  it('reports synced, rejected and still-pending counts from the sync run', () => {
    expect(syncFeedback({ ok: true, status: 'done', synced: 0, rejected: 0, pending: 0 })).toEqual({
      kind: 'info',
      message: 'صف خالی است؛ همه طاقه‌ها همگام‌اند.',
    });
    const success = syncFeedback({ ok: true, status: 'done', synced: 3, rejected: 0, pending: 0 });
    expect(success.kind).toBe('success');
    expect(success.message).toContain('۳ طاقه ثبت شد');

    const rejected = syncFeedback({ ok: true, status: 'done', synced: 1, rejected: 2, pending: 0 });
    expect(rejected.kind).toBe('error');
    expect(rejected.message).toContain('۱ طاقه ثبت شد');
    expect(rejected.message).toContain('۲ طاقه رد شد');

    const pending = syncFeedback({ ok: false, status: 'error', message: 'خطای شبکه' });
    expect(pending).toEqual({ kind: 'error', message: 'خطای شبکه' });
  });

  it('reports expired sessions and server errors', () => {
    const auth = syncFeedback({ ok: false, status: 'auth', message: 'نشست منقضی شد' });
    expect(auth).toEqual({ kind: 'error', message: 'نشست منقضی شد' });
    expect(syncFeedback({ ok: false, status: 'auth', message: '' }).message).toContain('وارد شوید');
  });
});
