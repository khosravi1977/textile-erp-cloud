/* Offline Salon PWA - hand written service worker (stamped with the release digest at build time).
 * Cache prefix offline-salon-shell- is reserved for this app.
 * Never calls skipWaiting() automatically; the page asks for it via {type:'SKIP_WAITING'}.
 */
const CACHE_PREFIX = 'offline-salon-shell-';
const BUILD_ID = '__OFFLINE_SALON_BUILD_ID__';
const CACHE_NAME = CACHE_PREFIX + BUILD_ID;

const SCOPE_URL = new URL(self.registration.scope);
const ROOT_URL = new URL('./', SCOPE_URL).href;
const INDEX_URL = new URL('./index.html', SCOPE_URL).href;
const MANIFEST_URL = new URL('./manifest.webmanifest', SCOPE_URL).href;
const ASSET_MANIFEST_URL = new URL('./asset-manifest.json', SCOPE_URL).href;

/* Expected content-type fragments per file extension. A portal redirect to the
 * login page (text/html) for a .js file must fail the precache, never be cached. */
const EXPECTED_TYPES = {
  html: ['text/html'],
  js: ['javascript', 'ecmascript'],
  css: ['text/css'],
  wasm: ['application/wasm', 'application/octet-stream'],
  json: ['application/json'],
  webmanifest: ['application/manifest+json', 'application/json'],
  png: ['image/png'],
  svg: ['image/svg+xml'],
  ico: ['image/'],
  txt: ['text/plain'],
  woff: ['font/woff', 'application/font-woff', 'application/octet-stream'],
  woff2: ['font/woff2', 'application/font-woff2', 'application/octet-stream'],
};

function expectedTypesFor(url) {
  let pathname = '';
  try {
    pathname = new URL(url).pathname.toLowerCase();
  } catch (err) {
    return null;
  }
  if (pathname === '/' || pathname.endsWith('/') || pathname.endsWith('.html')) return EXPECTED_TYPES.html;
  const dot = pathname.lastIndexOf('.');
  if (dot < 0) return null;
  const ext = pathname.slice(dot + 1);
  return EXPECTED_TYPES[ext] || null;
}

function resolveAsset(file) {
  const text = String(file == null ? '' : file).trim();
  if (!text) return '';
  let candidate = text;
  if (candidate.startsWith('/')) {
    /* Absolute path would escape the app scope; treat it relative to the scope. */
    candidate = candidate.replace(/^\/+/, '');
  }
  try {
    const url = new URL(candidate, SCOPE_URL);
    if (url.origin !== SCOPE_URL.origin) return '';
    if (!url.pathname.startsWith(SCOPE_URL.pathname)) return '';
    return url.href;
  } catch (err) {
    return '';
  }
}

async function buildPrecacheList() {
  const response = await fetch(ASSET_MANIFEST_URL, { cache: 'no-store' });
  if (!response.ok) throw new Error('asset-manifest.json: HTTP ' + response.status);
  const manifest = await response.json();
  const files = Array.isArray(manifest) ? manifest : manifest && Array.isArray(manifest.files) ? manifest.files : [];
  const list = [ROOT_URL, INDEX_URL, MANIFEST_URL];
  for (const file of files) {
    const url = resolveAsset(file);
    if (url) list.push(url);
  }
  return Array.from(new Set(list));
}

async function precache() {
  const urls = await buildPrecacheList();
  const cache = await caches.open(CACHE_NAME);
  try {
    for (const url of urls) {
      const response = await fetch(url, { cache: 'reload' });
      if (!response || !response.ok) {
        throw new Error('precache failed: ' + url + ' (' + (response ? response.status : 'no response') + ')');
      }
      if (response.type === 'opaque' || response.type === 'opaqueredirect') {
        throw new Error('refusing opaque response: ' + url);
      }
      const contentType = (response.headers.get('content-type') || '').toLowerCase();
      const expected = expectedTypesFor(url);
      if (expected && !expected.some((fragment) => contentType.includes(fragment))) {
        throw new Error('unexpected content-type for ' + url + ': ' + (contentType || 'none'));
      }
      await cache.put(url, response.clone());
    }
  } catch (err) {
    /* Do not keep a half-filled cache around; the previous worker stays active. */
    await caches.delete(CACHE_NAME).catch(() => {});
    throw err;
  }
}

self.addEventListener('install', (event) => {
  event.waitUntil(precache());
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    (async () => {
      const keys = await caches.keys();
      const stale = keys.filter((key) => key.startsWith(CACHE_PREFIX) && key !== CACHE_NAME);
      await Promise.all(stale.map((key) => caches.delete(key)));
      await self.clients.claim();
    })()
  );
});

self.addEventListener('message', (event) => {
  const data = event.data || {};
  if (data && data.type === 'SKIP_WAITING') {
    event.waitUntil(self.skipWaiting());
  }
});

async function navigateResponse(request) {
  const cache = await caches.open(CACHE_NAME);
  const cached = (await cache.match(INDEX_URL)) || (await cache.match(ROOT_URL));
  if (cached) return cached;
  try {
    const response = await fetch(request);
    if (response && response.ok && response.type === 'basic') {
      const contentType = (response.headers.get('content-type') || '').toLowerCase();
      if (contentType.includes('text/html')) {
        cache.put(INDEX_URL, response.clone()).catch(() => {});
      }
    }
    return response;
  } catch (err) {
    return Response.error();
  }
}

async function cacheFirst(request) {
  const cache = await caches.open(CACHE_NAME);
  const cached = await cache.match(request);
  if (cached) return cached;
  try {
    const response = await fetch(request);
    if (response && response.ok && response.type !== 'opaque' && response.type !== 'opaqueredirect') {
      cache.put(request, response.clone()).catch(() => {});
    }
    return response;
  } catch (err) {
    return Response.error();
  }
}

self.addEventListener('fetch', (event) => {
  const request = event.request;
  if (!request || request.method !== 'GET') return;
  let url;
  try {
    url = new URL(request.url);
  } catch (err) {
    return;
  }
  if (url.origin !== SCOPE_URL.origin) return;
  if (url.protocol !== 'http:' && url.protocol !== 'https:') return;
  if (url.pathname.includes('/api/')) return;
  if (!url.pathname.startsWith(SCOPE_URL.pathname)) return;

  if (request.mode === 'navigate') {
    event.respondWith(navigateResponse(request));
    return;
  }
  event.respondWith(cacheFirst(request));
});
