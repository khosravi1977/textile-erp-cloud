import React, { useEffect, useRef, useState } from 'react';
import jojoAvatar from './assets/jojo-avatar.png';
import { jojoMemoryUsername, jojoStorageKey } from './jojoBridge.js';

const STATUS_LABELS = {
  ALLOW: 'از دید قواعد پایلوت مانعی دیده نشد',
  WARN: 'نیازمند توجه',
  GUIDE: 'نیازمند یک اقدام',
  UNKNOWN: 'نامعلوم',
  BLOCK: 'متوقف',
};
const STEP_LABELS = {
  done: 'انجام‌شده',
  current: 'جاری',
  remaining: 'باقی‌مانده',
  unknown: 'نامعلوم',
  info: 'اطلاعاتی',
};
const STATUS_TONE = {
  ALLOW: 'ok',
  WARN: 'warn',
  GUIDE: 'guide',
  UNKNOWN: 'unknown',
  BLOCK: 'block',
};
const LIVE_TABS = ['salon', 'chelle', 'gere', 'nakh-salon', 'nakh-vor', 'yarn-out', 'empty-beam-out', 'consumption', 'formulas', 'out-invoice', 'expenses', 'spare-parts', 'machinery-services', 'v-kh-moto', 'users', 'initial'];
const LIVE_TITLES = {
  initial: 'اطلاعات اولیه',
  salon: 'وضعیت زندهٔ ثبت طاقه',
  chelle: 'وضعیت زندهٔ ثبت چله',
  gere: 'وضعیت زندهٔ ثبت گره',
  'nakh-salon': 'وضعیت زندهٔ تخصیص پود',
  'nakh-vor': 'وضعیت زندهٔ ورود نخ',
  'yarn-out': 'وضعیت زندهٔ خروج نخ',
  'empty-beam-out': 'وضعیت زندهٔ خروج نورد خالی',
  consumption: 'ضایعات',
  formulas: 'فرمول',
  'out-invoice': 'فاکتور خروج',
  expenses: 'هزینه‌ها',
  'spare-parts': 'موجودی انبار قطعات',
  'machinery-services': 'خدمات ماشین‌آلات',
  'v-kh-moto': 'ورودی/خروجی متفرقه',
  users: 'مدیریت کاربران',
};
const SURFACE_BY_TAB = { consumption: 'waste' };
function liveSurfaceForTab(tab) { return SURFACE_BY_TAB[tab] || tab; }
const LIVE_SURFACES = LIVE_TABS.map(liveSurfaceForTab);
// These five tabs have a reviewed static guide and graph workflow, but no
// live-fact evaluator. Their separate informational path must always say that
// live state was not checked; it must never reuse ALLOW/WARN/BLOCK language.
const INFO_TABS = ['dashboard', 'advisor', 'reports', 'database', 'offline-salon'];
const INFO_MODE = 'informational';

function infoRequestPath(tab) {
  return `/operational-supervisor/page-guide?tab=${encodeURIComponent(tab)}&mode=${INFO_MODE}`;
}

// Accept only the server's explicit non-live contract. A plain guide response
// (for example from an older server) is not promoted into an evaluation.
function isInformationalEvaluation(value) {
  return Boolean(
    value && value.success === true &&
    value.mode === INFO_MODE &&
    value.live_state === 'UNKNOWN' &&
    value.live_state_checked === false &&
    typeof value.as_of === 'string' && value.as_of.length > 0 &&
    typeof value.surface === 'string' && value.surface.length > 0 &&
    Array.isArray(value.workflow_ids) && value.workflow_ids.length > 0 &&
    Array.isArray(value.workflows) &&
    Array.isArray(value.flow_steps) && value.flow_steps.length > 0 &&
    value.flow_steps.every((step) => step && step.state === 'info' && typeof step.label === 'string' && step.label.length > 0) &&
    Array.isArray(value.findings) &&
    value.guide && typeof value.guide === 'object' &&
    value.guide.tab === value.surface &&
    Array.isArray(value.guide.steps_fa)
  );
}

function toneOf(status) {
  return STATUS_TONE[status] || 'unknown';
}

function formatAsOf(value) {
  if (!value) return '';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  try {
    return date.toLocaleTimeString('fa-IR', { hour: '2-digit', minute: '2-digit', second: '2-digit' });
  } catch {
    return date.toISOString();
  }
}

