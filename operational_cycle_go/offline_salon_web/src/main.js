/* Offline Salon PWA entry point.
 *
 * Boot order:
 *  1. Register the hand-written service worker (secure context only).
 *  2. Take the cross-tab DB owner Web Lock; non-owner tabs show a blocking card
 *     with the message «این برنامه در تب دیگری باز است؛ همان تب را استفاده کنید».
 *  3. Start the SQLite worker, recover stale `sending` rows, create services.
 *  4. Mount the UI (`src/ui/app.js` -> mountApp(root, services)) and start sync. */

import { config } from './config.js';
import { createApi } from './api.js';
import * as db from './db/db.client.js';
import { createSyncEngine } from './sync/syncEngine.js';
import { createSessionLifecycle } from './sessionLifecycle.js';

const swUpdate = {
  supported: false,
  available: false,
  registration: null,
  waiting: null,
  apply: applyServiceWorkerUpdate,
};

let syncRef = null;
let starting = false;
let lockHeld = false;

const pwaInstall = {
  prompt: null,
  button: null,
};

function setupPwaInstall() {
  const standalone = window.matchMedia('(display-mode: standalone)').matches || window.navigator.standalone === true;
  if (standalone) return;

  const removeButton = () => {
    if (pwaInstall.button) pwaInstall.button.remove();
    pwaInstall.button = null;
  };

  const createButton = () => {
    if (pwaInstall.button || !document.body) return;
    const button = document.createElement('button');
    button.type = 'button';
    button.textContent = 'نصب اپ آفلاین سالن روی دستگاه';
    button.setAttribute('aria-label', 'نصب اپ آفلاین سالن روی دستگاه');
    button.style.cssText =
      'position:fixed;left:18px;bottom:18px;z-index:2147483647;border:1px solid #9ae6b4;' +
      'border-radius:999px;padding:12px 18px;background:#176b5b;color:#fff;' +
      'font:700 14px Tahoma,Arial;box-shadow:0 8px 28px #0006;cursor:pointer;';
    button.addEventListener('click', async () => {
      if (!pwaInstall.prompt) {
        window.alert('از منوی مرورگر گزینه «نصب برنامه» یا «افزودن به صفحه اصلی» را انتخاب کنید.');
        return;
      }
      pwaInstall.prompt.prompt();
      await pwaInstall.prompt.userChoice;
      pwaInstall.prompt = null;
    });
    pwaInstall.button = button;
    document.body.appendChild(button);
  };

  window.addEventListener('beforeinstallprompt', (event) => {
    event.preventDefault();
    pwaInstall.prompt = event;
    createButton();
  });
  window.addEventListener('appinstalled', removeButton);
  if (new URLSearchParams(window.location.search).get('install') === '1') createButton();
}

function dispatchSwUpdate() {
  try {
    window.dispatchEvent(
      new CustomEvent('offline-salon-sw-update', {
        detail: { available: swUpdate.available, supported: swUpdate.supported },
      })
    );
  } catch (err) {
    /* CustomEvent unavailable */
  }
}

function markUpdateReady(worker) {
  swUpdate.waiting = worker || null;
  swUpdate.available = true;
  if (syncRef && typeof syncRef.setUpdateAvailable === 'function') syncRef.setUpdateAvailable(true);
  dispatchSwUpdate();
}

function watchInstalling(registration, worker) {
  if (!worker) return;
  worker.addEventListener('statechange', () => {
    if (worker.state === 'installed' && navigator.serviceWorker.controller) {
      markUpdateReady(worker);
    }
  });
}

function applyServiceWorkerUpdate() {
  const waiting = swUpdate.waiting || (swUpdate.registration && swUpdate.registration.waiting) || null;
  if (!waiting) {
    window.location.reload();
    return;
  }
  let reloaded = false;
  const reload = () => {
    if (reloaded) return;
    reloaded = true;
    window.location.reload();
  };
  navigator.serviceWorker.addEventListener('controllerchange', reload);
  waiting.postMessage({ type: 'SKIP_WAITING' });
  // Some browsers keep a page on the old controller briefly after skipWaiting.
  // Reload once regardless so the user is not left on a stale shell.
  window.setTimeout(reload, 1500);
}

