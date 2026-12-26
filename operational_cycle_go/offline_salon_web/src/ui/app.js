/* App shell: auth bootstrap, header/status bar, tabs, view wiring. */
import { createToast } from './toast.js';
import { createEntryForm } from './entryForm.js';
import { createQueueView } from './queueView.js';
import { createReviewView } from './reviewView.js';
import { createStatusView } from './statusView.js';
import { createExcelImportView } from './excelImportView.js';
import { faInt, formatRelativeFa } from './format.js';
import { syncFlags, buildShellNotice } from './shellNotice.js';
import { syncFeedback } from './syncFeedback.js';
import { clearEntryDraft } from './entryDraft.js';
import { buildOutboxCoach, referenceSnapshotStatus, SNAPSHOT_STATUS } from './outboxCoach.js';
import { createOutboxCoachPanel } from './outboxCoachView.js';

const TABS = [
  { id: 'entry', label: 'ثبت طاقه', icon: 'M12 5v14M5 12h14' },
  { id: 'queue', label: 'صف ارسال', icon: 'M4 6h16M4 12h10M4 18h7m5-4 4 4-4 4m4-4h-7' },
  { id: 'review', label: 'بازبینی ردشده‌ها', icon: 'm12 3 10 18H2L12 3Zm0 6v4m0 3v1' },
  { id: 'status', label: 'وضعیت و اطلاعات مبدا', icon: 'M4 19V9m8 10V4m8 15v-7' },
  { id: 'excel', label: 'ورود از اکسل', icon: 'M12 16V4m-4 4 4-4 4 4M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2' },
];

const SHELL = `
  <div class="app-shell">
    <a class="skip-link" href="#workspace">رفتن به محتوای اصلی</a>
    <aside class="app-sidebar" id="app-navigation" aria-label="منوی اصلی">
      <div class="sidebar-brand">
        <span class="brand-mark" aria-hidden="true">ت</span>
        <div class="brand"><strong>تکستایل</strong><span>مدیریت سالن تولید</span></div>
        <button type="button" class="icon-button sidebar-close" data-role="menu-close" aria-label="بستن منو">×</button>
      </div>
      <span class="nav-caption">فضای کار</span>
      <nav class="sidebar-nav" aria-label="بخش‌های برنامه">
        ${TABS.map((tab) => `<button type="button" class="tab" data-tab="${tab.id}" aria-controls="view-${tab.id}"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="${tab.icon}" /></svg><span>${tab.label}</span></button>`).join('')}
      </nav>
      <div class="sidebar-bottom">
        <div class="sidebar-note"><span class="offline-symbol" aria-hidden="true">✓</span><div><strong>همراه شما، حتی آفلاین</strong><p>ثبت‌ها روی این دستگاه نگهداری و پس از اتصال ارسال می‌شوند.</p></div></div>
        <span class="user-chip" data-role="user"></span>
      </div>
    </aside>
    <button type="button" class="sidebar-scrim" data-role="menu-scrim" aria-label="بستن منو" tabindex="-1" hidden></button>
    <div class="app-main">
    <header class="app-header">
      <div class="header-row">
        <div class="header-title">
          <button type="button" class="icon-button menu-toggle" data-role="menu-toggle" aria-label="باز کردن منو" aria-controls="app-navigation" aria-expanded="false"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M4 6h16M4 12h16M4 18h16" /></svg></button>
          <div><span class="header-eyebrow">عملیات / سالن تولید</span><h1 data-role="page-title">ثبت طاقه</h1></div>
        </div>
        <div class="header-actions">
          <span class="badge" data-role="conn">آفلاین</span>
          <button type="button" class="btn btn-light" data-role="sync">همگام‌سازی اکنون</button>
        </div>
      </div>
    </header>
    <div class="workspace-status" aria-label="خلاصه وضعیت">
        <span class="badge" data-role="pending">در صف: ۰</span>
        <span class="badge" data-role="last-sync">آخرین همگام‌سازی: —</span>
        <span class="badge" data-role="lease">بازه کد: —</span>
    </div>
    <div data-role="outbox-coach-slot"></div>
    <div class="notice" data-role="notice" role="status" hidden></div>
    <main id="workspace" class="views" data-role="views" tabindex="-1"></main>
    <footer class="app-footer">
      <span>کدهای طاقه روی این دستگاه رزرو شده‌اند و پس از اتصال به سرور ارسال می‌شوند.</span>
      <span data-role="version"></span>
    </footer>
    </div>
  </div>`;

