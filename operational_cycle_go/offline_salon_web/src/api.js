/* Fetch wrapper for the operational API.
 * - credentials: 'include' everywhere (operational_session cookie via portal)
 * - AbortController timeout on every request
 * - Persian error messages; `ApiError.kind` lets the sync engine decide between
 *   network / timeout / auth / server / http (validation) / parse outcomes. */

import { config } from './config.js';

export class ApiError extends Error {
  constructor(message, { kind = 'http', status = 0, code = '', data = null } = {}) {
    super(message);
    this.name = 'ApiError';
    this.kind = kind;
    this.status = status;
    this.code = code;
    this.data = data;
  }
}

const MSG_NETWORK = 'ارتباط با سرور برقرار نشد؛ اتصال شبکه را بررسی کنید';
const MSG_TIMEOUT = 'پاسخی از سرور دریافت نشد؛ دوباره تلاش کنید';
const MSG_AUTH = 'نشست شما معتبر نیست. دوباره وارد شوید.';
const MSG_FORBIDDEN = 'دسترسی لازم برای این عملیات را ندارید';
const MSG_SERVER = 'خطای سرور؛ لطفاً دوباره تلاش کنید';
const MSG_BAD_REQUEST = 'درخواست انجام نشد؛ اطلاعات ارسالی را بررسی کنید';
const MSG_BAD_RESPONSE = 'پاسخ سرور قابل خواندن نیست؛ دوباره تلاش کنید';

function isAbortError(err, signal) {
  if (signal && signal.aborted) return true;
  return Boolean(err && (err.name === 'AbortError' || err.code === 20));
}

function serverMessageOf(data) {
  if (!data || typeof data !== 'object') return '';
  if (typeof data.error === 'string' && data.error.trim()) return data.error.trim();
  if (typeof data.message === 'string' && data.message.trim()) return data.message.trim();
  return '';
}

export function createApi(cfg = config) {
  const base = String(cfg.API_BASE || '').replace(/\/+$/, '');
  const defaultTimeout = Number(cfg.REQUEST_TIMEOUT_MS) || 20000;
  const sessionTimeout = Number(cfg.SESSION_TIMEOUT_MS) || 15000;

  async function rawRequest(url, { method = 'GET', body, timeout = defaultTimeout, headers = {}, cache, keepalive } = {}) {
    const controller = new AbortController();
    const timer = setTimeout(() => {
      try {
        controller.abort();
      } catch (err) {
        /* ignore */
      }
    }, timeout);
    let response;
    try {
      const init = {
        method,
        credentials: 'include',
        signal: controller.signal,
        headers: { Accept: 'application/json', ...headers },
      };
      if (cache) init.cache = cache;
      if (keepalive) init.keepalive = true;
      if (body !== undefined) {
        init.headers['Content-Type'] = 'application/json';
        init.body = JSON.stringify(body);
      }
      response = await fetch(url, init);
    } catch (err) {
      if (isAbortError(err, controller.signal)) throw new ApiError(MSG_TIMEOUT, { kind: 'timeout' });
      throw new ApiError(MSG_NETWORK, { kind: 'network' });
    } finally {
      clearTimeout(timer);
    }

    const status = response.status;
    let text = '';
    try {
      text = await response.text();
    } catch (err) {
      text = '';
    }
    let data = null;
    let parseFailed = false;
    if (text) {
      try {
        data = JSON.parse(text);
      } catch (err) {
        parseFailed = true;
      }
    }
    const serverMessage = serverMessageOf(data);

    if (!response.ok) {
      if (status === 401) {
        throw new ApiError(serverMessage || MSG_AUTH, { kind: 'auth', status, code: 'AUTH_REQUIRED', data });
      }
      if (status === 403) {
        throw new ApiError(serverMessage || MSG_FORBIDDEN, { kind: 'auth', status, code: 'FORBIDDEN', data });
      }
      if (status >= 500) {
        throw new ApiError(serverMessage || MSG_SERVER, { kind: 'server', status, data });
      }
      throw new ApiError(serverMessage || MSG_BAD_REQUEST, { kind: 'http', status, data });
    }
    if (parseFailed) throw new ApiError(MSG_BAD_RESPONSE, { kind: 'parse', status });
    return data == null ? {} : data;
  }

  function request(path, options) {
    return rawRequest(base + path, options);
  }

  /* Returns {ok:true, user, menus} or {ok:false, authRequired|networkError, message}.
   * Never throws: the sync engine and boot sequence inspect the flags. */
  async function getSession() {
    try {
      const data = await request('/session', { timeout: sessionTimeout });
      if (!data || data.success === false) {
        return { ok: false, message: serverMessageOf(data) || MSG_AUTH };
      }
      return {
        ok: true,
        user: data.user || null,
        menus: Array.isArray(data.menus) ? data.menus : [],
      };
    } catch (err) {
      if (err instanceof ApiError && (err.kind === 'auth' || err.kind === 'http')) {
        return { ok: false, authRequired: true, message: err.message };
      }
      const message = err instanceof ApiError ? err.message : MSG_NETWORK;
      return { ok: false, networkError: true, message };
    }
  }

  /* Portal SSO handshake: asks the portal to mint a fresh operational session. */
  async function refreshPortalSession() {
    try {
      await rawRequest(cfg.PORTAL_SSO_URL, { timeout: sessionTimeout, headers: { Accept: 'application/json' } });
      return true;
    } catch (err) {
      return false;
    }
  }

  async function login(username, password) {
    const data = await request('/login', {
      method: 'POST',
      body: { username: String(username || '').trim(), password: String(password || '') },
      timeout: sessionTimeout,
    });
    if (data.success === false) {
      throw new ApiError(serverMessageOf(data) || 'نام کاربری یا رمز عبور درست نیست', { kind: 'http', status: 400, data });
    }
    return {
      ok: true,
      user: data.user || null,
      menus: Array.isArray(data.menus) ? data.menus : [],
    };
  }

  async function logout() {
    try {
      await request('/logout', { method: 'POST', timeout: 8000 });
      return true;
    } catch (err) {
      return false;
    }
  }

  async function fetchBootstrap(deviceId) {
    const query = deviceId ? `?device_id=${encodeURIComponent(String(deviceId))}` : '';
    const data = await request(`/offline-salon/bootstrap${query}`, { cache: 'no-store' });
    if (!data || data.success === false) {
      throw new ApiError(serverMessageOf(data) || 'دریافت اطلاعات مرجع انجام نشد', { kind: 'http', data });
    }
    return data;
  }

  async function requestCodeLease(body) {
    const data = await request('/offline-salon/code-lease', { method: 'POST', body: body || {} });
    if (!data || data.success === false) {
      throw new ApiError(serverMessageOf(data) || 'دریافت بازه کد طاقه انجام نشد', { kind: 'http', data });
    }
    return data;
  }

  async function postSync(batch) {
    const data = await request('/offline-salon/sync', { method: 'POST', body: batch || {} });
    if (!data || data.success === false) {
      throw new ApiError(serverMessageOf(data) || 'ثبت اطلاعات در سرور انجام نشد؛ دوباره تلاش کنید', {
        kind: 'server',
        data,
      });
    }
    return data;
  }

  return {
    postPresence(body) {
      return request('/offline-salon/presence', {
        method: 'POST', body, timeout: 8000, keepalive: body.action === 'close',
      });
    },
    getSession,
    refreshPortalSession,
    login,
    logout,
    fetchBootstrap,
    requestCodeLease,
    postSync,
  };
}

export default createApi;
