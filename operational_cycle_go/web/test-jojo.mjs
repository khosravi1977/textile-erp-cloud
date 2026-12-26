import assert from 'node:assert/strict';

class MemoryStorage {
  constructor() { this.items = new Map(); }
  get length() { return this.items.size; }
  key(index) { return Array.from(this.items.keys())[index] ?? null; }
  getItem(key) { return this.items.has(key) ? this.items.get(key) : null; }
  setItem(key, value) { this.items.set(String(key), String(value)); }
  removeItem(key) { this.items.delete(key); }
  clear() { this.items.clear(); }
}

const storage = new MemoryStorage();
let confirmAnswer = false;
let confirmMessages = [];
globalThis.window = {
  localStorage: storage,
  confirm(message) {
    confirmMessages.push(String(message));
    return confirmAnswer;
  },
};

const {
  clearJojoMemory,
  confirmJojoDraftNavigation,
  confirmJojoDelete,
  draftFromBasicDataForm,
  JOJO_DRAFT_NAVIGATION_WARNING_FA,
  JOJO_LIVE_TABS,
  jojoStorageKey,
  shouldConfirmDraftNavigation,
} = await import('./src/jojoBridge.js');

let checks = 0;
function check(name, run) {
  run();
  checks += 1;
  void name;
}

check('inline-edit draft carries its target and original name', () => {
  assert.deepEqual(
    draftFromBasicDataForm('customers', 'نام جدید', { id: 7, original_name: 'نام قبلی' }),
    { surface: 'initial', kind: 'customers', name: 'نام جدید', editing_id: 7, original_name: 'نام قبلی' },
  );
});

check('add draft keeps zero editing fields', () => {
  assert.deepEqual(
    draftFromBasicDataForm('customers', 'مشتری'),
    { surface: 'initial', kind: 'customers', name: 'مشتری', editing_id: 0, original_name: '' },
  );
});

check('draft navigation asks only when a live form tab changes to another tab', () => {
  const readOnlyTabs = ['dashboard', 'advisor', 'reports', 'database', 'offline-salon'];
  assert.equal(JOJO_LIVE_TABS.length, 16);
  assert.equal(new Set(JOJO_LIVE_TABS).size, JOJO_LIVE_TABS.length);
  for (const tab of JOJO_LIVE_TABS) {
    assert.equal(shouldConfirmDraftNavigation(tab, tab), false, `${tab} -> same tab must not ask`);
    for (const destination of readOnlyTabs) {
      assert.equal(shouldConfirmDraftNavigation(tab, destination), true, `${tab} -> ${destination} must ask`);
    }
  }
  for (const tab of readOnlyTabs) {
    assert.equal(shouldConfirmDraftNavigation(tab, 'salon'), false, `${tab} -> salon must not ask`);
    assert.equal(shouldConfirmDraftNavigation(tab, 'dashboard'), false, `${tab} is read-only`);
  }
  assert.equal(shouldConfirmDraftNavigation('', 'salon'), false);
  assert.equal(shouldConfirmDraftNavigation('salon', ''), false);
  assert.equal(shouldConfirmDraftNavigation(null, 'salon'), false);
  assert.equal(shouldConfirmDraftNavigation('salon', null), false);
  assert.equal(shouldConfirmDraftNavigation('unknown', 'salon'), false);
  assert.equal(shouldConfirmDraftNavigation('salon', 'unknown'), true);
  assert.match(JOJO_DRAFT_NAVIGATION_WARNING_FA, /تغییر تب/);
  assert.match(JOJO_DRAFT_NAVIGATION_WARNING_FA, /پیش‌نویس ذخیره‌نشده/);
});

check('draft navigation returns the confirmation answer and never asks for free moves', () => {
  confirmMessages = [];
  confirmAnswer = false;
  assert.equal(confirmJojoDraftNavigation('salon', 'dashboard'), false);
  assert.equal(confirmMessages.length, 1);
  assert.equal(confirmMessages[0], JOJO_DRAFT_NAVIGATION_WARNING_FA);

  confirmMessages = [];
  confirmAnswer = true;
  assert.equal(confirmJojoDraftNavigation('salon', 'dashboard'), true);
  assert.equal(confirmMessages.length, 1);

  confirmMessages = [];
  assert.equal(confirmJojoDraftNavigation('salon', 'salon'), true);
  assert.equal(confirmJojoDraftNavigation('dashboard', 'salon'), true);
  assert.equal(confirmMessages.length, 0);
});

function fakeApi(response) {
  const calls = [];
  return {
    calls,
    api: async (path, options) => {
      calls.push({ path, options });
      if (response instanceof Error) throw response;
      return response;
    },
  };
}

// ALLOW without any WARN/هشدار text must still ask the user.
{
  const fake = fakeApi({ global_status: 'ALLOW', summary_fa: 'حذف این مورد از دید قواعد مجاز است.' });
  confirmMessages = [];
  confirmAnswer = false;
  const result = await confirmJojoDelete(fake.api, '/initial', { id: 5, kind: 'customers', name: 'مشتری' });
  assert.equal(result, false, 'ALLOW must return the confirmation answer, not true');
  assert.equal(confirmMessages.length, 1);
  assert.match(confirmMessages[0], /حذف/);
  assert.match(confirmMessages[0], /حذف این مورد از دید قواعد مجاز است/);
  assert.equal(fake.calls.length, 1);
  assert.equal(fake.calls[0].path, '/operational-supervisor/evaluate');
  assert.equal(fake.calls[0].options.method, 'POST');
  const body = fake.calls[0].options.body;
  assert.equal(body.surface, 'initial');
  assert.equal(body.draft.surface, 'initial');
  assert.equal(body.draft.id, 5);
  assert.equal(body.draft.editing_id, 5);
  assert.equal(body.draft.delete, true);
  checks += 1;
}

