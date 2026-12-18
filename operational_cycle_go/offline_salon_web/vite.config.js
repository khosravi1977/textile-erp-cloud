import { defineConfig } from 'vite';
import { existsSync, mkdirSync, readFileSync, readdirSync, statSync, writeFileSync } from 'node:fs';
import { join, relative, resolve, isAbsolute, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createHash } from 'node:crypto';

const pkg = JSON.parse(readFileSync(new URL('./package.json', import.meta.url), 'utf8'));

function resolvedOutDir(config) {
  const outDir = config.build && config.build.outDir ? String(config.build.outDir) : '';
  if (!outDir) return '';
  return isAbsolute(outDir) ? outDir : resolve(config.root || process.cwd(), outDir);
}

function listRelativeFiles(dir, baseDir, out = []) {
  if (!existsSync(dir)) return out;
  const entries = readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name));
  for (const entry of entries) {
    const full = join(dir, entry.name);
    if (entry.isDirectory()) {
      listRelativeFiles(full, baseDir, out);
    } else if (entry.isFile()) {
      const rel = relative(baseDir, full).split('\\').join('/');
      out.push('./' + rel);
    }
  }
  return out;
}

/* The bundled sqlite-wasm code spawns `sqlite3-opfs-async-proxy.js` via
 * `new URL('sqlite3-opfs-async-proxy.js', import.meta.url)`; emit that file next
 * to the bundled worker so the OPFS VFS works from `static/` offline. */
function sqliteOpfsProxyPlugin() {
  let outDir = '';
  return {
    name: 'offline-salon-sqlite-opfs-proxy',
    apply: 'build',
    configResolved(config) {
      outDir = resolvedOutDir(config);
    },
    closeBundle() {
      if (!outDir) return;
      const sourceUrl = new URL(
        './node_modules/@sqlite.org/sqlite-wasm/dist/sqlite3-opfs-async-proxy.js',
        import.meta.url
      );
      const sourcePath = fileURLToPath(sourceUrl);
      if (!existsSync(sourcePath)) {
        this.warn('sqlite3-opfs-async-proxy.js not found in node_modules; OPFS VFS may fall back to memory');
        return;
      }
      const targetDir = join(outDir, 'static');
      mkdirSync(targetDir, { recursive: true });
      writeFileSync(join(targetDir, 'sqlite3-opfs-async-proxy.js'), readFileSync(sourcePath));
    },
  };
}

/* Writes asset-manifest.json at the build root (relative paths only) so the
 * hand-written service worker can precache the complete shell. */
function offlineSwManifestPlugin() {
  let outDir = '';
  return {
    name: 'offline-salon-asset-manifest',
    apply: 'build',
    configResolved(config) {
      outDir = resolvedOutDir(config);
    },
    closeBundle() {
      if (!outDir || !existsSync(outDir)) return;
      const files = [];
      for (const name of ['index.html', 'manifest.webmanifest', 'sw.js']) {
        if (existsSync(join(outDir, name))) files.push('./' + name);
      }
      files.push(...listRelativeFiles(join(outDir, 'icons'), outDir));
      files.push(...listRelativeFiles(join(outDir, 'static'), outDir));
      const unique = Array.from(new Set(files)).sort();
      const workerPath = join(outDir, 'sw.js');
      const workerSource = readFileSync(workerPath, 'utf8');
      if (!workerSource.includes('__OFFLINE_SALON_BUILD_ID__')) {
        throw new Error('service worker build marker is missing');
      }
      const digest = createHash('sha256');
      for (const file of unique) {
        digest.update(file);
        digest.update('\0');
        digest.update(readFileSync(join(outDir, file)));
        digest.update('\0');
      }
      const buildId = digest.digest('hex').slice(0, 24);
      writeFileSync(workerPath, workerSource.replace('__OFFLINE_SALON_BUILD_ID__', buildId));
      const manifest = {
        name: 'offline-salon',
        version: pkg.version,
        build_id: buildId,
        generated_at: new Date().toISOString(),
        files: unique,
      };
      writeFileSync(join(outDir, 'asset-manifest.json'), JSON.stringify(manifest, null, 2) + '\n');
      if (existsSync(join(outDir, 'assets'))) {
        this.warn('build output contains an "assets" directory; the portal rewrites such paths - use static/ only');
      }
    },
  };
}

export default defineConfig({
  base: './',
  plugins: [sqliteOpfsProxyPlugin(), offlineSwManifestPlugin()],
  define: {
    __APP_VERSION__: JSON.stringify(pkg.version),
  },
  build: {
    outDir: '../web/dist/offline-salon',
    emptyOutDir: true,
    assetsDir: 'static',
    target: 'es2022',
    sourcemap: false,
  },
  worker: {
    format: 'es',
  },
  optimizeDeps: {
    exclude: ['@sqlite.org/sqlite-wasm'],
  },
  server: {
    port: 5175,
    host: true,
  },
  test: {
    environment: 'node',
    include: ['tests/**/*.test.js'],
  },
});