/* ------------------------------------------------------------------ auth */

async function readCachedUser(db) {
  try {
    const raw = await db.getMeta('last_user_json');
    if (!raw) return null;
    const parsed = typeof raw === 'string' ? JSON.parse(raw) : raw;
    if (parsed && (parsed.username || parsed.id)) return parsed;
    return null;
  } catch (err) {
    return null;
  }
}

async function storeUser(db, user) {
  if (!user) return;
  try {
    await db.setMeta('last_user_json', JSON.stringify({ id: user.id, username: user.username, role: user.role }));
  } catch (err) {
    /* non fatal */
  }
}

function isAuthFailure(err) {
  if (!err) return false;
  if (err.code === 'AUTH_REQUIRED') return true;
  const status = Number(err.status || err.statusCode || 0);
  return status === 401 || status === 403;
}

async function trySession(api) {
  try {
    const result = await api.getSession();
    if (result && result.user && result.ok !== false) return { ok: true, user: result.user };
    if (result && result.success === true && result.user) return { ok: true, user: result.user };
    return { ok: false, reason: 'unauth' };
  } catch (err) {
    return { ok: false, reason: isAuthFailure(err) ? 'unauth' : 'network', error: err };
  }
}

function extractUser(result) {
  if (!result) return null;
  if (result.user && typeof result.user === 'object') return result.user;
  if (result.ok === false || result.success === false) return null;
  if (result.username) return result;
  return null;
}

function redirectToPortalLogin() {
  const next = encodeURIComponent(window.location.pathname + window.location.search);
  window.location.assign(`/module-login?module=operational&next=${next}`);
}

/* Built with DOM nodes so server/error messages can never become markup. */
function renderBlocked(root, title, message) {
  root.textContent = '';
  const shell = document.createElement('div');
  shell.className = 'auth-shell';
  const card = document.createElement('div');
  card.className = 'auth-card';
  const heading = document.createElement('h1');
  heading.textContent = String(title || '');
  const body = document.createElement('p');
  body.textContent = String(message || '');
  const retry = document.createElement('button');
  retry.type = 'button';
  retry.className = 'btn btn-primary';
  retry.setAttribute('data-role', 'retry');
  retry.textContent = 'تلاش دوباره';
  retry.addEventListener('click', () => window.location.reload());
  card.appendChild(heading);
  card.appendChild(body);
  card.appendChild(retry);
  shell.appendChild(card);
  root.appendChild(shell);
}

function renderLogin(root, services, toast, cachedUser) {
  const { api, db } = services;
  root.innerHTML = `
    <div class="auth-shell">
      <div class="auth-card">
        <h1>سالن تولید — ثبت طاقه</h1>
        <p>برای استفاده از نسخه آفلاین، یک بار با حساب کاربری خود وارد شوید.</p>
        <form class="auth-form" novalidate>
          <label class="field"><span>نام کاربری</span><input name="username" autocomplete="username" required /></label>
          <label class="field"><span>رمز عبور</span><input name="password" type="password" autocomplete="current-password" required /></label>
          <button type="submit" class="btn btn-primary">ورود</button>
          <div class="error-box" role="alert" data-role="error" hidden></div>
        </form>
      </div>
    </div>`;
  const form = root.querySelector('form');
  const errorBox = root.querySelector('[data-role="error"]');
  const submit = form.querySelector('button[type="submit"]');
  if (cachedUser && cachedUser.username) form.elements.username.value = cachedUser.username;

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    const username = String(form.elements.username.value || '').trim();
    const password = String(form.elements.password.value || '');
    errorBox.hidden = true;
    if (!username || !password) {
      errorBox.textContent = 'نام کاربری و رمز عبور را وارد کنید.';
      errorBox.hidden = false;
      return;
    }
    submit.disabled = true;
    submit.textContent = 'در حال ورود...';
    try {
      const result = await api.login(username, password);
      const user = extractUser(result);
      if (!user) {
        throw new Error((result && (result.error || result.message)) || 'نام کاربری یا رمز عبور نادرست است.');
      }
      await storeUser(db, user);
      await mountApp(root, services);
    } catch (err) {
      errorBox.textContent = (err && err.message) || 'ورود انجام نشد؛ دوباره تلاش کنید.';
      errorBox.hidden = false;
      submit.disabled = false;
      submit.textContent = 'ورود';
      toast(errorBox.textContent, 'error');
    }
  });
}

