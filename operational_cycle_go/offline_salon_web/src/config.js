/* Runtime configuration for the offline salon PWA.
 * Everything here is resolved once at module load so the rest of the app can
 * treat `config` as a frozen constant bag. */

const win = typeof window !== 'undefined' ? window : {};
const loc = win.location || { pathname: '/', port: '' };

function envValue(name) {
  try {
    const env = import.meta.env;
    return env && env[name] ? String(env[name]) : '';
  } catch (err) {
    return '';
  }
}

function isDevServer() {
  if (loc.port === '5175') return true;
  try {
    return Boolean(import.meta.env && import.meta.env.DEV);
  } catch (err) {
    return false;
  }
}

function resolveApiBase() {
  if (win.ERP_OPERATIONAL_API) return String(win.ERP_OPERATIONAL_API);
  const fromEnv = envValue('VITE_API_BASE');
  if (fromEnv) return fromEnv;
  const pathname = loc.pathname || '/';
  if (pathname.startsWith('/operational/')) return '/api/operational/api';
  if (isDevServer()) return 'http://localhost:8091/api';
  return '/api';
}

function trimTrailingSlashes(value) {
  return String(value || '').replace(/\/+$/, '');
}

export const PORTAL_PREFIX = win.ERP_PORTAL_PREFIX ? String(win.ERP_PORTAL_PREFIX) : '';

export const config = Object.freeze({
  APP_VERSION: typeof __APP_VERSION__ === 'undefined' ? '1.0.0' : String(__APP_VERSION__),
  API_BASE: trimTrailingSlashes(resolveApiBase()),
  SYNC_INTERVAL_MS: 300000,
  LEASE_LOW_WATER: 5,
  BATCH_LIMIT: 25,
  REQUEST_TIMEOUT_MS: 20000,
  SESSION_TIMEOUT_MS: 15000,
  PORTAL_PREFIX,
  PORTAL_SSO_URL: win.ERP_PORTAL_OPERATIONAL_SESSION
    ? String(win.ERP_PORTAL_OPERATIONAL_SESSION)
    : '/api/portal/operational-session',
  PORTAL_LOGOUT_URL: PORTAL_PREFIX ? '/module-logout?module=operational&login=1' : '',
  PORTAL_LOGIN_URL: PORTAL_PREFIX ? '/module-login?module=operational&login=1' : '',
  SNAPSHOT_STALE_MS: 600000,
  MAX_BATCHES_PER_RUN: 4,
  BROADCAST_CHANNEL: 'offline-salon',
  DB_OWNER_LOCK: 'offline-salon-db-owner',
  SYNC_LOCK: 'offline-salon-sync',
  META_KEYS: Object.freeze({
    SCHEMA_VERSION: 'schema_version',
    DEVICE_ID: 'device_id',
    SNAPSHOT_VERSION: 'snapshot_version',
    SNAPSHOT_LOADED_AT: 'snapshot_loaded_at',
    LAST_SYNC_AT: 'last_sync_at',
    LAST_SYNC_ERROR: 'last_sync_error',
    BACKOFF_UNTIL: 'backoff_until',
    SYNC_ATTEMPTS: 'sync_attempts',
    LAST_USER_JSON: 'last_user_json',
    ACTIVE_LEASE: 'active_lease_production_roll',
  }),
});

export default config;