function errorMessage(err, fallback) {
  return (err && typeof err.message === 'string' && err.message) || fallback;
}

function focusableIn(container) {
  if (!container) return [];
  return Array.from(container.querySelectorAll('a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), summary, [tabindex]:not([tabindex="-1"])'))
    .filter((element) => !element.hasAttribute('hidden') && element.getAttribute('aria-hidden') !== 'true');
}

// The dialog renders inside the app tree, so mark each sibling branch along
// the ancestor chain as inert/aria-hidden. Remember exact prior values so the
// cleanup can restore the background without touching unrelated state.
function hideModalBackground(stage) {
  const hidden = [];
  let node = stage;
  while (node && node.parentElement && node !== document.body) {
    const parent = node.parentElement;
    Array.from(parent.children).forEach((sibling) => {
      if (sibling === node) return;
      if (['SCRIPT', 'STYLE', 'LINK', 'META', 'TEMPLATE'].includes(sibling.tagName)) return;
      hidden.push({
        element: sibling,
        inert: sibling.hasAttribute('inert') ? sibling.getAttribute('inert') : null,
        ariaHidden: sibling.hasAttribute('aria-hidden') ? sibling.getAttribute('aria-hidden') : null,
      });
      if (!sibling.hasAttribute('inert')) sibling.setAttribute('inert', '');
      if (sibling.getAttribute('aria-hidden') !== 'true') sibling.setAttribute('aria-hidden', 'true');
    });
    node = parent;
  }
  return hidden;
}

function restoreModalBackground(hidden) {
  hidden.forEach(({ element, inert, ariaHidden }) => {
    if (inert === null) element.removeAttribute('inert');
    else element.setAttribute('inert', inert);
    if (ariaHidden === null) element.removeAttribute('aria-hidden');
    else element.setAttribute('aria-hidden', ariaHidden);
  });
}

function readEvaluationMemory(tab, username) {
  try {
    const key = jojoStorageKey('memory', username);
    if (!key) return null;
    const all = JSON.parse(window.localStorage.getItem(key) || '{}');
    return all[tab] || null;
  } catch {
    return null;
  }
}

function rememberEvaluation(tab, evaluation, username) {
  const memory = {
    status: evaluation.global_status || 'UNKNOWN',
    workflow_id: evaluation.workflow_id || '',
    graph_version: evaluation.graph_version || '',
    as_of: evaluation.as_of || '',
  };
  const key = jojoStorageKey('memory', username);
  if (!key) return memory;
  try {
    const all = JSON.parse(window.localStorage.getItem(key) || '{}');
    all[tab] = memory;
    window.localStorage.setItem(key, JSON.stringify(all));
  } catch {
    // Browser storage may be unavailable in privacy mode; live evaluation still works.
  }
  return memory;
}

const OUTCOME_LABELS = { create: 'ثبت', update: 'ویرایش', delete: 'حذف' };

function readOutcomeMemory(surface, username) {
  try {
    const key = jojoStorageKey('outcome', username);
    if (!key) return null;
    const all = JSON.parse(window.localStorage.getItem(key) || '{}');
    const saved = all && typeof all === 'object' && !Array.isArray(all) ? all[surface] : null;
    if (!saved || !OUTCOME_LABELS[saved.action] || typeof saved.at !== 'string' || Number.isNaN(new Date(saved.at).getTime())) return null;
    return { action: saved.action, at: saved.at };
  } catch {
    return null;
  }
}

function rememberOutcome(surface, action, username) {
  if (!OUTCOME_LABELS[action]) return null;
  const memory = { action, at: new Date().toISOString() };
  const key = jojoStorageKey('outcome', username);
  if (!key) return memory;
  try {
    let all = {};
    try {
      const parsed = JSON.parse(window.localStorage.getItem(key) || '{}');
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        Object.keys(parsed).forEach((key) => {
          const item = parsed[key];
          if (item && OUTCOME_LABELS[item.action] && typeof item.at === 'string') all[key] = { action: item.action, at: item.at };
        });
      }
    } catch {
      all = {};
    }
    all[surface] = memory;
    window.localStorage.setItem(key, JSON.stringify(all));
  } catch {
    // Browser storage may be unavailable in privacy mode; the in-tab footnote still updates.
  }
  return memory;
}

