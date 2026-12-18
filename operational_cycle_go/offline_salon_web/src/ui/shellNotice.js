/* Pure policy for the persistent shell notice: picks the most important
 * operational warning/action for the current sync, snapshot, storage and PWA
 * state so operators do not have to visit the status tab to discover it. */
import { formatRelativeFa } from './format.js';

export function syncFlags(state) {
  const raw = state || {};
  const running = Boolean(raw.running || raw.active || raw.inFlight || raw.syncing);
  const authRequired = Boolean(raw.authRequired || raw.auth_required || raw.authExpired);
  const lastSyncAt = raw.lastSyncAt || raw.last_sync_at || '';
  const lastError = raw.lastError || raw.last_error || '';
  const backoffUntil = raw.backoffUntil || raw.backoff_until || '';
  const onlineFlag = raw.online === false ? false : true;
  const storageMode = String(raw.storageMode || raw.storage_mode || '');
  const updateAvailable = Boolean(raw.updateAvailable || raw.update_available);
  return { running, authRequired, lastSyncAt, lastError, backoffUntil, onlineFlag, storageMode, updateAvailable };
}

export function buildShellNotice({
  flags = {},
  online = true,
  snapshot = null,
  swSupported = null,
  now = Date.now(),
  staleMs = 600000,
} = {}) {
  if (flags.authRequired) {
    return {
      key: 'auth-required',
      tone: 'danger',
      text: 'نشست شما منقضی شده است؛ برای همگام‌سازی دوباره وارد شوید.',
      action: { id: 'relogin', label: 'ورود مجدد' },
    };
  }

  if (flags.storageMode === 'memory') {
    return {
      key: 'storage-memory',
      tone: 'danger',
      text: 'این مرورگر ذخیره پایدار ندارد؛ با بستن تب، طاقه‌های ارسال‌نشده از بین می‌رود. برنامه را در پنجره عادی و بدون حالت ناشناس باز کنید.',
      action: null,
    };
  }

  if (swSupported === false) {
    return {
      key: 'sw-unsupported',
      tone: 'warn',
      text: 'این مرورگر از اجرای آفلاین برنامه پشتیبانی نمی‌کند؛ برای استفاده بدون اینترنت از Chrome یا Edge جدید استفاده کنید.',
      action: null,
    };
  }

  if (online && flags.lastError) {
    const text = String(flags.lastError);
    return { key: `sync-error:${text}`, tone: 'warn', text, action: null };
  }

  if (snapshot) {
    const snapshotVersion = String(snapshot.snapshotVersion || snapshot.snapshot_version || '');
    const snapshotAt = String(snapshot.snapshotLoadedAt || snapshot.snapshot_loaded_at || '');
    const loadedMs = snapshotAt ? Date.parse(snapshotAt) : NaN;
    const missing = !snapshotAt && !snapshotVersion;
    const stale = !Number.isFinite(loadedMs) || now - loadedMs > (Number(staleMs) || 600000);
    if (missing || stale) {
      const when = snapshotAt && Number.isFinite(loadedMs) ? formatRelativeFa(snapshotAt, now) : '';
      let text;
      if (missing && online) {
        text = 'اطلاعات مرجع هنوز روی این دستگاه دریافت نشده است؛ برای ثبت طاقه آن را به‌روزرسانی کنید.';
      } else if (missing) {
        text = 'اطلاعات مرجع روی این دستگاه وجود ندارد؛ برای دریافت آن به اینترنت وصل شوید.';
      } else if (online) {
        text = `اطلاعات مرجع قدیمی است (آخرین دریافت ${when})؛ پیش از ثبت آن را به‌روزرسانی کنید.`;
      } else {
        text = `اطلاعات مرجع قدیمی است (آخرین دریافت ${when})؛ برای به‌روزرسانی به اینترنت وصل شوید.`;
      }
      return {
        key: `snapshot:${snapshotVersion}:${snapshotAt}:${online ? 'on' : 'off'}`,
        tone: 'warn',
        text,
        action: online ? { id: 'refresh-refs', label: 'به‌روزرسانی اطلاعات مرجع' } : null,
      };
    }
  }

  if (flags.updateAvailable) {
    return {
      key: 'update-available',
      tone: 'success',
      text: 'نسخه جدید برنامه آماده است؛ پس از بارگذاری، صف ارسال و پیش‌نویس فرم حفظ می‌شود.',
      action: { id: 'apply-update', label: 'بارگذاری نسخه جدید' },
    };
  }

  return { key: '', tone: '', text: '', action: null };
}

export default buildShellNotice;
