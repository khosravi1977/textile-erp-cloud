import assert from 'node:assert/strict';
import { JOJO_SCAN_COACH_RULES, jojoScanCoachModel } from './src/jojoScanCoach.js';

let checks = 0;
function check(name, run) {
  run();
  checks += 1;
  void name;
}

const activeState = {
  success: true,
  session: { invoice_no: 'OUT-100', customer: 'مشتری تست', kala: 'پارچه تست', status: 'active' },
  items: [{ id: '101', confirmed_by: 'admin' }, { id: '102', confirmed_by: 'admin' }],
  totals: { count: 2, metr: 100, weight: 35 },
};

check('missing token stays unknown even with an active-looking payload', () => {
  const model = jojoScanCoachModel({ token: '  ', state: activeState, candidate: { id: '103', matches: true } });
  assert.equal(model.active, false);
  assert.match(model.badge, /نامشخص/);
  assert.equal(model.confirmedLabel, 'نامشخص');
  assert.equal(model.pendingLabel, 'نامشخص');
  assert.match(model.statusLabel, /توکن/);
});

check('missing server state stays unknown and never claims active', () => {
  const model = jojoScanCoachModel({ token: 'tok', state: null });
  assert.equal(model.active, false);
  assert.match(model.badge, /نامشخص/);
  assert.equal(model.confirmedLabel, 'نامشخص');
  assert.match(model.statusLabel, /هنوز/);
});

check('a payload without a session is unknown, not active', () => {
  const model = jojoScanCoachModel({ token: 'tok', state: { success: true, items: [], totals: { count: 0 } } });
  assert.equal(model.active, false);
  assert.equal(model.confirmedLabel, 'نامشخص');
  assert.match(model.statusLabel, /تأیید نمی‌کند/);
});

check('a failed state read invalidates a previously active snapshot', () => {
  const model = jojoScanCoachModel({ token: 'tok', state: activeState, loadFailed: true });
  assert.equal(model.active, false);
  assert.match(model.badge, /نامشخص/);
  assert.match(model.statusLabel, /ناموفق/);
  assert.equal(model.confirmedLabel, 'نامشخص');
  assert.equal(model.pendingLabel, 'نامشخص');
  assert.doesNotMatch(model.confirmedLabel, /۲/);
});

check('active server state reports only confirmed rows from the payload', () => {
  const model = jojoScanCoachModel({ token: 'tok', state: activeState });
  assert.equal(model.active, true);
  assert.match(model.badge, /فعال/);
  assert.match(model.statusLabel, /active/);
  assert.equal(model.confirmedLabel, '۲');
  assert.equal(model.pendingLabel, '۰');
  assert.match(model.pendingNote, /موردی در انتظار تأیید نیست/);
  assert.match(model.missingCountsLabel, /اسکن‌شده/);
  assert.match(model.missingCountsLabel, /باقیمانده/);
  assert.match(model.missingCountsLabel, /نامشخص/);
  assert.match(model.missingCountsLabel, /نمی‌فرستد/);
});

check('a scanned candidate is pending server confirmation, not a confirmed row', () => {
  const model = jojoScanCoachModel({ token: 'tok', state: activeState, candidate: { id: '103', matches: true } });
  assert.equal(model.active, true);
  assert.equal(model.confirmedLabel, '۲');
  assert.equal(model.pendingLabel, '۱');
  assert.match(model.pendingNote, /تأیید نشده/);
  assert.match(model.pendingNote, /تأیید سرور لازم است/);
});

check('a mismatched candidate is not confirmable pending and needs correction', () => {
  const model = jojoScanCoachModel({ token: 'tok', state: activeState, candidate: { id: '103', matches: false } });
  assert.equal(model.active, true);
  assert.equal(model.confirmedLabel, '۲');
  assert.equal(model.pendingLabel, '۰');
  assert.match(model.pendingNote, /مغایر/);
  assert.match(model.pendingNote, /اصلاح/);
  assert.match(model.pendingNote, /تأیید مجاز نیست/);
});

check('zero confirmed is shown only when the server explicitly returns zero', () => {
  const model = jojoScanCoachModel({ token: 'tok', state: { ...activeState, items: [], totals: { count: 0, metr: 0, weight: 0 } } });
  assert.equal(model.active, true);
  assert.equal(model.confirmedLabel, '۰');
});

check('missing totals can fall back to the actual items array length', () => {
  const model = jojoScanCoachModel({ token: 'tok', state: { ...activeState, items: [{ id: '101' }], totals: {} } });
  assert.equal(model.active, true);
  assert.equal(model.confirmedLabel, '۱');
});

check('conflicting totals and items counts are unknown rather than guessed', () => {
  const model = jojoScanCoachModel({ token: 'tok', state: { ...activeState, items: [{ id: '101' }], totals: { count: 3 } } });
  assert.equal(model.active, true);
  assert.equal(model.confirmedLabel, 'نامشخص');
});

check('missing totals and a missing items array remain unknown', () => {
  const model = jojoScanCoachModel({ token: 'tok', state: { session: { status: 'active' } } });
  assert.equal(model.active, true);
  assert.equal(model.confirmedLabel, 'نامشخص');
});

check('a non-active server status is reported and not treated as active', () => {
  const model = jojoScanCoachModel({ token: 'tok', state: { ...activeState, session: { ...activeState.session, status: 'cancelled' } } });
  assert.equal(model.active, false);
  assert.match(model.badge, /نامشخص/);
  assert.match(model.statusLabel, /cancelled/);
  assert.match(model.statusLabel, /فعال نیست/);
  assert.equal(model.confirmedLabel, 'نامشخص');
});

check('a failed success flag blocks active treatment', () => {
  const model = jojoScanCoachModel({ token: 'tok', state: { ...activeState, success: false } });
  assert.equal(model.active, false);
  assert.equal(model.confirmedLabel, 'نامشخص');
});

check('coach rules cover confirmation, rejection correction, no automation, leaving, and errors', () => {
  const text = JOJO_SCAN_COACH_RULES.join('\n');
  assert.match(text, /اسکن/);
  assert.match(text, /تأیید/);
  assert.match(text, /ردشده/);
  assert.match(text, /مغایرت/);
  assert.match(text, /اصلاح/);
  assert.match(text, /خودکار/);
  assert.match(text, /خروج/);
  assert.match(text, /ترک این صفحه/);
  assert.match(text, /تکمیل بارگیری/);
  assert.match(text, /خطا/);
  assert.match(text, /نامشخص/);
  assert.equal(Object.isFrozen(JOJO_SCAN_COACH_RULES), true);
});

console.log(`jojoScanCoach: ${checks} checks passed`);
