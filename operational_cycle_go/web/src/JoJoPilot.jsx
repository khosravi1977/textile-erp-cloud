import React, { useEffect, useState } from 'react';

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
};
const STATUS_TONE = {
  ALLOW: 'ok',
  WARN: 'warn',
  GUIDE: 'guide',
  UNKNOWN: 'unknown',
  BLOCK: 'block',
};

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

function queryFromContext(context) {
  const params = new URLSearchParams();
  const entries = {
    machine: context.machine ?? '',
    chelle_id: context.chelle_id ?? '',
    kala_id: context.kala_id ?? '',
    ham_chelle: context.ham_chelle ?? '',
    ham_pod: context.ham_pod ?? '',
    shom_chelle: context.shom_chelle ?? '',
    weight: context.weight ?? '',
    metr: context.metr ?? '',
    tar_percent: context.tar_percent ?? '',
    pod_percent: context.pod_percent ?? '',
    editing_id: context.editing_id ?? 0,
  };
  Object.entries(entries).forEach(([key, value]) => params.set(key, String(value ?? '')));
  if (context.formula_confirmed) params.set('formula_confirmed', '1');
  return params;
}

/**
 * Read-only GUIDE pilot for the salon production-roll page.
 * It never submits a form, mutates a document, or changes inventory.
 */
export default function JoJoPilot({ api, context, onNavigate, canNavigate }) {
  const [open, setOpen] = useState(false);
  const [state, setState] = useState({ loading: false, evaluation: null, error: '' });
  const contextKey = context ? JSON.stringify(context) : '';

  useEffect(() => {
    if (!context) {
      setState({ loading: false, evaluation: null, error: '' });
      return undefined;
    }
    let alive = true;
    const timer = setTimeout(async () => {
      if (!alive) return;
      setState({ loading: true, evaluation: null, error: '' });
      try {
        const evaluation = await api(`/operational-supervisor/salon-state?${queryFromContext(context).toString()}`);
        if (alive) setState({ loading: false, evaluation, error: '' });
      } catch (err) {
        if (alive) setState({ loading: false, evaluation: null, error: err?.message || 'امکان دریافت وضعیت وجود ندارد.' });
      }
    }, 350);
    return () => {
      alive = false;
      clearTimeout(timer);
    };
  }, [contextKey, api]);

  useEffect(() => {
    if (!open) return undefined;
    const onKeyDown = (event) => {
      if (event.key === 'Escape') setOpen(false);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open]);

  if (!context) return null;

  const evaluation = state.evaluation;
  const globalStatus = evaluation?.global_status || (state.error ? 'UNKNOWN' : 'GUIDE');
  const tone = toneOf(globalStatus);
  const closedTitle = state.loading && !evaluation
    ? 'در حال بررسی وضعیت…'
    : (evaluation?.summary_fa || (state.error ? 'وضعیت نامعلوم است.' : 'راهنمای عملیات'));
  const primary = evaluation?.findings?.[0];
  const otherFindings = evaluation?.findings?.slice(1) || [];
  const nextAction = primary?.next_action;
  const actionAllowed = nextAction && typeof canNavigate === 'function' && canNavigate(nextAction.tab);
  const asOf = formatAsOf(evaluation?.as_of || '');

  return (
    <>
      <button
        type="button"
        className={`jojo-fab jojo-tone-${tone}`}
        aria-label={`جوجو، سرپرست عملیات — ${STATUS_LABELS[globalStatus] || globalStatus}`}
        aria-expanded={open}
        title={closedTitle}
        onClick={() => setOpen((value) => !value)}
      >
        <span className="jojo-orb" aria-hidden="true">ج</span>
        <span className="jojo-fab-label">جوجو</span>
        <span className="jojo-fab-dot" aria-hidden="true" />
      </button>

      {open && (
        <aside className="jojo-panel" role="region" aria-label="پنل جوجو، سرپرست عملیات">
          <header className="jojo-header">
            <div className="jojo-identity">
              <span className="jojo-orb small" aria-hidden="true">ج</span>
              <div>
                <strong>جوجو</strong>
                <small>راهنمای آزمایشی · فقط خواندن</small>
              </div>
            </div>
            <button type="button" className="jojo-close" onClick={() => setOpen(false)} aria-label="بستن پنل جوجو">×</button>
          </header>

          <div className="jojo-context" aria-label="زمینهٔ صفحه">
            سالن تولید — ثبت طاقه
            {context.machine ? ` · ماشین ${context.machine}` : ''}
            {context.chelle_id ? ` · چله ${context.chelle_id}` : ''}
            {context.editing_id ? ' · حالت ویرایش' : ''}
          </div>

          <div className={`jojo-state jojo-tone-${tone}`}>
            <span className="jojo-state-dot" aria-hidden="true" />
            <strong>{state.loading ? 'در حال بررسی وضعیت…' : (STATUS_LABELS[globalStatus] || globalStatus)}</strong>
          </div>

          {state.error ? (
            <p className="jojo-summary" role="status">امکان بررسی وضعیت وجود ندارد: {state.error} نتیجهٔ نامعلوم است؛ نه صفر و نه «انجام شد».</p>
          ) : evaluation ? (
            <>
              <p className="jojo-summary" role="status">{evaluation.summary_fa}</p>

              {Array.isArray(evaluation.flow_steps) && evaluation.flow_steps.length > 0 && (
                <ol className="jojo-steps" aria-label="مراحل گردش کار">
                  {evaluation.flow_steps.map((step) => (
                    <li key={step.key} className={`jojo-step is-${step.state}`}>
                      <span className="jojo-step-mark" aria-hidden="true">
                        {step.state === 'done' ? '✓' : step.state === 'current' ? '◉' : step.state === 'unknown' ? '?' : '○'}
                      </span>
                      <span>{step.label}</span>
                      <small>{STEP_LABELS[step.state] || step.state}</small>
                    </li>
                  ))}
                </ol>
              )}

              {nextAction && actionAllowed && (
                <button type="button" className="jojo-action" onClick={() => onNavigate(nextAction.tab)}>
                  {nextAction.label} ←
                </button>
              )}

              {otherFindings.length > 0 && (
                <details className="jojo-details">
                  <summary>{otherFindings.length} نکتهٔ دیگر</summary>
                  <ul>
                    {otherFindings.map((finding, index) => (
                      <li key={`${finding.rule_id}-${index}`}>{finding.message_fa}</li>
                    ))}
                  </ul>
                </details>
              )}

              <details className="jojo-details">
                <summary>چرا؟ و منبع</summary>
                <dl className="jojo-evidence">
                  <div><dt>وضعیت</dt><dd>{evaluation.rule_set_version} · {evaluation.mode}</dd></div>
                  <div><dt>زمان شاهد</dt><dd>{asOf || '—'}</dd></div>
                  {evaluation.findings?.map((finding, index) => (
                    <div key={`${finding.rule_id}-evidence-${index}`}>
                      <dt>{finding.rule_id}</dt>
                      <dd>{finding.reason_code} · {finding.decision}</dd>
                    </div>
                  ))}
                </dl>
                <p className="jojo-footnote">
                  این پنل تصمیم نهایی نیست و هیچ سندی ثبت، حذف یا اصلاح نمی‌کند. ثبت نهایی و اعتبارسنجی موجودی با همان فرم و سرور است.
                </p>
              </details>
            </>
          ) : (
            <div className="jojo-skeleton" aria-hidden="true"><span /><span /><span /></div>
          )}
        </aside>
      )}
    </>
  );
}