function setupServiceWorker() {
  swUpdate.supported = 'serviceWorker' in navigator && window.isSecureContext === true;
  if (!swUpdate.supported) {
    dispatchSwUpdate();
    return;
  }
  const register = async () => {
    try {
      const registration = await navigator.serviceWorker.register('./sw.js?v=2', { scope: './' });
      swUpdate.registration = registration;
      if (registration.waiting && navigator.serviceWorker.controller) markUpdateReady(registration.waiting);
      if (registration.installing) watchInstalling(registration, registration.installing);
      registration.addEventListener('updatefound', () => watchInstalling(registration, registration.installing));
    } catch (err) {
      console.warn('[sw] registration failed', err);
    }
  };
  if (document.readyState === 'complete') register();
  else window.addEventListener('load', register, { once: true });
}

/* Resolves { owner: true } while holding the lock for the tab lifetime, or
 * { owner: false } immediately when another tab owns the DB. */
function acquireOwnership() {
  const locks = typeof navigator !== 'undefined' ? navigator.locks : null;
  if (!locks || typeof locks.request !== 'function') {
    db.setOwnerState('unsupported');
    return Promise.resolve({ owner: false, unsupported: true });
  }
  return new Promise((resolve) => {
    locks
      .request(config.DB_OWNER_LOCK, { ifAvailable: true }, (lock) => {
        if (!lock) {
          db.setOwnerState('blocked');
          resolve({ owner: false });
          return undefined;
        }
        lockHeld = true;
        db.setOwnerState('owner');
        resolve({ owner: true });
        /* Keep the callback pending so the lock is held until the tab closes. */
        return new Promise(() => {});
      })
      .catch((err) => {
        console.warn('[db] ownership lock failed', err);
        resolve({ owner: false, error: err });
      });
  });
}

function clearCard(root) {
  while (root.firstChild) root.removeChild(root.firstChild);
}

function cardShell(root, title, message) {
  clearCard(root);
  const wrap = document.createElement('div');
  wrap.setAttribute('dir', 'rtl');
  wrap.lang = 'fa';
  wrap.style.cssText =
    'max-width:460px;margin:12vh auto 0;padding:24px;border-radius:14px;background:#fff;color:#1f2d2a;' +
    'font-family:Tahoma,Arial,sans-serif;line-height:1.9;box-shadow:0 10px 30px rgba(0,0,0,.18);text-align:center;';
  const heading = document.createElement('h1');
  heading.textContent = title;
  heading.style.cssText = 'font-size:19px;margin:0 0 10px;color:#176b5b;';
  const body = document.createElement('p');
  body.textContent = message;
  body.style.cssText = 'margin:0 0 18px;font-size:15px;';
  wrap.appendChild(heading);
  wrap.appendChild(body);
  root.appendChild(wrap);
  return wrap;
}

function renderBlockedCard(root, message) {
  const wrap = cardShell(root, 'سالن تولید — ثبت طاقه', message || 'این برنامه در تب دیگری باز است؛ همان تب را استفاده کنید');
  const button = document.createElement('button');
  button.type = 'button';
  button.textContent = 'تلاش دوباره';
  button.style.cssText =
    'min-height:44px;padding:10px 22px;border:0;border-radius:10px;background:#176b5b;color:#fff;' +
    'font-family:inherit;font-size:15px;cursor:pointer;';
  button.addEventListener('click', () => {
    button.disabled = true;
    button.textContent = 'در حال بررسی...';
    start();
  });
  wrap.appendChild(button);

}