function JoJoStepList({ steps }) {
  if (!Array.isArray(steps) || steps.length === 0) return null;
  return (
    <ol className="jojo-steps" aria-label="مراحل گردش کار">
      {steps.map((step) => (
        <li key={step.key} className={`jojo-step is-${step.state}`}>
          <span className="jojo-step-mark" aria-hidden="true">
            {step.state === 'done' ? '✓' : step.state === 'current' ? '◉' : step.state === 'unknown' ? '?' : step.state === 'info' ? 'ℹ' : '○'}
          </span>
          <span>{step.label}</span>
          <small>{STEP_LABELS[step.state] || step.state}</small>
        </li>
      ))}
    </ol>
  );
}

function GuideList({ title, items, className = '' }) {
  if (!Array.isArray(items) || items.length === 0) return null;
  return (
    <section className={`jojo-guide-section ${className}`}>
      <h3>{title}</h3>
      <ul>
        {items.map((item, index) => <li key={`${title}-${index}`}>{item}</li>)}
      </ul>
    </section>
  );
}

/**
 * JoJo, the read-only operational guide.
 * The assistant opens in the center of the viewport. It can explain every
 * menu page; the critical warp/weft/production forms also get a live
 * document-based evaluation from the same graph-defined read-only evaluator.
 * It never submits a form, mutates a document, or changes inventory.
 */
