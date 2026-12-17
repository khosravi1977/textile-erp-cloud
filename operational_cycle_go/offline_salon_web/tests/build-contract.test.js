import { describe, expect, it } from 'vitest';
import { existsSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const root = resolve(import.meta.dirname, '..');

describe('offline PWA build contract', () => {
  it('uses relative paths and avoids portal-rewritten assets', () => {
    const config = readFileSync(resolve(root, 'vite.config.js'), 'utf8');
    const html = readFileSync(resolve(root, 'index.html'), 'utf8');
    expect(config).toContain("base: './'");
    expect(config).toContain("assetsDir: 'static'");
    expect(html).not.toMatch(/(?:src|href)=["'](?:\.\/)?assets\//);
  });

  it('ships local service-worker and manifest assets', () => {
    expect(existsSync(resolve(root, 'public/sw.js'))).toBe(true);
    expect(existsSync(resolve(root, 'public/manifest.webmanifest'))).toBe(true);
    expect(existsSync(resolve(root, 'public/icons/icon-192.png'))).toBe(true);
  });
});
