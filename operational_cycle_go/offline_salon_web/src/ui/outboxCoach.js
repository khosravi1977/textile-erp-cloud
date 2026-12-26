/* Read-only local Outbox/sync coach (JoJo).
 *
 * Pure and deterministic: this module only turns the local `outboxCounts()`
 * snapshot plus connectivity/reference-snapshot flags into Persian guidance.
 * It never reads the database, never calls the sync engine and never submits,
 * retries or mutates anything. Missing counts stay UNKNOWN instead of zero,
 * and nothing here claims to know the live server state. */
import { faInt } from './format.js';

export const COACH_STATE_KEYS = Object.freeze(['pending', 'sending', 'rejected', 'synced']);
export const UNKNOWN_LABEL = 'نامعلوم';
export const UNKNOWN_LABEL_EN = 'UNKNOWN';
export const SNAPSHOT_STATUS = Object.freeze({
  FRESH: 'fresh',
  STALE: 'stale',
  MISSING: 'missing',
  ERROR: 'error',
});

export const COACH_STATE_LABELS = Object.freeze({
  pending: 'در انتظار ارسال',
  sending: 'در حال ارسال',
  rejected: 'ردشده',
  synced: 'همگام‌شده',
});

/* What each local state actually proves (and what it does not). */
export const COACH_STATE_GUIDANCE = Object.freeze({
  pending: 'فقط در صف محلی این دستگاه است؛ سرور هنوز آن را نپذیرفته است.',
  sending: 'فقط شاهد تلاش برای ارسال است؛ تا رسید/وضعیت synced ثبت نشود پذیرفته‌شده نیست.',
  rejected: 'سرور نپذیرفته است؛ باید بررسی، اصلاح و دوباره ارسال شود — موفقیت نیست.',
  synced: 'فقط وقتی پذیرفته‌شده است که رسید/وضعیت synced برای همان ردیف ثبت شده باشد؛ وضعیت زندهٔ سرور نیست.',
});

/* Standing safety rules shared by the panel and its unit tests. */
export const OUTBOX_COACH_RULES = Object.freeze(
  [
    { key: 'queued-not-accepted', text: 'در انتظار ارسال و در حال ارسال فقط شاهد صف محلی‌اند، نه پذیرش سرور.' },
    { key: 'rejected-not-success', text: 'ردشده موفقیت نیست؛ باید در «بازبینی ردشده‌ها» بررسی، اصلاح و دوباره ارسال شود.' },
    { key: 'synced-requires-receipt', text: 'همگام‌شده فقط با وجود رسید/وضعیت synced برای همان ردیف پذیرفته‌شده حساب می‌شود.' },
    { key: 'offline-stale-not-success', text: 'نبود اتصال یا کهنه/نامعلوم (UNKNOWN) بودن اطلاعات مرجع، صفر بودن شمارنده یا موفقیت محسوب نمی‌شود.' },
    { key: 'reservations-not-released', text: 'توقف یا بستن نشست (pause/close_all) رزرو پود یا بازهٔ کد آفلاین را آزاد نمی‌کند (O-007/O-009).' },
    { key: 'read-only', text: 'این پنل فقط خواندنی است؛ هیچ تلاش مجدد، ارسال یا تغییری را خودکار انجام نمی‌دهد.' },
    { key: 'local-not-live', text: 'این شمارش‌ها از حافظهٔ محلی همین دستگاه است و وضعیت زندهٔ سرور را نشان نمی‌دهد.' },
  ].map((rule) => Object.freeze(rule))
);

function toCount(value) {
  if (value === null || value === undefined) return null;
  if (typeof value === 'string' && value.trim() === '') return null;
  const count = Number(value);
  if (!Number.isFinite(count) || count < 0) return null;
  return Math.trunc(count);
}

/* Normalizes a local outboxCounts() result. A missing, null, negative or
 * non-finite value stays null (= UNKNOWN); it is never coerced to zero. */
export function normalizeCoachCounts(raw) {
  const source = raw && typeof raw === 'object' ? raw : {};
  const counts = {};
  for (const key of COACH_STATE_KEYS) counts[key] = toCount(source[key]);
  const missing = COACH_STATE_KEYS.filter((key) => counts[key] === null);
  const complete = missing.length === 0;
  const total = complete ? COACH_STATE_KEYS.reduce((sum, key) => sum + counts[key], 0) : null;
  return { counts, missing, complete, total };
}