async function resolveAuth(root, services, toast) {
  const { api, db, config } = services;
  const cached = await readCachedUser(db);
  if (navigator.onLine === false) {
    if (cached) return { user: cached, offline: true };
    renderBlocked(root, 'برای اولین بار به اینترنت وصل شوید', 'دستگاه هیچ نشست ذخیره‌شده‌ای ندارد. برای دریافت اطلاعات مرجع و کد طاقه، یک بار با اینترنت وارد شوید.');
    return null;
  }

  let session = await trySession(api);
  /* Portal SSO retry: only meaningful when the page is served behind the portal. */
  if (!session.ok && session.reason === 'unauth' && config.PORTAL_PREFIX && typeof api.refreshPortalSession === 'function') {
    try {
      await api.refreshPortalSession();
    } catch (err) {
      /* retry session once anyway */
    }
    session = await trySession(api);
  }

  if (session.ok) {
    await storeUser(db, session.user);
    return { user: session.user, offline: false };
  }

  if (session.reason === 'network') {
    if (cached) return { user: cached, offline: true };
    renderBlocked(root, 'برای اولین بار به اینترنت وصل شوید', 'ارتباط با سرور برقرار نشد و نشست ذخیره‌شده‌ای هم روی این دستگاه وجود ندارد.');
    return null;
  }

  if (config.PORTAL_PREFIX) {
    redirectToPortalLogin();
    return null;
  }
  renderLogin(root, services, toast, cached);
  return null;
}

/* ----------------------------------------------------------------- shell */

function safeSyncState(sync) {
  try {
    return sync && typeof sync.getState === 'function' ? sync.getState() : null;
  } catch (err) {
    return null;
  }
}

/* Local count reader for the pending badge: missing values stay unknown. */
function localCount(value) {
  if (value === null || value === undefined || value === '') return null;
  const count = Number(value);
  return Number.isFinite(count) && count >= 0 ? Math.trunc(count) : null;
}