// Every supported evaluator status is a confirmation, with its summary shown.
for (const status of ['ALLOW', 'WARN', 'GUIDE', 'BLOCK']) {
  const summary = `خلاصهٔ ${status} دربارهٔ حذف`;
  const fake = fakeApi({ global_status: status, summary_fa: summary });
  confirmMessages = [];
  confirmAnswer = status === 'ALLOW';
  const result = await confirmJojoDelete(fake.api, '/expenses', { id: 9 });
  assert.equal(confirmMessages.length, 1, `${status} must ask exactly once`);
  assert.match(confirmMessages[0], /حذف/);
  assert.ok(confirmMessages[0].includes(summary), `${status} must show the evaluator summary`);
  assert.equal(result, status === 'ALLOW', `${status} must return window.confirm's answer`);
  assert.equal(fake.calls[0].options.body.draft.delete, true);
  assert.equal(fake.calls[0].options.body.draft.id, 9);
  assert.equal(fake.calls[0].options.body.draft.editing_id, 9);
  checks += 1;
}

// UNKNOWN and transport/shape errors ask with an explicit unknown message.
{
  const fake = fakeApi({ global_status: 'UNKNOWN', summary_fa: 'پاسخ کامل نیست.' });
  confirmMessages = [];
  confirmAnswer = false;
  let result = await confirmJojoDelete(fake.api, '/users', { id: 3 });
  assert.equal(result, false);
  assert.equal(confirmMessages.length, 1);
  assert.match(confirmMessages[0], /نامعلوم/);
  assert.match(confirmMessages[0], /پاسخ کامل نیست/);

  const failing = fakeApi(new Error('network down'));
  confirmMessages = [];
  confirmAnswer = true;
  result = await confirmJojoDelete(failing.api, '/users', { id: 3 });
  assert.equal(result, true);
  assert.equal(confirmMessages.length, 1);
  assert.match(confirmMessages[0], /نامعلوم/);

  const missing = fakeApi(undefined);
  confirmMessages = [];
  confirmAnswer = false;
  result = await confirmJojoDelete(missing.api, '/users', { id: 3 });
  assert.equal(result, false);
  assert.equal(confirmMessages.length, 1);
  assert.match(confirmMessages[0], /نامعلوم/);
  checks += 1;
}

// Unsupported surfaces keep their previous no-preflight behaviour.
{
  let called = 0;
  const api = async () => { called += 1; return { global_status: 'BLOCK', summary_fa: 'نباید دیده شود' }; };
  confirmMessages = [];
  const result = await confirmJojoDelete(api, '/dashboard', { id: 1 });
  assert.equal(result, true);
  assert.equal(called, 0);
  assert.equal(confirmMessages.length, 0);
  checks += 1;
}

// Both memories are scoped to the signed-in username and cleared together.
{
  storage.clear();
  storage.setItem('operationalUser', JSON.stringify({ user: { username: 'admin', role: 'admin' }, menus: [] }));
  assert.equal(jojoStorageKey('memory'), 'jojo-coach-memory-v1:admin');
  assert.equal(jojoStorageKey('outcome'), 'jojo-coach-outcome-v1:admin');
  assert.equal(jojoStorageKey('memory', 'a:b@example'), 'jojo-coach-memory-v1:a%3Ab%40example');

  storage.setItem('jojo-coach-memory-v1:admin', '{"expenses":{}}');
  storage.setItem('jojo-coach-outcome-v1:admin', '{"expenses":{}}');
  storage.setItem('jojo-coach-memory-v1:other', '{}');
  storage.setItem('jojo-coach-outcome-v1:other', '{}');
  storage.setItem('jojo-coach-memory-v1', 'legacy');
  storage.setItem('jojo-coach-outcome-v1', 'legacy');
  storage.setItem('jojo-coach-memory-v10', 'unrelated key');
  storage.setItem('unrelated', 'keep me');

  clearJojoMemory();

  for (const key of [
    'jojo-coach-memory-v1:admin',
    'jojo-coach-outcome-v1:admin',
    'jojo-coach-memory-v1:other',
    'jojo-coach-outcome-v1:other',
    'jojo-coach-memory-v1',
    'jojo-coach-outcome-v1',
  ]) {
    assert.equal(storage.getItem(key), null, `${key} should be cleared`);
  }
  assert.equal(storage.getItem('jojo-coach-memory-v10'), 'unrelated key');
  assert.equal(storage.getItem('unrelated'), 'keep me');
  assert.ok(storage.getItem('operationalUser'));

  storage.removeItem('operationalUser');
  assert.equal(jojoStorageKey('memory'), '');
  assert.equal(jojoStorageKey('outcome'), '');
  checks += 1;
}

console.log(`jojo bridge checks passed: ${checks}`);
