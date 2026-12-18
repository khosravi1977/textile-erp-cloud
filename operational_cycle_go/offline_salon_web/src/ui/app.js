/* App shell: auth bootstrap, header/status bar, tabs, view wiring. */
import { createToast } from './toast.js';
import { createEntryForm } from './entryForm.js';
import { createQueueView } from './queueView.js';
import { createReviewView } from './reviewView.js';
import { createStatusView } from './statusView.js';
import { faInt, formatRelativeFa } from './format.js';

const TABS = [
  { id: 'entry', label: 'ثبت طاقه', icon: 'M12 5v14M5 12h14' },
  { id: 'queue', label: 'صف ارسال', icon: 'M4 6h16M4 12h10M4 18h7m5-4 4 4-4 4m4-4h-7' },
  { id: 'review', label: 'بازبینی ردشده‌ها', icon: 'm12 3 10 18H2L12 3Zm0 6v4m0 3v1' },
  { id: 'status', label: 'وضعیت و اطلاعات مبدا', icon: 'M4 19V9m8 10V4m8 15v-7' },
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

function renderBlocked(root, title, message) {
  root.innerHTML = `
    <div class="auth-shell">
      <div class="auth-card">
        <h1>${title}</h1>
        <p>${message}</p>
        <button type="button" class="btn btn-primary" data-role="retry">تلاش دوباره</button>
      </div>
    </div>`;
  root.querySelector('[data-role="retry"]').addEventListener('click', () => window.location.reload());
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

/* Normalizes the sync engine state bag across snake_case / camelCase shapes. */
function syncFlags(state) {
  const raw = state || {};
  const running = Boolean(raw.running || raw.active || raw.inFlight || raw.syncing);
  const authRequired = Boolean(raw.authRequired || raw.auth_required || raw.authExpired);
  const lastSyncAt = raw.lastSyncAt || raw.last_sync_at || '';
  const lastError = raw.lastError || raw.last_error || '';
  const backoffUntil = raw.backoffUntil || raw.backoff_until || '';
  const onlineFlag = raw.online === false ? false : true;
  return { running, authRequired, lastSyncAt, lastError, backoffUntil, onlineFlag };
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
    logout: () => logout(),
  };

  const viewInstances = {
    entry: createEntryForm(ctx),
    queue: createQueueView(ctx),
    review: createReviewView(ctx),
    status: createStatusView(ctx),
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

  async function refreshShell() {
    const flags = syncFlags(safeSyncState(sync));
    const online = navigator.onLine !== false && flags.onlineFlag;
    connBadge.textContent = online ? 'آنلاین' : 'آفلاین';
    connBadge.className = `badge ${online ? 'badge-online' : 'badge-offline'}`;

    let counts = { pending: 0, sending: 0 };
    try {
      counts = (await db.outboxCounts()) || counts;
    } catch (err) {
      /* keep zeros */
    }
    pendingBadge.textContent = `در صف: ${faInt((counts.pending || 0) + (counts.sending || 0))}`;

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

    let notice = '';
    if (flags.authRequired) notice = 'نشست شما منقضی شده است؛ برای همگام‌سازی دوباره وارد شوید.';
    else if (online && flags.lastError) notice = String(flags.lastError);
    noticeBox.textContent = notice;
    noticeBox.hidden = !notice;
  }

  function requestSync(reason) {
    if (!sync || typeof sync.requestSync !== 'function') {
      toast('همگام‌سازی در این نسخه در دسترس نیست.', 'error');
      return;
    }
    try {
      sync.requestSync(reason || 'manual');
    } catch (err) {
      toast((err && err.message) || 'درخواست همگام‌سازی انجام نشد.', 'error');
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

  syncButton.addEventListener('click', () => {
    if (navigator.onLine === false) {
      toast('اتصال به اینترنت برقرار نیست؛ طاقه‌ها در صف می‌مانند.', 'error');
      return;
    }
    requestSync('manual');
    toast('درخواست همگام‌سازی ثبت شد.', 'info');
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