/* Classifies reference-snapshot metadata. Only an object with a parseable
 * load time inside the freshness window is "fresh". Absent metadata is
 * "missing" (never "fresh"); a snapshot object without a usable load time or
 * one older than the window is "stale". A metadata read failure is reported
 * by the caller as "error" because there is no snapshot object to classify. */
export function referenceSnapshotStatus(snapshot, now = Date.now(), staleMs = 600000) {
  if (snapshot === null || snapshot === undefined || typeof snapshot !== 'object') {
    return SNAPSHOT_STATUS.MISSING;
  }
  const loadedAt = String(snapshot.snapshotLoadedAt || snapshot.snapshot_loaded_at || '');
  const loadedMs = loadedAt ? Date.parse(loadedAt) : NaN;
  const limit = Number(staleMs) > 0 ? Number(staleMs) : 600000;
  if (!Number.isFinite(loadedMs) || now - loadedMs > limit) return SNAPSHOT_STATUS.STALE;
  return SNAPSHOT_STATUS.FRESH;
}

/* Backwards-compatible boolean: true means "not proven fresh", so a missing
 * snapshot, unreadable load time or read error all warn. Prefer
 * referenceSnapshotStatus() when fresh/stale/missing/error must be told apart. */
export function isReferenceSnapshotStale(snapshot, now = Date.now(), staleMs = 600000) {
  return referenceSnapshotStatus(snapshot, now, staleMs) !== SNAPSHOT_STATUS.FRESH;
}

/* Accepts the explicit tri-state status, or the legacy boolean. An explicit
 * legacy `snapshotStale: false` is a caller claim of freshness; when nothing is
 * supplied the snapshot is UNKNOWN (missing), never implicitly fresh. */
function normalizeSnapshotStatus(snapshotStatus, snapshotStale) {
  const aliases = {
    fresh: SNAPSHOT_STATUS.FRESH,
    loaded: SNAPSHOT_STATUS.FRESH,
    stale: SNAPSHOT_STATUS.STALE,
    missing: SNAPSHOT_STATUS.MISSING,
    unknown: SNAPSHOT_STATUS.MISSING,
    error: SNAPSHOT_STATUS.ERROR,
    unreadable: SNAPSHOT_STATUS.ERROR,
  };
  if (typeof snapshotStatus === 'string') {
    return aliases[snapshotStatus.trim().toLowerCase()] || SNAPSHOT_STATUS.MISSING;
  }
  if (snapshotStatus === true) return SNAPSHOT_STATUS.STALE;
  if (snapshotStatus === false) return SNAPSHOT_STATUS.FRESH;
  if (snapshotStale === true) return SNAPSHOT_STATUS.STALE;
  if (snapshotStale === false) return SNAPSHOT_STATUS.FRESH;
  return SNAPSHOT_STATUS.MISSING;
}

/* Builds the deterministic, read-only guidance model.
 *
 * input.counts        local outboxCounts() result (or null when unreadable)
 * input.online        true/false connectivity; anything else is "unknown"
 * input.snapshotStatus fresh | stale | missing | error for reference metadata
 * input.snapshotStale legacy boolean; true => stale, false => fresh claim
 * Without either snapshot input the metadata state is UNKNOWN (missing). */