function showPaused(root, reopen) {
  const dialog = document.createElement('dialog');
  dialog.style.cssText = 'border:0;border-radius:16px;padding:0;max-width:96vw';
  dialog.setAttribute('aria-label', 'توقف اپ آفلاین سالن');
  dialog.addEventListener('cancel', event => event.preventDefault());
  const panel = cardShell(dialog, 'نشست آفلاین متوقف شد', 'درخواست توقف از مدیریت سالن دریافت شد. فرم و صف ارسال شما در این پنجره حفظ شده‌اند.');
  panel.style.margin = '0';
  const button = document.createElement('button');
  button.type = 'button';
  button.textContent = 'باز کردن دوباره برنامه';
  button.style.cssText = 'padding:12px 20px;border:0;border-radius:10px;background:#176b5b;color:white;font:inherit;cursor:pointer';
  button.addEventListener('click', () => {
    dialog.remove();
    root.inert = false;
    reopen();
  }, { once: true });
  panel.appendChild(button);
  root.inert = true;
  document.body.appendChild(dialog);
  dialog.showModal();
}

function renderDbErrorCard(root, err) {
  const message =
    (err && err.message) ||
    'ذخیره‌سازی محلی راه‌اندازی نشد؛ اگر مرورگر در حالت ناشناس است، پنجره عادی را امتحان کنید.';
  const wrap = cardShell(root, 'خطا در راه‌اندازی', message);
  const button = document.createElement('button');
  button.type = 'button';
  button.textContent = 'تلاش دوباره';
  button.style.cssText =
    'min-height:44px;padding:10px 22px;border:0;border-radius:10px;background:#176b5b;color:#fff;' +
    'font-family:inherit;font-size:15px;cursor:pointer;';
  button.addEventListener('click', () => {
    button.disabled = true;
    start();
  });
  wrap.appendChild(button);
}

async function start() {
  if (starting) return;
  const root = document.getElementById('app');
  if (!root) return;
  starting = true;
  try {
    if (!lockHeld) {
      const ownership = await acquireOwnership();
      if (!ownership.owner) {
        renderBlockedCard(root, ownership.unsupported
          ? 'برای جلوگیری از ثبت هم‌زمان، برنامه را در نسخه جدید مرورگر و با اتصال امن باز کنید.'
          : 'برنامه در پنجره دیگری باز است. به همان پنجره برگردید یا آن را ببندید و سپس تلاش دوباره را بزنید.');
        return;
      }
    }

    let dbInfo = null;
    try {
      dbInfo = await db.initDb();
    } catch (err) {
      console.error('[boot] DB init failed', err);
      renderDbErrorCard(root, err);
      return;
    }

    try {
      await db.recoverStaleSending();
    } catch (err) {
      console.warn('[boot] recoverStaleSending failed', err);
    }

    const api = createApi(config);
    const lifecycle = createSessionLifecycle({
      api, deviceId: dbInfo.deviceId,
      getQueueSummary: () => db.outboxCounts(),
      onStart: () => sync.start(),
      onPause: reopen => {
        sync.stop();
        showPaused(root, reopen);
      },
    });
    const sync = createSyncEngine({ config, api: lifecycle.syncApi, db, dbInfo });
    syncRef = sync;
    if (swUpdate.available) sync.setUpdateAvailable(true);

    const services = {
      config, api, db, sync, swUpdate,
      requestCodeLease: payload => lifecycle.syncApi.requestCodeLease(payload),
      onAuthenticated: lifecycle.authenticate,
    };
    const { mountApp } = await import('./ui/app.js');
    if (typeof mountApp !== 'function') throw new Error('mountApp export missing');
    await mountApp(root, services);
  } catch (err) {
    console.error('[boot] failed', err);
    const root2 = document.getElementById('app');
    if (root2) renderDbErrorCard(root2, err && err.message ? { message: String(err.message) } : null);
  } finally {
    starting = false;
  }
}

function boot() {
  setupPwaInstall();
  setupServiceWorker();
  start();
}

if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot, { once: true });
else boot();