export async function mountApp(root, services) {
  if (!root) throw new Error('mountApp: root element is required');
  if (!services || !services.db) throw new Error('mountApp: services.db is required');
  const { db, sync, config, api } = services;
  const toast = createToast();

  let auth = null;
  try {
    auth = await resolveAuth(root, services, toast);
  } catch (err) {
    renderBlocked(root, 'بارگذاری برنامه انجام نشد', (err && err.message) || 'خطای نامشخص؛ صفحه را دوباره باز کنید.');
    return;
  }
  if (!auth) return;
  if (services.onAuthenticated) services.onAuthenticated(auth.user);

  root.innerHTML = SHELL;
  const $ = (role) => root.querySelector(`[data-role="${role}"]`);
  const connBadge = $('conn');
  const pendingBadge = $('pending');
  const lastSyncBadge = $('last-sync');
  const leaseBadge = $('lease');
  const userChip = $('user');
  const syncButton = $('sync');
  const noticeBox = $('notice');
  const viewsBox = $('views');
  const versionLabel = $('version');
  const outboxCoach = createOutboxCoachPanel();
  const coachSlot = $('outbox-coach-slot');
  if (coachSlot) coachSlot.replaceWith(outboxCoach.element);
  outboxCoach.update(buildOutboxCoach({ counts: null }));
  const shell = root.querySelector('.app-shell');
  const appMain = root.querySelector('.app-main');
  const sidebar = root.querySelector('.app-sidebar');
  const menuToggle = $('menu-toggle');
  const menuScrim = $('menu-scrim');
  const mobileNavigation = window.matchMedia('(max-width: 70rem)');

  function setSidebar(open, restoreFocus = false) {
    const visible = mobileNavigation.matches && open;
    shell.classList.toggle('navigation-open', visible);
    menuToggle.setAttribute('aria-expanded', String(visible));
    menuScrim.hidden = !visible;
    sidebar.inert = mobileNavigation.matches && !visible;
    appMain.inert = visible;
    if (visible) {
      sidebar.setAttribute('role', 'dialog');
      sidebar.setAttribute('aria-modal', 'true');
    } else {
      sidebar.removeAttribute('role');
      sidebar.removeAttribute('aria-modal');
    }
    if (visible) sidebar.querySelector('[aria-current="page"], button').focus();
    else if (restoreFocus) menuToggle.focus();
  }

  menuToggle.addEventListener('click', () => setSidebar(!shell.classList.contains('navigation-open')));
  $('menu-close').addEventListener('click', () => setSidebar(false, true));
  menuScrim.addEventListener('click', () => setSidebar(false, true));
  mobileNavigation.addEventListener('change', () => setSidebar(false));
  sidebar.addEventListener('keydown', (event) => {
    if (!mobileNavigation.matches) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      setSidebar(false, true);
    }
    if (event.key !== 'Tab') return;
    const buttons = [...sidebar.querySelectorAll('button:not(:disabled)')];
    const first = buttons[0];
    const last = buttons[buttons.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  });
  setSidebar(false);

  userChip.textContent = (auth.user && auth.user.username) || 'کاربر';
  if (auth.offline) userChip.classList.add('offline-user');
  versionLabel.textContent = `نسخه ${(config && config.APP_VERSION) || '1.0.0'}`;

  let activeTab = 'entry';

  const ctx = {
    services,
    toast,
    refreshShell: () => refreshShell(),
    requestSync: (reason) => requestSync(reason),
    startResubmit: (item) => {
      setTab('entry');
      if (viewInstances.entry.startResubmit) viewInstances.entry.startResubmit(item);
    },
    isEntryResubmitting: () => Boolean(viewInstances.entry.isResubmitting && viewInstances.entry.isResubmitting()),
    applyExcelRow: (row) => {
      const entry = viewInstances.entry;
      const result = entry && typeof entry.applyExcelRow === 'function'
        ? entry.applyExcelRow(row)
        : { ok: false, reason: 'unavailable' };
      if (result && result.ok) {
        setTab('entry');
        if (typeof entry.focusMachine === 'function') entry.focusMachine();
        try {
          if (typeof window.scrollTo === 'function') window.scrollTo({ top: 0 });
        } catch (err) {
          /* scrolling to the form is best-effort */
        }
      }
      return result;
    },
    bulkSubmitExcelRows: (rows) => {
      const entry = viewInstances.entry;
      if (!entry || typeof entry.bulkSubmitExcelRows !== 'function') {
        return Promise.resolve({ ok: false, submitted: [], submittedCount: 0, requested: 0, stopped: { reason: 'unavailable' } });
      }
      return entry.bulkSubmitExcelRows(rows);
    },
    logout: () => logout(),
  };

  const viewInstances = {
    entry: createEntryForm(ctx),
    queue: createQueueView(ctx),
    review: createReviewView(ctx),
    status: createStatusView(ctx),
    excel: createExcelImportView(ctx),
  };

  function setTab(id) {
    activeTab = id;
    for (const tab of TABS) {
      const button = root.querySelector(`.tab[data-tab="${tab.id}"]`);
      if (button) {
        const selected = tab.id === id;
        button.classList.toggle('active', selected);
        if (selected) button.setAttribute('aria-current', 'page');
        else button.removeAttribute('aria-current');
      }
      const view = viewInstances[tab.id];
      if (view && view.element) view.element.hidden = tab.id !== id;
    }
    const activeView = viewInstances[id];
    if (activeView && typeof activeView.refresh === 'function') activeView.refresh();
    $('page-title').textContent = TABS.find((tab) => tab.id === id)?.label || 'سالن تولید';
    if (shell.classList.contains('navigation-open')) {
      setSidebar(false);
      viewsBox.focus({ preventScroll: true });
    }
    refreshShell();
  }

  async function safeMeta(key) {
    try {
      return await db.getMeta(key);
    } catch (err) {
      return null;
    }
  }

  async function safeLease() {
    try {
      return await db.getActiveLease('production_roll');
    } catch (err) {
      return null;
    }
  }

  let renderedNoticeKey = '';

  function renderNotice(notice) {
    const key = notice && notice.text ? `${notice.tone || ''}|${notice.text}|${notice.action ? notice.action.id : ''}` : '';
    if (key === renderedNoticeKey) return;
    renderedNoticeKey = key;
    noticeBox.textContent = '';
    if (!key) {
      noticeBox.hidden = true;
      return;
    }
    noticeBox.className = `notice notice-${notice.tone || 'info'}`;
    const text = document.createElement('span');
    text.className = 'notice-text';
    text.textContent = notice.text;
    noticeBox.appendChild(text);
    if (notice.action) {
      const action = document.createElement('button');
      action.type = 'button';
      action.className = 'btn btn-ghost notice-action';
      action.dataset.noticeAction = notice.action.id;
      action.textContent = notice.action.label;
      action.addEventListener('click', () => handleNoticeAction(notice.action.id, action));
      noticeBox.appendChild(action);
    }
    noticeBox.hidden = false;
  }

  async function handleNoticeAction(id, button) {
    if (id === 'relogin') {
      if (config.PORTAL_PREFIX) redirectToPortalLogin();
      else window.location.reload();
      return;
    }
    if (id === 'refresh-refs') {
      if (navigator.onLine === false) {
        toast('برای به‌روزرسانی اطلاعات مرجع به اینترنت وصل شوید.', 'error');
        return;
      }
      if (!sync || typeof sync.refreshBootstrap !== 'function') {
        toast('به‌روزرسانی اطلاعات مرجع در این نسخه در دسترس نیست.', 'error');
        return;
      }
      if (button) button.disabled = true;
      try {
        const ok = await sync.refreshBootstrap();
        toast(
          ok ? 'اطلاعات مرجع به‌روزرسانی شد.' : 'دریافت اطلاعات مرجع از مبدا انجام نشد؛ اتصال و نشست کاربری را بررسی کنید.',
          ok ? 'success' : 'error'
        );
      } catch (err) {
        toast((err && err.message) || 'به‌روزرسانی اطلاعات مرجع انجام نشد.', 'error');
      } finally {
        if (button) button.disabled = false;
        refreshShell();
      }
      return;
    }
    if (id === 'apply-update') {
      const apply = services.swUpdate && typeof services.swUpdate.apply === 'function' ? services.swUpdate.apply : window.__offlineSalonApplySwUpdate;
      if (typeof apply === 'function') {
        try {
          apply();
          return;
        } catch (err) {
          /* fall through to manual reload guidance */
        }
      }
      toast('بارگذاری نسخه جدید انجام نشد؛ صفحه را دستی بازخوانی کنید.', 'error');
    }
  }

  /* A snapshot read is never reported as an empty object: callers must be
   * able to tell "loaded" from "absent" and "the read failed". Only a loaded
   * snapshot with a usable load time is fresh, per referenceSnapshotStatus(). */
  async function readSnapshot() {
    if (typeof db.getRefSnapshotMeta !== 'function') {
      return { state: 'missing', snapshot: null };
    }
    try {
      const snapshot = await db.getRefSnapshotMeta();
      if (!snapshot || typeof snapshot !== 'object') {
        return { state: 'missing', snapshot: null };
      }
      return { state: 'loaded', snapshot };
    } catch (err) {
      return { state: 'error', snapshot: null };
    }
  }

  async function refreshShell() {
    const flags = syncFlags(safeSyncState(sync));
    const online = navigator.onLine !== false && flags.onlineFlag;
    connBadge.textContent = online ? 'آنلاین' : 'آفلاین';
    connBadge.className = `badge ${online ? 'badge-online' : 'badge-offline'}`;

    /* A failed/partial local read is UNKNOWN, never a reassuring zero. */
    let counts = null;
    try {
      const loaded = await db.outboxCounts();
      counts = loaded && typeof loaded === 'object' ? loaded : null;
    } catch (err) {
      counts = null;
    }
    const pending = localCount(counts && counts.pending);
    const sending = localCount(counts && counts.sending);
    pendingBadge.textContent = pending === null || sending === null
      ? 'در صف: نامعلوم'
      : `در صف: ${faInt(pending + sending)}`;

    const lastSync = flags.lastSyncAt || (await safeMeta('last_sync_at'));
    lastSyncBadge.textContent = lastSync ? `آخرین همگام‌سازی: ${formatRelativeFa(lastSync)}` : 'آخرین همگام‌سازی: —';

    const lease = await safeLease();
    if (lease) {
      const remaining = Math.max(0, Number(lease.end_code) - Number(lease.next_code) + 1);
      leaseBadge.textContent = `بازه کد: ${lease.start_code}–${lease.end_code} (${faInt(remaining)} باقی)`;
    } else {
      leaseBadge.textContent = 'بازه کد: —';
    }

    syncButton.disabled = flags.running;
    syncButton.textContent = flags.running ? 'در حال همگام‌سازی…' : 'همگام‌سازی اکنون';

    const snapshotRead = await readSnapshot();
    const snapshot = snapshotRead.state === 'loaded' ? snapshotRead.snapshot : null;
    if (snapshot && !snapshot.storageMode && flags.storageMode) snapshot.storageMode = flags.storageMode;
    const sw = services.swUpdate;
    const staleMs = (config && config.SNAPSHOT_STALE_MS) || 600000;
    renderNotice(
      buildShellNotice({
        flags,
        online,
        snapshot,
        swSupported: sw && typeof sw.supported === 'boolean' ? sw.supported : null,
        staleMs,
      })
    );
    /* Missing/unreadable metadata is UNKNOWN, never "fresh": it must warn
     * even when the local counts are all zero and connectivity is online. */
    const snapshotStatus = snapshotRead.state === 'error'
      ? SNAPSHOT_STATUS.ERROR
      : referenceSnapshotStatus(snapshot, Date.now(), staleMs);
    /* Read-only local coach: counts come from the same local outboxCounts()
     * snapshot above; update() only writes text and never triggers sync. */
    outboxCoach.update(
      buildOutboxCoach({
        counts,
        online,
        snapshotStatus,
      })
    );
  }

  /* Manual triggers await the run and report the real outcome; automatic
   * triggers stay quiet so background retries do not spam toasts. */
  async function requestSync(reason) {
    const why = reason || 'manual';
    if (!sync || typeof sync.requestSync !== 'function') {
      if (why === 'manual') toast('همگام‌سازی در این نسخه در دسترس نیست.', 'error');
      return { skipped: 'unavailable' };
    }
    if (why === 'manual' && navigator.onLine === false) {
      toast('اتصال به اینترنت برقرار نیست؛ طاقه‌ها در صف می‌مانند.', 'error');
      return { skipped: 'offline' };
    }
    try {
      const result = await sync.requestSync(why);
      if (why === 'manual') {
        const feedback = syncFeedback(result);
        if (feedback.message) toast(feedback.message, feedback.kind, feedback.kind === 'error' ? 7000 : 4500);
      }
      refreshShell();
      return result;
    } catch (err) {
      if (why === 'manual') toast((err && err.message) || 'درخواست همگام‌سازی انجام نشد.', 'error');
      return { skipped: 'error' };
    }
  }

  async function logout() {
    let counts = {};
    try {
      counts = (await db.outboxCounts()) || {};
    } catch (err) {
      counts = {};
    }
    const pending = Number(counts.pending || 0) + Number(counts.sending || 0);
    if (pending > 0 && !window.confirm(`هنوز ${faInt(pending)} طاقه ارسال‌نشده دارید. با خروج، ارسال آن‌ها تا ورود دوباره متوقف می‌شود. خارج می‌شوید؟`)) return;
    clearEntryDraft();
    try {
      await db.setMeta('last_user_json', '');
    } catch (err) {
      /* continue with logout */
    }
    if (config.PORTAL_PREFIX && navigator.onLine !== false) {
      window.location.assign(config.PORTAL_LOGOUT_URL || '/module-logout?module=operational&login=1');
      return;
    }
    if (navigator.onLine !== false && api && typeof api.logout === 'function') {
      try {
        await api.logout();
      } catch (err) {
        /* local logout still applies */
      }
    }
    window.location.reload();
  }

  for (const tab of TABS) {
    const button = root.querySelector(`.tab[data-tab="${tab.id}"]`);
    if (button) button.addEventListener('click', () => setTab(tab.id));
    const view = viewInstances[tab.id];
    if (view && view.element) {
      view.element.id = `view-${tab.id}`;
      view.element.setAttribute('aria-label', tab.label);
      view.element.hidden = true;
      viewsBox.appendChild(view.element);
    }
  }

  syncButton.addEventListener('click', async () => {
    if (navigator.onLine === false) {
      toast('اتصال به اینترنت برقرار نیست؛ طاقه‌ها در صف می‌مانند.', 'error');
      return;
    }
    await requestSync('manual');
  });

  let refreshTimer = 0;
  function scheduleActiveRefresh(delay = 400) {
    window.clearTimeout(refreshTimer);
    refreshTimer = window.setTimeout(() => {
      const view = viewInstances[activeTab];
      if (view && typeof view.refresh === 'function') view.refresh();
      refreshShell();
    }, delay);
  }

  let unsubscribe = null;
  try {
    if (sync && typeof sync.subscribe === 'function') {
      unsubscribe = sync.subscribe(() => scheduleActiveRefresh(300));
    }
  } catch (err) {
    unsubscribe = null;
  }

  let unsubscribeDb = null;
  try {
    if (typeof db.onDbChange === 'function') {
      unsubscribeDb = db.onDbChange(() => scheduleActiveRefresh(300));
    }
  } catch (err) {
    unsubscribeDb = null;
  }

  let channel = null;
  try {
    channel = new BroadcastChannel((config && config.BROADCAST_CHANNEL) || 'offline-salon');
    channel.addEventListener('message', () => scheduleActiveRefresh(500));
  } catch (err) {
    channel = null;
  }

  window.addEventListener('online', () => {
    toast('اتصال برقرار شد؛ همگام‌سازی آغاز می‌شود.', 'success');
    refreshShell();
    requestSync('online');
    scheduleActiveRefresh(600);
  });
  window.addEventListener('offline', () => {
    toast('اتصال قطع شد؛ ثبت آفلاین ادامه دارد.', 'info');
    refreshShell();
  });
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') {
      refreshShell();
      scheduleActiveRefresh(600);
    }
  });

  const shellTimer = window.setInterval(() => refreshShell(), 30000);
  window.addEventListener('beforeunload', () => {
    window.clearInterval(shellTimer);
    if (typeof unsubscribe === 'function') unsubscribe();
    if (typeof unsubscribeDb === 'function') unsubscribeDb();
    if (channel) {
      try {
        channel.close();
      } catch (err) {
        /* ignore */
      }
    }
  });

  setTab('entry');
  refreshShell();
  if (navigator.onLine !== false && sync && typeof sync.requestSync === 'function') {
    try {
      sync.requestSync('boot');
    } catch (err) {
      /* the sync engine also triggers on its own boot hook */
    }
  }
  return { setTab, refreshShell };
}
