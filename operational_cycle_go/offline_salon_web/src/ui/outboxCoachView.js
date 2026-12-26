/* DOM wrapper for the read-only local Outbox/sync coach (JoJo).
 * It renders the pure model built by outboxCoach.js and offers no controls:
 * no buttons, no click handlers and no calls into db/sync/api. */
import { COACH_STATE_KEYS } from './outboxCoach.js';

function node(tag, className, text) {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (text != null) element.textContent = text;
  return element;
}

export function createOutboxCoachPanel() {
  const element = node('section', 'outbox-coach');
  element.dataset.role = 'outbox-coach';
  element.setAttribute('data-testid', 'outbox-coach');
  element.setAttribute('role', 'note');
  element.setAttribute('aria-label', 'راهنمای صف ارسال و همگام‌سازی — فقط حافظهٔ محلی');

  const head = node('div', 'outbox-coach-head');
  const badge = node('span', 'outbox-coach-badge', 'JoJo');
  badge.setAttribute('aria-hidden', 'true');
  const title = node('h2', 'outbox-coach-title', 'راهنمای صف ارسال و همگام‌سازی');
  const sub = node('p', 'outbox-coach-sub', 'فقط خواندنی؛ شمارش‌ها از حافظهٔ محلی این دستگاه است، نه وضعیت زندهٔ سرور.');
  head.append(badge, title, sub);

  const countsList = node('dl', 'outbox-coach-counts');
  countsList.setAttribute('data-testid', 'outbox-coach-counts');
  const stateNodes = new Map();
  for (const key of COACH_STATE_KEYS) {
    const item = node('div', 'outbox-coach-count');
    item.dataset.state = key;
    const label = node('dt');
    const value = node('dd');
    value.setAttribute('data-testid', `outbox-coach-count-${key}`);
    item.append(label, value);
    countsList.append(item);
    stateNodes.set(key, { item, label, value });
  }

  const messagesList = node('ul', 'outbox-coach-messages');
  messagesList.setAttribute('data-testid', 'outbox-coach-messages');
  const rulesList = node('ul', 'outbox-coach-rules');
  rulesList.setAttribute('data-testid', 'outbox-coach-rules');

  element.append(head, countsList, messagesList, rulesList);

  let lastSignature = '';

  function update(model) {
    if (!model || typeof model !== 'object') return;
    let signature = '';
    try {
      signature = JSON.stringify(model);
    } catch (err) {
      signature = '';
    }
    if (signature && signature === lastSignature) return;
    lastSignature = signature;

    element.dataset.tone = String(model.tone || 'info');
    const snapshotStatus = model.snapshotStatus || (model.snapshot && model.snapshot.status) || '';
    if (snapshotStatus) element.dataset.snapshotStatus = String(snapshotStatus);
    else delete element.dataset.snapshotStatus;

    for (const state of model.states || []) {
      const target = stateNodes.get(state.key);
      if (!target) continue;
      target.item.dataset.known = String(Boolean(state.known));
      target.label.textContent = state.label || '';
      target.value.textContent = state.display || '';
      if (state.known) target.value.removeAttribute('title');
      else target.value.setAttribute('title', 'UNKNOWN — شمارش در دسترس نیست');
      if (state.guidance) target.item.setAttribute('title', state.guidance);
    }

    messagesList.textContent = '';
    for (const message of model.messages || []) {
      const item = node(
        'li',
        `outbox-coach-message outbox-coach-message-${message.tone || 'info'}`,
        message.text || ''
      );
      item.dataset.message = message.key || '';
      messagesList.append(item);
    }

    rulesList.textContent = '';
    for (const rule of model.rules || []) {
      const item = node('li', null, rule.text || '');
      item.dataset.rule = rule.key || '';
      rulesList.append(item);
    }
  }

  return { element, update };
}

export default createOutboxCoachPanel;
