import assert from 'node:assert/strict';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { build } from 'esbuild';

// JoJoPilot.jsx is JSX, so bundle the one component in memory with Vite's
// already-installed esbuild, then import it to exercise its pure helpers.
const here = path.dirname(fileURLToPath(import.meta.url));
const bundled = await build({
  entryPoints: [path.join(here, 'src/JoJoPilot.jsx')],
  bundle: true,
  format: 'esm',
  platform: 'browser',
  jsx: 'automatic',
  write: false,
  loader: { '.png': 'dataurl' },
  define: { 'process.env.NODE_ENV': '"production"' },
  logLevel: 'silent',
});
const moduleUrl = 'data:text/javascript;base64,' + Buffer.from(bundled.outputFiles[0].text).toString('base64');
const { INFO_TABS, INFO_MODE, infoRequestPath, isInformationalEvaluation } = await import(moduleUrl);

let checks = 0;
function check(name, run) {
  run();
  checks += 1;
  void name;
}

function infoFixture(overrides = {}) {
  return {
    success: true,
    mode: INFO_MODE,
    live_state: 'UNKNOWN',
    live_state_checked: false,
    as_of: '2026-12-27T00:00:00Z',
    surface: 'dashboard',
    workflow_ids: ['W-S07'],
    workflows: [{ workflow_id: 'W-S07', label_fa: 'مشاهده گزارش‌ها و تحلیل' }],
    flow_steps: [{ key: 'guide_step_1', label: 'گام اطلاعاتی', state: 'info' }],
    findings: [],
    guide: { tab: 'dashboard', steps_fa: ['گام اطلاعاتی'] },
    ...overrides,
  };
}

check('the five non-live tabs are covered exactly once', () => {
  assert.deepEqual(INFO_TABS, ['dashboard', 'advisor', 'reports', 'database', 'offline-salon']);
  assert.equal(new Set(INFO_TABS).size, INFO_TABS.length);
  assert.equal(INFO_MODE, 'informational');
});

check('each informational tab requests the explicit non-live page-guide mode', () => {
  for (const tab of INFO_TABS) {
    const target = infoRequestPath(tab);
    assert.equal(target, `/operational-supervisor/page-guide?tab=${tab}&mode=informational`);
    const url = new URL('http://jojo.test' + target);
    assert.equal(url.pathname, '/operational-supervisor/page-guide');
    assert.equal(url.searchParams.get('tab'), tab);
    assert.equal(url.searchParams.get('mode'), INFO_MODE);
  }
});

check('a complete informational envelope is accepted', () => {
  assert.equal(isInformationalEvaluation(infoFixture()), true);
});

check('a live or ALLOW-style response is never promoted to informational', () => {
  assert.equal(isInformationalEvaluation({ ...infoFixture(), mode: 'coach-readonly', global_status: 'ALLOW', live_state: 'ALLOW' }), false);
  assert.equal(isInformationalEvaluation(infoFixture({ live_state: 'ALLOW' })), false);
  assert.equal(isInformationalEvaluation(infoFixture({ live_state: 'GUIDE' })), false);
  assert.equal(isInformationalEvaluation(infoFixture({ live_state_checked: true })), false);
  assert.equal(isInformationalEvaluation(infoFixture({ live_state_checked: undefined })), false);
});

check('a plain page guide is not misrepresented as an evaluation', () => {
  assert.equal(isInformationalEvaluation({
    success: true,
    mode: 'guide',
    as_of: '2026-12-27T00:00:00Z',
    guide: { tab: 'dashboard', steps_fa: ['گام'] },
    workflow_ids: ['W-S07'],
  }), false);
});

check('missing non-live or graph metadata is rejected', () => {
  for (const field of ['success', 'mode', 'live_state', 'live_state_checked', 'as_of', 'surface', 'workflow_ids', 'workflows', 'flow_steps', 'findings', 'guide']) {
    const fixture = infoFixture();
    delete fixture[field];
    assert.equal(isInformationalEvaluation(fixture), false, `missing ${field} must be rejected`);
  }
  assert.equal(isInformationalEvaluation(infoFixture({ as_of: '' })), false);
  assert.equal(isInformationalEvaluation(infoFixture({ workflow_ids: [] })), false);
});

check('steps must stay informational, not claim done/current/remaining progress', () => {
  for (const state of ['done', 'current', 'remaining', 'unknown', '']) {
    assert.equal(isInformationalEvaluation(infoFixture({
      flow_steps: [{ key: 'x', label: 'گام', state }],
    })), false, `${state || 'empty'} step state must be rejected`);
  }
  assert.equal(isInformationalEvaluation(infoFixture({ flow_steps: [] })), false);
  assert.equal(isInformationalEvaluation(infoFixture({
    flow_steps: [{ key: 'x', label: '', state: 'info' }],
  })), false);
});

check('guide and surface must agree', () => {
  assert.equal(isInformationalEvaluation(infoFixture({
    guide: { tab: 'reports', steps_fa: ['گام'] },
  })), false);
});

console.log(`supervisor informational guide checks passed (${checks})`);
