/* «وضعیت» - device, snapshot, lease, queue counts, sync state, SW update, logout. */
import { faInt, faKg, formatDateTimeFa, formatRelativeFa } from './format.js';
import { normalizeLeaseDemandCount, requestCodeLeaseForDemand } from './codeLeaseDemand.js';

function asCount(value) {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
}

function kvRow(label, valueNode) {
  const row = document.createElement('div');
  row.className = 'kv-row';
  const dt = document.createElement('dt');
  dt.textContent = label;
  const dd = document.createElement('dd');
  if (valueNode instanceof Node) dd.appendChild(valueNode);
  else dd.textContent = valueNode == null || valueNode === '' ? '—' : String(valueNode);
  row.appendChild(dt);
  row.appendChild(dd);
  return row;
}

function codeNode(text) {
  const code = document.createElement('code');
  code.textContent = text == null || text === '' ? '—' : String(text);
  return code;
}

const STORAGE_LABELS = {
  opfs: 'OPFS (ذخیره پایدار مرورگر)',
  'memory-idb': 'حافظه + IndexedDB (پشتیبان)',
  memory: 'حافظه موقت (بدون ذخیره پایدار)',
};

export function createStatusView(ctx) {
  const { services, toast } = ctx;
  const { db, sync, config } = services;

  const element = document.createElement('section');
  element.className = 'view status-view';
  element.innerHTML = `
    <div class="view-head">
      <h2>وضعیت</h2>
      <p class="view-sub">اطلاعات دستگاه، اطلاعات مرجع، بازه کد طاقه و وضعیت همگام‌سازی.</p>
    </div>
    <div class="sw-update" data-role="sw-update" hidden>
      <span>نسخه جدید آماده است — بارگذاری مجدد</span>
      <button type="button" class="btn btn-primary" data-role="sw-apply">بارگذاری مجدد</button>
    </div>
    <div class="status-grid">
      <section class="panel status-card">
        <h3>دستگاه</h3>
        <dl data-role="device"></dl>
      </section>
      <section class="panel status-card">
        <h3>اطلاعات مرجع</h3>
        <dl data-role="snapshot"></dl>
        <button type="button" class="btn" data-role="refresh-refs">به‌روزرسانی اطلاعات مرجع</button>
      </section>
      <section class="panel status-card">
        <h3>بازه کد طاقه</h3>
        <dl data-role="lease"></dl>
        <div class="lease-demand" data-role="lease-demand">
          <label>تعداد کد موردنیاز
            <input data-role="lease-count" type="text" maxlength="3" pattern="[0-9۰-۹٠-٩]*" value="1" inputmode="numeric">
          </label>
          <button type="button" class="btn" data-role="lease-request">درخواست کد آفلاین</button>
          <small>درخواست تازه فقط با اقدام شما انجام می‌شود؛ حداکثر ۱۰۰ کد در هر درخواست.</small>
        </div>
      </section>
      <section class="panel status-card">
        <h3>صف ارسال</h3>
        <dl data-role="counts"></dl>
      </section>
      <section class="panel status-card status-card-wide">
        <h3>همگام‌سازی</h3>
        <dl data-role="sync"></dl>
        <button type="button" class="btn" data-role="sync-now">همگام‌سازی اکنون</button>
        <button type="button" class="btn" data-role="export-diagnostics">دریافت گزارش پشتیبانی</button>
      </section>
    </div>
    <div class="status-footer">
      <button type="button" class="btn btn-danger" data-role="logout">خروج از حساب</button>
    </div>`;

  const deviceBox = element.querySelector('[data-role="device"]');
  const snapshotBox = element.querySelector('[data-role="snapshot"]');
  const leaseBox = element.querySelector('[data-role="lease"]');
  const leaseCountInput = element.querySelector('[data-role="lease-count"]');
  const leaseRequestButton = element.querySelector('[data-role="lease-request"]');
  leaseCountInput.style.width = '6rem';
  const countsBox = element.querySelector('[data-role="counts"]');
  const syncBox = element.querySelector('[data-role="sync"]');
  const refreshRefsButton = element.querySelector('[data-role="refresh-refs"]');
  const syncNowButton = element.querySelector('[data-role="sync-now"]');
  const exportDiagnosticsButton = element.querySelector('[data-role="export-diagnostics"]');
  const logoutButton = element.querySelector('[data-role="logout"]');
  const updateBanner = element.querySelector('[data-role="sw-update"]');
  const updateButton = element.querySelector('[data-role="sw-apply"]');

  let swApply = null;

  function showUpdateBanner(apply) {
    swApply = typeof apply === 'function' ? apply : window.__offlineSalonApplySwUpdate || null;
    updateBanner.hidden = false;
  }

  window.addEventListener('offline-salon-sw-update', (event) => {
    const detail = (event && event.detail) || {};
    if (detail.available) showUpdateBanner(detail.apply);
  });
  if (typeof window.__offlineSalonApplySwUpdate === 'function') showUpdateBanner(window.__offlineSalonApplySwUpdate);

  updateButton.addEventListener('click', () => {
    if (!swApply) {
      updateBanner.hidden = true;
      toast('برای دریافت نسخه جدید صفحه را دوباره باز کنید.', 'info');
      return;
    }
    try {
      swApply();
    } catch (err) {
      toast('بارگذاری نسخه جدید انجام نشد؛ صفحه را دستی بازخوانی کنید.', 'error');
    }
  });

  async function safeMeta(key) {
    try {
      return await db.getMeta(key);
    } catch (err) {
      return null;
    }
  }

  function renderDevice(deviceId, storageMode) {
    deviceBox.textContent = '';
    deviceBox.appendChild(kvRow('شناسه دستگاه', codeNode(deviceId || '—')));
    deviceBox.appendChild(kvRow('حالت ذخیره‌سازی', STORAGE_LABELS[storageMode] || storageMode || 'نامشخص'));
    deviceBox.appendChild(kvRow('نسخه برنامه', (config && config.APP_VERSION) || '—'));
  }

  function renderSnapshot(snapshotVersion, snapshotAt) {
    snapshotBox.textContent = '';
    snapshotBox.appendChild(kvRow('نسخه اطلاعات مرجع', codeNode(snapshotVersion || '—')));
    snapshotBox.appendChild(kvRow('آخرین دریافت', snapshotAt ? `${formatRelativeFa(snapshotAt)} (${formatDateTimeFa(snapshotAt)})` : '—'));
  }

  function renderLease(lease) {
    leaseBox.textContent = '';
    if (!lease) {
      leaseBox.appendChild(kvRow('بازه فعال', 'بازه کدی برای این دستگاه ثبت نشده است.'));
      return;
    }
    const start = Number(lease.start_code);
    const end = Number(lease.end_code);
    const next = Number(lease.next_code);
    const remaining = Math.max(0, end - next + 1);
    leaseBox.appendChild(kvRow('بازه رزروشده', `${start} تا ${end}`));
    leaseBox.appendChild(kvRow('کد بعدی', next <= end ? next : 'بازه تمام شده'));
    leaseBox.appendChild(kvRow('باقی‌مانده', `${faKg(remaining)} کد`));
    leaseBox.appendChild(kvRow('وضعیت بازه', lease.status === 'exhausted' ? 'تمام‌شده' : 'فعال'));
  }

  function renderCounts(counts) {
    countsBox.textContent = '';
    countsBox.appendChild(kvRow('در انتظار ارسال', faInt(asCount(counts.pending))));
    countsBox.appendChild(kvRow('در حال ارسال', faInt(asCount(counts.sending))));
    countsBox.appendChild(kvRow('همگام‌شده', faInt(asCount(counts.synced))));
    countsBox.appendChild(kvRow('ردشده', faInt(asCount(counts.rejected))));
    countsBox.appendChild(kvRow('کل', faInt(asCount(counts.total))));
  }

  function renderSync(state, lastSyncAt, lastError, backoffUntil) {
    const raw = state || {};
    syncBox.textContent = '';
    const online = navigator.onLine !== false && raw.online !== false;
    const lastSync = lastSyncAt || raw.lastSyncAt || raw.last_sync_at || '';
    syncBox.appendChild(kvRow('اتصال', online ? 'آنلاین' : 'آفلاین'));
    syncBox.appendChild(kvRow('آخرین همگام‌سازی', lastSync ? `${formatRelativeFa(lastSync)} (${formatDateTimeFa(lastSync)})` : '—'));
    if (raw.authRequired || raw.auth_required) syncBox.appendChild(kvRow('نشست', 'منقضی شده — دوباره وارد شوید'));
    const errorText = raw.lastError || raw.last_error || lastError;
    if (errorText) syncBox.appendChild(kvRow('آخرین خطا', String(errorText)));
    const backoff = raw.backoffUntil || raw.backoff_until || backoffUntil;
    const backoffMs = Number(backoff);
    if (backoff && Number.isFinite(backoffMs) && backoffMs > Date.now()) {
      syncBox.appendChild(kvRow('تلاش بعدی', formatDateTimeFa(new Date(backoffMs))));
    } else if (backoff && !Number.isFinite(backoffMs) && Date.parse(backoff) > Date.now()) {
      syncBox.appendChild(kvRow('تلاش بعدی', formatDateTimeFa(backoff)));
    }
    if (raw.running || raw.active || raw.inFlight || raw.syncing) syncBox.appendChild(kvRow('وضعیت', 'در حال همگام‌سازی...'));
  }

  async function readSnapshotMeta() {
    if (typeof db.getRefSnapshotMeta !== 'function') return null;
    try {
      return await db.getRefSnapshotMeta();
    } catch (err) {
      return null;
    }
  }

  async function refresh() {
    try {
      const [deviceId, storageMode, storageModeAlt, snapshotVersion, snapshotAt, lastSyncAt, lastError, backoffUntil, counts, lease, extra] = await Promise.all([
        safeMeta('device_id'),
        safeMeta('storage_mode'),
        safeMeta('db_storage_mode'),
        safeMeta('snapshot_version'),
        safeMeta('snapshot_loaded_at'),
        safeMeta('last_sync_at'),
        safeMeta('last_sync_error'),
        safeMeta('backoff_until'),
        db.outboxCounts().catch(() => ({})),
        db.getActiveLease('production_roll').catch(() => null),
        readSnapshotMeta(),
      ]);
      let syncState = null;
      try {
        syncState = sync && sync.getState ? sync.getState() : null;
      } catch (err) {
        syncState = null;
      }
      const fallback = extra || {};
      renderDevice(deviceId || fallback.deviceId, storageMode || storageModeAlt || fallback.storageMode);
      renderSnapshot(snapshotVersion || fallback.snapshotVersion, snapshotAt || fallback.snapshotLoadedAt);
      renderLease(lease || fallback.activeLease || null);
      renderCounts(counts || {});
      renderSync(syncState, lastSyncAt || fallback.lastSyncAt, lastError || fallback.lastSyncError, backoffUntil || fallback.backoffUntil);
    } catch (err) {
      toast((err && err.message) || 'اطلاعات وضعیت خوانده نشد.', 'error');
    }
  }

  refreshRefsButton.addEventListener('click', async () => {
    if (!sync || !sync.refreshBootstrap) {
      toast('به‌روزرسانی اطلاعات مرجع در دسترس نیست.', 'error');
      return;
    }
    if (navigator.onLine === false) {
      toast('برای به‌روزرسانی اطلاعات مرجع به اینترنت وصل شوید.', 'error');
      return;
    }
    refreshRefsButton.disabled = true;
    const original = refreshRefsButton.textContent;
    refreshRefsButton.textContent = 'در حال به‌روزرسانی...';
    try {
      const refreshed = await sync.refreshBootstrap();
      if (!refreshed) {
        throw new Error('دریافت اطلاعات مرجع از مبدا انجام نشد؛ اتصال و نشست کاربری را بررسی کنید.');
      }
      toast('اطلاعات مرجع به‌روزرسانی شد.', 'success');
      await refresh();
      if (ctx.refreshShell) ctx.refreshShell();
    } catch (err) {
      toast((err && err.message) || 'به‌روزرسانی اطلاعات مرجع انجام نشد.', 'error');
    } finally {
      refreshRefsButton.disabled = false;
      refreshRefsButton.textContent = original;
    }
  });

  leaseRequestButton.addEventListener('click', async () => {
    let count;
    try {
      count = normalizeLeaseDemandCount(leaseCountInput.value);
    } catch (err) {
      toast(err.message, 'error');
      leaseCountInput.focus();
      return;
    }
    if (navigator.onLine === false) {
      toast('برای دریافت کد به اینترنت وصل شوید؛ درخواست رزرو ثبت نشد.', 'error');
      return;
    }
    if (typeof services.requestCodeLease !== 'function') {
      toast('درخواست کد در دسترس نیست.', 'error');
      return;
    }
    leaseRequestButton.disabled = true;
    try {
      const lease = await requestCodeLeaseForDemand({ db, requestCodeLease: services.requestCodeLease, count });
      toast(`بازه ${lease.start_code} تا ${lease.end_code} در دسترس این دستگاه است.`, 'success');
      await refresh();
      if (ctx.refreshShell) ctx.refreshShell();
    } catch (err) {
      toast((err && err.message) || 'دریافت بازه کد انجام نشد؛ می‌توانید همین درخواست را دوباره بفرستید.', 'error');
    } finally {
      leaseRequestButton.disabled = false;
    }
  });

  syncNowButton.addEventListener('click', async () => {
    if (navigator.onLine === false) {
      toast('اتصال به اینترنت برقرار نیست؛ طاقه‌ها در صف می‌مانند.', 'error');
      return;
    }
    if (ctx.requestSync) await ctx.requestSync('manual');
  });

  exportDiagnosticsButton.addEventListener('click', async () => {
    exportDiagnosticsButton.disabled = true;
    try {
      const [meta, counts, lease, log] = await Promise.all([
        db.getAllMeta().catch(() => ({})),
        db.outboxCounts().catch(() => ({})),
        db.getActiveLease('production_roll').catch(() => null),
        db.listSyncLog(50).catch(() => []),
      ]);
      const payload = {
        exported_at: new Date().toISOString(),
        app_version: config && config.APP_VERSION ? config.APP_VERSION : '',
        schema_version: meta && meta.schema_version ? meta.schema_version : '',
        storage_mode: meta && (meta.storage_mode || meta.db_storage_mode) ? (meta.storage_mode || meta.db_storage_mode) : '',
        device_id: meta && meta.device_id ? meta.device_id : '',
        snapshot_version: meta && meta.snapshot_version ? meta.snapshot_version : '',
        snapshot_loaded_at: meta && meta.snapshot_loaded_at ? meta.snapshot_loaded_at : '',
        last_sync_at: meta && meta.last_sync_at ? meta.last_sync_at : '',
        last_sync_error: meta && meta.last_sync_error ? String(meta.last_sync_error).slice(0, 500) : '',
        queue_counts: counts || {},
        active_lease: lease ? { lease_id: lease.lease_id, entity_type: lease.entity_type, start_code: lease.start_code, end_code: lease.end_code, next_code: lease.next_code, status: lease.status } : null,
        sync_log: Array.isArray(log) ? log.slice(0, 50) : [],
      };
      const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      const link = document.createElement('a');
      link.href = url;
      link.download = `offline-salon-diagnostics-${new Date().toISOString().replace(/[:.]/g, '-')}.json`;
      link.click();
      URL.revokeObjectURL(url);
      toast('گزارش پشتیبانی بدون اطلاعات حساس ذخیره شد.', 'success');
    } catch (err) {
      toast((err && err.message) || 'دریافت گزارش ناموفق بود.', 'error');
    } finally {
      exportDiagnosticsButton.disabled = false;
    }
  });

  logoutButton.addEventListener('click', () => {
    if (ctx.logout) ctx.logout();
  });

  return { element, refresh };
}
