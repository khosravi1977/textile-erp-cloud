import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import vm from 'node:vm';
import { describe, expect, it, vi } from 'vitest';
import config from '../vite.config.js';

const workerSource = readFileSync(new URL('../public/sw.js', import.meta.url), 'utf8');
const scope = 'https://example.test/operational/offline-salon/';

function workerHarness({ failAsset = '', fontType = 'font/woff2' } = {}) {
  const activeCache = new Map([
    [scope + 'index.html', new Response('OLD_RELEASE', { headers: { 'content-type': 'text/html' } })],
  ]);
  const cacheStores = new Map([['offline-salon-shell-v2', activeCache]]);
  const events = {};
  const skipWaiting = vi.fn(async () => {});
  const context = vm.createContext({
    URL,
    Response,
    self: {
      registration: { scope },
      addEventListener: (name, handler) => { events[name] = handler; },
      clients: { claim: async () => {} },
      skipWaiting,
    },
    caches: {
      open: async (name) => {
        if (!cacheStores.has(name)) cacheStores.set(name, new Map());
        const cache = cacheStores.get(name);
        return {
          put: async (key, response) => cache.set(typeof key === 'string' ? key : key.url, response),
          match: async (key) => cache.get(typeof key === 'string' ? key : key.url),
        };
      },
      delete: async (name) => cacheStores.delete(name),
      keys: async () => [...cacheStores.keys()],
    },
    fetch: async (url) => {
      const address = String(url);
      if (address.endsWith('asset-manifest.json')) {
        return new Response(JSON.stringify({ files: ['./static/app-new.js', './static/font.woff2'] }), {
          headers: { 'content-type': 'application/json' },
        });
      }
      if (failAsset && address.endsWith(failAsset)) throw new Error('network interrupted');
      let contentType = 'text/html';
      if (address.endsWith('.js')) contentType = 'application/javascript';
      if (address.endsWith('.woff2')) contentType = fontType;
      if (address.endsWith('.webmanifest')) contentType = 'application/manifest+json';
      return new Response('NEW_RELEASE', { headers: { 'content-type': contentType } });
    },
  });
  vm.runInContext(workerSource.replace('__OFFLINE_SALON_BUILD_ID__', 'new-release'), context);
  async function dispatch(name) {
    let pending;
    events[name]({ waitUntil: (promise) => { pending = promise; } });
    await pending;
  }
  return { cacheStores, dispatch, events, skipWaiting };
}

describe('service worker release cache isolation', () => {
  it('preserves the active offline release when a new precache fails', async () => {
    const { cacheStores, dispatch } = workerHarness({ failAsset: 'app-new.js' });
    await expect(dispatch('install')).rejects.toThrow('network interrupted');
    expect(cacheStores.has('offline-salon-shell-v2')).toBe(true);
    expect(await cacheStores.get('offline-salon-shell-v2').get(scope + 'index.html').text()).toBe('OLD_RELEASE');
    expect(cacheStores.has('offline-salon-shell-new-release')).toBe(false);
  });

  it('keeps both releases until successful activation and precaches local fonts', async () => {
    const { cacheStores, dispatch } = workerHarness();
    await dispatch('install');
    expect(cacheStores.has('offline-salon-shell-v2')).toBe(true);
    const next = cacheStores.get('offline-salon-shell-new-release');
    expect(await next.get(scope + 'static/font.woff2').text()).toBe('NEW_RELEASE');
    await dispatch('activate');
    expect(cacheStores.has('offline-salon-shell-v2')).toBe(false);
    expect(await next.get(scope + 'index.html').text()).toBe('NEW_RELEASE');
  });

  it('refuses an HTML login response in place of a font without damaging the active cache', async () => {
    const { cacheStores, dispatch } = workerHarness({ fontType: 'text/html' });
    await expect(dispatch('install')).rejects.toThrow('unexpected content-type');
    expect(cacheStores.has('offline-salon-shell-v2')).toBe(true);
    expect(cacheStores.has('offline-salon-shell-new-release')).toBe(false);
  });

  it('acknowledges SKIP_WAITING through the install lifecycle', async () => {
    const { events, skipWaiting } = workerHarness();
    let pending;
    events.message({ data: { type: 'SKIP_WAITING' }, waitUntil: (promise) => { pending = promise; } });
    expect(pending).toBeInstanceOf(Promise);
    await pending;
    expect(skipWaiting).toHaveBeenCalledOnce();
  });
});

describe('service worker build stamping', () => {
  it('changes the worker and cache release when shell assets change', () => {
    const output = mkdtempSync(join(tmpdir(), 'offline-salon-sw-'));
    const plugin = config.plugins.find((candidate) => candidate.name === 'offline-salon-asset-manifest');
    try {
      mkdirSync(join(output, 'static'));
      writeFileSync(join(output, 'index.html'), '<html>shell</html>');
      writeFileSync(join(output, 'manifest.webmanifest'), '{}');
      writeFileSync(join(output, 'static', 'font.woff2'), 'font');
      plugin.configResolved({ root: output, build: { outDir: output } });
      const build = (style) => {
        writeFileSync(join(output, 'sw.js'), workerSource);
        writeFileSync(join(output, 'static', 'app.css'), style);
        plugin.closeBundle();
        return {
          worker: readFileSync(join(output, 'sw.js'), 'utf8'),
          manifest: JSON.parse(readFileSync(join(output, 'asset-manifest.json'), 'utf8')),
        };
      };
      const first = build('body{color:red}');
      const identical = build('body{color:red}');
      const changed = build('body{color:blue}');
      expect(identical.manifest.build_id).toBe(first.manifest.build_id);
      expect(changed.manifest.build_id).not.toBe(first.manifest.build_id);
      expect(changed.worker).not.toBe(first.worker);
      expect(changed.worker).toContain(changed.manifest.build_id);
      expect(changed.worker).not.toContain('__OFFLINE_SALON_BUILD_ID__');
      expect(changed.manifest.files).toContain('./static/font.woff2');
    } finally {
      rmSync(output, { recursive: true, force: true });
    }
  });
});