export default function JoJoPilot({ api, tab, context, onNavigate, canNavigate }) {
  const [open, setOpen] = useState(false);
  const [guideState, setGuideState] = useState({ loading: true, response: null, error: '' });
  const [evaluationState, setEvaluationState] = useState({ loading: false, evaluation: null, error: '' });
  const [infoState, setInfoState] = useState({ loading: false, evaluation: null, error: '' });
  const [guideRetry, setGuideRetry] = useState(0);
  const [memory, setMemory] = useState(null);
  const [outcome, setOutcome] = useState(null);
  const [question, setQuestion] = useState('');
  const [searchState, setSearchState] = useState({ loading: false, results: null, error: '' });
  const closeRef = useRef(null);
  const openerRef = useRef(null);
  const dialogRef = useRef(null);
  const stageRef = useRef(null);
  const searchSeqRef = useRef(0);
  const evaluationSurface = liveSurfaceForTab(tab);
  const infoTab = INFO_TABS.includes(tab);
  const contextKey = context && context.surface === evaluationSurface ? JSON.stringify(context) : '';
  const memoryUser = jojoMemoryUsername();

  useEffect(() => { setMemory(readEvaluationMemory(tab, memoryUser)); }, [tab, memoryUser]);
  useEffect(() => {
    const saved = readOutcomeMemory(evaluationSurface, memoryUser);
    setOutcome(saved ? { surface: evaluationSurface, ...saved } : null);
  }, [evaluationSurface, memoryUser]);

  useEffect(() => {
    const onOutcome = (event) => {
      const detail = event && event.detail;
      if (!detail || !LIVE_SURFACES.includes(detail.surface) || !OUTCOME_LABELS[detail.action]) return;
      const saved = rememberOutcome(detail.surface, detail.action, memoryUser);
      if (saved && detail.surface === evaluationSurface) setOutcome({ surface: detail.surface, ...saved });
    };
    window.addEventListener('jojo:outcome', onOutcome);
    return () => window.removeEventListener('jojo:outcome', onOutcome);
  }, [evaluationSurface, memoryUser]);

  useEffect(() => {
    searchSeqRef.current += 1;
    setQuestion('');
    setSearchState({ loading: false, results: null, error: '' });
  }, [tab]);

  useEffect(() => () => { searchSeqRef.current += 1; }, []);

  useEffect(() => {
    setOpen(false);
    let alive = true;
    setGuideState({ loading: true, response: null, error: '' });
    api(`/operational-supervisor/page-guide?tab=${encodeURIComponent(tab)}`)
      .then((response) => {
        if (!alive) return;
        if (!response || !response.guide || !Array.isArray(response.guide.steps_fa)) {
          throw new Error('راهنمای این صفحه کامل نیست.');
        }
        setGuideState({ loading: false, response, error: '' });
      })
      .catch((err) => {
        if (alive) setGuideState({ loading: false, response: null, error: errorMessage(err, 'امکان دریافت راهنمای این صفحه وجود ندارد.') });
      });
    return () => { alive = false; };
  }, [tab, api, guideRetry]);

  useEffect(() => {
    if (!LIVE_TABS.includes(tab) || !context || context.surface !== evaluationSurface) {
      setEvaluationState({ loading: false, evaluation: null, error: '' });
      return undefined;
    }
    let alive = true;
    const timer = setTimeout(async () => {
      if (!alive) return;
      setEvaluationState({ loading: true, evaluation: null, error: '' });
      try {
        const evaluation = await api('/operational-supervisor/evaluate', { method: 'POST', body: { surface: evaluationSurface, draft: context } });
        if (alive) {
          setEvaluationState({ loading: false, evaluation, error: '' });
          setMemory(rememberEvaluation(tab, evaluation, memoryUser));
        }
      } catch (err) {
        if (alive) setEvaluationState({ loading: false, evaluation: null, error: errorMessage(err, 'امکان دریافت وضعیت وجود ندارد.') });
      }
    }, 350);
    return () => {
      alive = false;
      clearTimeout(timer);
    };
  }, [tab, evaluationSurface, contextKey, api, memoryUser]);

  useEffect(() => {
    if (!INFO_TABS.includes(tab)) {
      setInfoState({ loading: false, evaluation: null, error: '' });
      return undefined;
    }
    let alive = true;
    setInfoState({ loading: true, evaluation: null, error: '' });
    api(infoRequestPath(tab))
      .then((response) => {
        if (!alive) return;
        if (!isInformationalEvaluation(response)) {
          throw new Error('پاسخ راهنمای اطلاعاتی کامل یا معتبر نیست.');
        }
        setInfoState({ loading: false, evaluation: response, error: '' });
      })
      .catch((err) => {
        if (alive) setInfoState({ loading: false, evaluation: null, error: errorMessage(err, 'امکان دریافت راهنمای اطلاعاتی وجود ندارد.') });
      });
    return () => { alive = false; };
  }, [tab, api, guideRetry]);

  useEffect(() => {
    if (!open) return undefined;
    const previousFocus = document.activeElement;
    const onKeyDown = (event) => {
      if (event.key === 'Escape') {
        setOpen(false);
        return;
      }
      if (event.key !== 'Tab') return;
      const dialog = dialogRef.current;
      const focusables = focusableIn(dialog);
      if (!dialog) return;
      if (focusables.length === 0) {
        event.preventDefault();
        dialog.focus();
        return;
      }
      const first = focusables[0];
      const last = focusables[focusables.length - 1];
      const active = document.activeElement;
      if (!dialog.contains(active)) {
        event.preventDefault();
        (event.shiftKey ? last : first).focus();
        return;
      }
      if (event.shiftKey && active === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && active === last) {
        event.preventDefault();
        first.focus();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    if (closeRef.current) closeRef.current.focus();
    const hiddenBackground = hideModalBackground(stageRef.current);
    return () => {
      window.removeEventListener('keydown', onKeyDown);
      restoreModalBackground(hiddenBackground);
      if (previousFocus && typeof previousFocus.focus === 'function' && document.contains(previousFocus)) previousFocus.focus();
    };
  }, [open]);

  if (!tab) return null;

  const guide = guideState.response ? guideState.response.guide : null;
  const evaluation = evaluationState.evaluation;
  const infoEvaluation = infoTab && infoState.evaluation && infoState.evaluation.surface === tab ? infoState.evaluation : null;
  const hasError = Boolean(guideState.error || (LIVE_TABS.includes(tab) && evaluationState.error));
  const globalStatus = evaluation ? evaluation.global_status : (hasError ? 'UNKNOWN' : 'GUIDE');
  const tone = toneOf(globalStatus);
  const pageTitle = guide ? guide.title_fa : 'راهنمای عملیات';
  const statusLine = evaluation
    ? (STATUS_LABELS[evaluation.global_status] || evaluation.global_status)
    : (hasError ? 'وضعیت نامعلوم است' : (infoTab ? 'راهنمای اطلاعاتی؛ بدون وضعیت زنده' : 'راهنمای این صفحه'));
  const dynamicAction = evaluation && evaluation.findings && evaluation.findings[0]
    ? evaluation.findings[0].next_action
    : null;
  const nextAction = dynamicAction || (guide && guide.next_action);
  const actionAllowed = nextAction && nextAction.tab !== tab && typeof canNavigate === 'function' && canNavigate(nextAction.tab);
  const dynamicAsOf = evaluation ? formatAsOf(evaluation.as_of) : '';
  const guideAsOf = guideState.response ? formatAsOf(guideState.response.as_of) : '';

  function openPanel() {
    setOpen(true);
  }

  function closePanel() {
    setOpen(false);
  }

  function goNext() {
    if (!actionAllowed) return;
    closePanel();
    onNavigate(nextAction.tab);
  }

  function submitQuestion(event) {
    if (event) event.preventDefault();
    const asked = question.trim();
    if (!asked || searchState.loading) return;
    searchSeqRef.current += 1;
    const seq = searchSeqRef.current;
    setSearchState({ loading: true, results: null, error: '' });
    api(`/operational-supervisor/page-guide?q=${encodeURIComponent(asked)}`)
      .then((response) => {
        if (seq !== searchSeqRef.current) return;
        if (!response || !Array.isArray(response.matches)) {
          setSearchState({ loading: false, results: null, error: 'پاسخ دانشنامه کامل نیست.' });
          return;
        }
        setSearchState({ loading: false, results: response.matches.slice(0, 8), error: '' });
      })
      .catch((err) => {
        if (seq !== searchSeqRef.current) return;
        setSearchState({ loading: false, results: null, error: errorMessage(err, 'امکان جستجو در دانشنامه وجود ندارد.') });
      });
  }

  return (
    <>
      <button
        ref={openerRef}
        type="button"
        className={`jojo-fab jojo-tone-${tone}`}
        aria-label={`جوجو، سرپرست هوشمند عملیات — ${statusLine}`}
        aria-haspopup="dialog"
        aria-expanded={open}
        title={statusLine}
        onClick={openPanel}
      >
        <span className="jojo-avatar-chip" aria-hidden="true">
          <img src={jojoAvatar} alt="" />
        </span>
        <span className="jojo-fab-label">جوجو</span>
        <span className="jojo-fab-dot" aria-hidden="true" />
      </button>

      {open && (
        <div
          ref={stageRef}
          className="jojo-stage"
          onMouseDown={(event) => { if (event.target === event.currentTarget) closePanel(); }}
        >
          <section
            ref={dialogRef}
            tabIndex={-1}
            className={`jojo-dialog jojo-tone-${tone}`}
            role="dialog"
            aria-modal="true"
            aria-labelledby="jojo-dialog-title"
          >
            <button
              ref={closeRef}
              type="button"
              className="jojo-close"
              onClick={closePanel}
              aria-label="بستن راهنمای جوجو"
            >×</button>

            <header className="jojo-hero">
              <div className="jojo-avatar-hero" aria-hidden="true">
                <img src={jojoAvatar} alt="" />
              </div>
              <div className="jojo-hero-copy">
                <span className="jojo-kicker">جوجو · سرپرست هوشمند عملیات</span>
                <h2 id="jojo-dialog-title">{pageTitle}</h2>
                <p>{guide ? guide.purpose_fa : (guideState.loading ? 'در حال آماده‌سازی راهنمای این صفحه…' : 'راهنمای این صفحه در دسترس نیست.')}</p>
              </div>
            </header>

            <div className="jojo-dialog-body">
              {LIVE_TABS.includes(tab) && (
                <section className={`jojo-live jojo-tone-${tone}`} aria-label={LIVE_TITLES[tab]}>
                  <h3>{LIVE_TITLES[tab]}</h3>
                  {evaluationState.loading && <p>در حال بررسی اسناد و موجودی…</p>}
                  {evaluationState.error && <p role="status">امکان بررسی وضعیت وجود ندارد: {evaluationState.error} نتیجه نامعلوم است؛ نه صفر و نه «انجام شد».</p>}
                  {evaluation && (
                    <>
                      <p className="jojo-live-summary" role="status">{evaluation.summary_fa}</p>
                      <JoJoStepList steps={evaluation.flow_steps} />
                      <p className="jojo-footnote">
                        شاهد از اسناد همین شرکت در {dynamicAsOf || 'زمان نامعلوم'} · {evaluation.workflow_id || 'گردش نامعلوم'} · {evaluation.rule_set_version} · {evaluation.graph_version || 'graph?'}
                      </p>
                    </>
                  )}
                  {!evaluation && !evaluationState.loading && !evaluationState.error && memory && (
                    <p className="jojo-footnote">
                      آخرین ارزیابی این سطح در حافظهٔ این مرورگر: {STATUS_LABELS[memory.status] || 'نامعلوم'} · {memory.workflow_id || '—'} · {formatAsOf(memory.as_of) || 'زمان نامعلوم'}
                    </p>
                  )}
                  {outcome && outcome.surface === evaluationSurface && (
                    <p className="jojo-footnote">
                      آخرین اقدام موفق این تب: {OUTCOME_LABELS[outcome.action]} · ساعت {formatAsOf(outcome.at) || 'نامعلوم'}
                    </p>
                  )}
                </section>
              )}

              {infoTab && (
                <section className="jojo-live jojo-info" aria-label="راهنمای اطلاعاتی بدون وضعیت زنده">
                  <h3>راهنمای اطلاعاتی — بدون وضعیت زنده</h3>
                  <p className="jojo-footnote">
                    این پاسخ از گراف دانش و راهنمای ثابت صفحه می‌آید؛ هیچ سند، موجودی یا عدد زنده‌ای را نمی‌خواند.
                  </p>
                  {infoState.loading && <p>در حال دریافت راهنمای اطلاعاتی…</p>}
                  {infoState.error && (
                    <p role="status">
                      راهنمای اطلاعاتی دریافت نشد: {infoState.error} راهنمای ثابت این صفحه در ادامه نمایش داده می‌شود.
                      <button type="button" onClick={() => setGuideRetry((value) => value + 1)}>تلاش دوباره</button>
                    </p>
                  )}
                  {infoEvaluation && (
                    <>
                      <p className="jojo-live-summary" role="status">{infoEvaluation.summary_fa}</p>
                      {Array.isArray(infoEvaluation.workflows) && infoEvaluation.workflows.length > 0 && (
                        <p className="jojo-footnote">
                          گردش‌های مرتبط طبق گراف: {infoEvaluation.workflows.map((workflow) => `${workflow.label_fa || workflow.workflow_id} (${workflow.workflow_id})`).join(' · ')}
                        </p>
                      )}
                      <p className="jojo-footnote">
                        وضعیت زنده: نامعلوم — بررسی نشد · زمان پاسخ: {formatAsOf(infoEvaluation.as_of) || 'نامعلوم'} · {infoEvaluation.evaluator_id} · {infoEvaluation.rule_set_version} · {infoEvaluation.graph_version || 'graph?'}
                      </p>
                    </>
                  )}
                </section>
              )}

              {guideState.loading && !guide && (
                <div className="jojo-skeleton" aria-label="در حال بارگذاری راهنما"><span /><span /><span /></div>
              )}

              {!guideState.loading && guideState.error && (
                <section className="jojo-error-box" role="status">
                  <p>راهنمای این صفحه دریافت نشد: {guideState.error}</p>
                  <button type="button" onClick={() => setGuideRetry((value) => value + 1)}>تلاش دوباره</button>
                </section>
              )}

              {guide && (
                <>
                  {infoEvaluation && Array.isArray(infoEvaluation.flow_steps) && infoEvaluation.flow_steps.length > 0 ? (
                    <section className="jojo-guide-section jojo-steps-guide">
                      <h3>در این صفحه چه کاری انجام بدهم؟ <small>گام‌های اطلاعاتی</small></h3>
                      <JoJoStepList steps={infoEvaluation.flow_steps} />
                    </section>
                  ) : (
                    <section className="jojo-guide-section jojo-steps-guide">
                      <h3>در این صفحه چه کاری انجام بدهم؟</h3>
                      <ol>
                        {guide.steps_fa.map((step, index) => <li key={`step-${index}`}>{step}</li>)}
                      </ol>
                    </section>
                  )}
                  <div className="jojo-guide-columns">
                    <GuideList title="پیش‌نیازها" items={guide.prerequisites_fa} className="jojo-prerequisites" />
                    <GuideList title="راهنمایی‌ها" items={guide.tips_fa} className="jojo-tips" />
                  </div>
                  {guide.warnings_fa && guide.warnings_fa.length > 0 && (
                    <GuideList title="هشدارها" items={guide.warnings_fa} className="jojo-warnings" />
                  )}

                  {guide.sources && guide.sources.length > 0 && (
                    <details className="jojo-details">
                      <summary>منبع این راهنما</summary>
                      <p>{guide.sources.join(' · ')}</p>
                      <p className="jojo-footnote">آخرین بررسی صفحه: {guideAsOf || '—'} · {guideState.response.rule_set_version} · {guideState.response.graph_version || ''}</p>
                    </details>
                  )}
                </>
              )}

              {evaluation && Array.isArray(evaluation.findings) && evaluation.findings.length > 0 && (
                <details className="jojo-details" open={evaluation.findings.length === 1}>
                  <summary>جزئیات یافته‌های زنده ({evaluation.findings.length})</summary>
                  <ul>
                    {evaluation.findings.map((finding, index) => (
                      <li key={`${finding.rule_id}-${index}`}>
                        <strong>{finding.message_fa}</strong>
                        <small>{finding.rule_id} · {finding.reason_code} · {finding.decision}</small>
                        {finding.explain_path && finding.explain_path.length > 0 && <small>{finding.explain_path.join(' ← ')}</small>}
                      </li>
                    ))}
                  </ul>
                </details>
              )}

              <section className="jojo-guide-section" aria-label="پرسش از دانشنامه">
                <h3>پرسش از دانشنامه</h3>
                <p className="jojo-footnote">پرسش خود را دربارهٔ فرایندها و قواعد عملیات بنویسید؛ نتایج از دانشنامهٔ راهنما می‌آید، نه از وضعیت زندهٔ اسناد.</p>
                <form
                  aria-label="پرسش از دانشنامه"
                  onSubmit={submitQuestion}
                  style={{ display: 'flex', flexWrap: 'wrap', gap: '0.5rem', marginTop: '0.5rem' }}
                >
                  <input
                    type="search"
                    value={question}
                    onChange={(event) => setQuestion(event.target.value)}
                    placeholder="مثلاً: ثبت طاقه چه پیش‌نیازهایی دارد؟"
                    aria-label="پرسش از دانشنامه"
                    style={{ flex: '1 1 14rem', minWidth: 0 }}
                  />
                  <button type="submit" disabled={searchState.loading || !question.trim()}>پرسش</button>
                </form>
                {searchState.loading && <p role="status">در حال جستجو در دانشنامه…</p>}
                {searchState.error && <p role="status">جستجو در دانشنامه انجام نشد: {searchState.error}</p>}
                {searchState.results && searchState.results.length === 0 && (
                  <p role="status">در دانشنامه نتیجه‌ای برای این پرسش پیدا نشد.</p>
                )}
                {searchState.results && searchState.results.length > 0 && (
                  <ul aria-label="نتایج دانشنامه">
                    {searchState.results.map((match, index) => (
                      <li key={`${match.id || 'match'}-${index}`}>
                        <strong>{match.label_fa}</strong>
                        <small style={{ marginInlineStart: '0.4rem' }}>{match.type}</small>
                        <p style={{ margin: '0.2rem 0 0' }}>{match.summary_fa}</p>
                      </li>
                    ))}
                  </ul>
                )}
              </section>

              {actionAllowed && (
                <button type="button" className="jojo-action" onClick={goNext}>
                  {nextAction.label} ←
                </button>
              )}

              <p className="jojo-footnote jojo-disclaimer">
                جوجو فقط می‌بیند و راهنمایی می‌کند؛ هیچ سندی را ثبت، حذف یا اصلاح نمی‌کند و هیچ موجودی را تغییر نمی‌دهد.
                تصمیم نهایی و اعتبارسنجی با همان فرم و سرور است.
              </p>
            </div>
          </section>
        </div>
      )}
    </>
  );
}

// Pure helpers exported for the Node contract test (no runtime consumer).
export { INFO_TABS, INFO_MODE, infoRequestPath, isInformationalEvaluation };