export function buildOutboxCoach({ counts = null, online = null, snapshotStatus = null, snapshotStale = null } = {}) {
  const normalized = normalizeCoachCounts(counts);
  const { pending, sending, rejected, synced } = normalized.counts;
  const offline = online === false;
  const snapshot = normalizeSnapshotStatus(snapshotStatus, snapshotStale);
  const snapshotFresh = snapshot === SNAPSHOT_STATUS.FRESH;
  const snapshotStaleState = snapshot === SNAPSHOT_STATUS.STALE;
  const incomplete = !normalized.complete;

  const messages = [];
  const push = (key, tone, text) => messages.push({ key, tone, text });

  if (incomplete) {
    push('counts-unavailable', 'warn', 'شمارش محلی کامل خوانده نشد؛ مقدار نامعلوم را صفر یا موفقیت فرض نکنید.');
  }
  if (rejected > 0) {
    push('rejected', 'danger', `${faInt(rejected)} ردیف ردشده نیاز به بررسی، اصلاح و ارسال مجدد دارد؛ این موارد موفقیت نیستند.`);
  }
  if (sending > 0) {
    push('sending', 'info', `${faInt(sending)} ردیف در حال ارسال است؛ فقط شاهد تلاش ارسال است، نه پذیرش سرور.`);
  }
  if (pending > 0) {
    push('pending', 'info', `${faInt(pending)} ردیف در انتظار ارسال است؛ فقط در صف محلی است و هنوز سرور نپذیرفته است.`);
  }
  if (synced > 0) {
    push('synced', 'info', `${faInt(synced)} ردیف نشانهٔ محلی synced/رسید دارد؛ پذیرش فقط بر پایهٔ همین نشانه برای همان ردیف‌هاست، نه مشاهدهٔ زندهٔ سرور.`);
  }
  if (offline) {
    push('offline', 'warn', 'آفلاین هستید؛ این شمارش فقط محلی است و نبود اتصال به معنای تحویل یا پذیرش در سرور نیست.');
  }
  if (snapshotStaleState) {
    push('snapshot-stale', 'warn', 'اطلاعات مرجع قدیمی است؛ صفر بودن شمارنده یا نبود خطا به معنای موفقیت سرور نیست.');
  }
  if (snapshot === SNAPSHOT_STATUS.MISSING) {
    push('snapshot-missing', 'warn', 'وضعیت اطلاعات مرجع UNKNOWN (نامعلوم) است: اطلاعات مرجع روی این دستگاه وجود ندارد یا زمان بارگذاری آن ثبت نشده است؛ صفر بودن شمارنده یا نبود خطا به معنای تازه بودن اطلاعات مرجع یا موفقیت سرور نیست.');
  }
  if (snapshot === SNAPSHOT_STATUS.ERROR) {
    push('snapshot-error', 'warn', 'وضعیت اطلاعات مرجع UNKNOWN (نامعلوم) است: خواندن اطلاعات مرجع ممکن نشد؛ صفر بودن شمارنده یا نبود خطا به معنای تازه بودن اطلاعات مرجع یا موفقیت سرور نیست.');
  }
  if (normalized.complete && normalized.total === 0) {
    push('empty', 'info', 'شمارنده‌های محلی همگی صفرند؛ این فقط وضعیت حافظهٔ محلی است و موفقیت یا وضعیت سرور را ثابت نمی‌کند.');
  }

  let tone = 'info';
  if (rejected > 0) tone = 'danger';
  else if (incomplete || pending > 0 || sending > 0 || offline || !snapshotFresh) tone = 'warn';
  else if (normalized.complete && normalized.total === 0) tone = 'idle';

  const states = COACH_STATE_KEYS.map((key) => {
    const count = normalized.counts[key];
    const known = count !== null;
    return {
      key,
      label: COACH_STATE_LABELS[key],
      count,
      known,
      display: known ? faInt(count) : UNKNOWN_LABEL,
      guidance: COACH_STATE_GUIDANCE[key],
    };
  });

  return {
    kind: 'outbox-coach',
    readOnly: true,
    liveServerState: false,
    tone,
    snapshotStatus: snapshot,
    snapshotFresh,
    snapshotStale: snapshotStaleState,
    snapshot: {
      status: snapshot,
      fresh: snapshotFresh,
      stale: snapshotStaleState,
      unknown: snapshot === SNAPSHOT_STATUS.MISSING || snapshot === SNAPSHOT_STATUS.ERROR,
    },
    complete: normalized.complete,
    counts: { ...normalized.counts },
    total: normalized.total,
    missing: [...normalized.missing],
    states,
    messages,
    rules: OUTBOX_COACH_RULES,
  };
}

export default {
  buildOutboxCoach,
  normalizeCoachCounts,
  referenceSnapshotStatus,
  isReferenceSnapshotStale,
  SNAPSHOT_STATUS,
  OUTBOX_COACH_RULES,
};
