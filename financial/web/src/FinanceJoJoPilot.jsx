import React, { useEffect, useRef, useState } from 'react';
import jojoAvatar from './assets/jojo-avatar.png';
import { FINANCE_JOJO_VERSION, financeJojoGuideFor } from './financeJojoGuides.js';
import './financeJojo.css';

const FINANCE_TEAM = [
  'مدیر حسابداری',
  'مدیر مالی',
  'کنترلر مالی',
  'حسابرس داخلی',
  'خزانه‌دار',
  'کارشناس مالیات',
];

const CONFIDENCE_LABELS = { high: 'بالا', medium: 'متوسط', low: 'پایین' };
const SEVERITY_LABELS = { critical: 'بحرانی', warning: 'هشدار', info: 'اطلاع' };

function stringList(value) {
  return Array.isArray(value) ? value.filter(item => typeof item === 'string' && item.trim()) : [];
}

function formatLookupRial(value) {
  const amount = Number(value);
  return Number.isFinite(amount) ? `${amount.toLocaleString('fa-IR')} ریال` : '—';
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

function TeamAnswer({ answer, onPick }) {
  if (!answer) return null;
  const trustedFacts = stringList(answer.trusted_facts_fa);
  const explanation = typeof answer.explanation_fa === 'string' ? answer.explanation_fa.trim() : '';
  const warnings = stringList(answer.warnings_fa);
  const needs = stringList(answer.needs_more_data_fa);
  const suggestions = stringList(answer.suggested_questions_fa);
  const findings = Array.isArray(answer.findings) ? answer.findings : [];
  const lookup = answer.lookup && typeof answer.lookup === 'object' ? answer.lookup : null;
  const lookupItems = lookup && Array.isArray(lookup.items) ? lookup.items : [];
  return (
    <section className="jojo-team-answer" aria-live="polite">
      <div className="jojo-answer-meta">
        <span className={`jojo-mode-badge jojo-mode-${answer.mode || 'local'}`}>
          {answer.mode === 'provider'
            ? 'پاسخ قطعی سرور + توضیح Viora'
            : answer.mode === 'local-fallback'
              ? 'پاسخ قطعی داخلی — Viora در دسترس نبود'
              : 'پاسخ از موتور قطعی داخلی'}
        </span>
        <span>نسخهٔ دفتر: {answer.revision ?? '—'}</span>
        <span>اعتماد: {CONFIDENCE_LABELS[answer.confidence] || 'نامشخص'}</span>
      </div>

      <h3>{answer.mode === 'provider' ? 'پاسخ قطعی مدیر حسابداری' : 'پاسخ مدیر حسابداری'}</h3>
      <p className="jojo-answer-text">{answer.answer_fa}</p>

      {lookup && (
        <div className="jojo-answer-block jojo-lookup-card">
          <h4>{lookup.title_fa || 'شاهد دفتری'}</h4>
          {lookupItems.length > 0 ? (
            <ul className="jojo-lookup-list">
              {lookupItems.map((item, index) => (
                <li key={`lookup-${index}`} className="jojo-lookup-item">
                  <div className="jojo-lookup-primary">
                    <strong>شمارهٔ چک: {item.reference || '—'}</strong>
                    {item.party ? <span> · {item.party}</span> : null}
                    <span> · {formatLookupRial(item.amount)}</span>
                  </div>
                  <div className="jojo-lookup-detail">
                    {item.due_date_label ? `سررسید: ${item.due_date_label}` : 'سررسید ثبت نشده'}
                    {item.status ? ` · وضعیت: ${item.status}` : ''}
                    {item.detail ? ` · ${item.detail}` : ''}
                  </div>
                </li>
              ))}
            </ul>
          ) : (
            <p className="jojo-footnote">موردی برای نمایش در این کارت نیست.</p>
          )}
          {lookup.truncated && (
            <p className="jojo-footnote">
              فهرست کامل {lookup.total_count} مورد است و این کارت فقط موارد اول را نشان می‌دهد.
            </p>
          )}
          {lookup.note_fa && <p className="jojo-footnote">{lookup.note_fa}</p>}
        </div>
      )}

      {trustedFacts.length > 0 && (
        <div className="jojo-answer-block">
          <h4>شواهد قطعی سرور</h4>
          <ul>{trustedFacts.map((item, index) => <li key={`trusted-${index}`}>{item}</li>)}</ul>
        </div>
      )}

      {explanation && (
        <div className="jojo-answer-block jojo-answer-explanation">
          <h4>توضیح تکمیلی Viora — غیرقطعی</h4>
          <p className="jojo-answer-text">{explanation}</p>
          <p className="jojo-footnote">
            این متن فقط بازنویسی و توضیح است؛ اعداد، اعتماد و هشدارهای این کارت از شواهد قطعی سرور می‌آیند و ملاک‌اند.
          </p>
        </div>
      )}

      {warnings.length > 0 && (
        <div className="jojo-answer-block jojo-answer-warnings">
          <h4>هشدارهای بررسی</h4>
          <ul>{warnings.map((item, index) => <li key={`warn-${index}`}>{item}</li>)}</ul>
        </div>
      )}

      {needs.length > 0 && (
        <div className="jojo-answer-block">
          <h4>برای پاسخ قطعی‌تر چه داده‌ای لازم است؟</h4>
          <ul>{needs.map((item, index) => <li key={`need-${index}`}>{item}</li>)}</ul>
        </div>
      )}

      {findings.length > 0 && (
        <div className="jojo-answer-block jojo-team-findings">
          <h4>تذکرهای ناظر مالی · {findings.length} یافته</h4>
          <ul>
            {findings.map((finding, index) => (
              <li key={`finding-${finding.id || index}`} className="jojo-finding">
                <span className={`jojo-severity jojo-severity-${finding.severity || 'info'}`}>
                  {SEVERITY_LABELS[finding.severity] || finding.severity || 'اطلاع'}
                </span>
                <span>{finding.title || finding.detail}</span>
                {finding.page && <span className="jojo-finding-page">صفحه: {finding.page}</span>}
              </li>
            ))}
          </ul>
          <p className="jojo-footnote">
            این فهرست از گزارش فقط‌خواندنی ناظر مالی همین نسخه آمده؛ یافته‌ها برای بازبینی انسانی‌اند، نه مجوز اصلاح خودکار.
          </p>
        </div>
      )}

      {suggestions.length > 0 && (
        <div className="jojo-answer-block">
          <h4>می‌توانی بعدی را بپرسی</h4>
          <div className="jojo-suggested-questions">
            {suggestions.map((item, index) => (
              <button
                key={`suggest-${index}`}
                type="button"
                className="jojo-suggestion"
                onClick={() => onPick?.(item)}
              >
                {item}
              </button>
            ))}
          </div>
        </div>
      )}
    </section>
  );
}

/**
 * JoJo's finance GUIDE + read-only team Q&A. Guidance is static; a question is
 * sent only after the user submits it. The server builds deterministic facts,
 * keeps provider text advisory, and returns the supervisor's findings. No
 * document, approval, or configuration is changed from this component.
 */
export default function FinanceJoJoPilot({ page, allowedPageIds, onNavigate, api }) {
  const [open, setOpen] = useState(false);
  const [question, setQuestion] = useState('');
  const [asking, setAsking] = useState(false);
  const [answer, setAnswer] = useState(null);
  const [askError, setAskError] = useState('');
  const closeRef = useRef(null);
  const openerRef = useRef(null);
  const askSeq = useRef(0);
  const guide = financeJojoGuideFor(page);
  const pageAllowed = Boolean(page && Array.isArray(allowedPageIds) && allowedPageIds.includes(page));

  useEffect(() => {
    askSeq.current += 1;
    setOpen(false);
    setQuestion('');
    setAnswer(null);
    setAskError('');
    setAsking(false);
  }, [page]);

  useEffect(() => () => {
    askSeq.current += 1;
  }, []);

  useEffect(() => {
    if (!open) return undefined;
    const previousFocus = document.activeElement;
    const onKeyDown = (event) => {
      if (event.key === 'Escape') setOpen(false);
    };
    window.addEventListener('keydown', onKeyDown);
    if (closeRef.current) closeRef.current.focus();
    return () => {
      window.removeEventListener('keydown', onKeyDown);
      if (previousFocus && typeof previousFocus.focus === 'function') previousFocus.focus();
    };
  }, [open]);

  if (!pageAllowed || !guide) return null;

  const nextAction = guide.next_action
    && guide.next_action.page !== page
    && allowedPageIds.includes(guide.next_action.page)
    ? guide.next_action
    : null;

  function goNext() {
    if (!nextAction) return;
    setOpen(false);
    onNavigate(nextAction.page);
  }

  async function askQuestion(event) {
    event.preventDefault();
    const text = question.trim();
    if (!text || asking || typeof api !== 'function') return;
    const seq = ++askSeq.current;
    setAsking(true);
    setAskError('');
    try {
      const result = await api('/jojo-finance/ask', { method: 'POST', body: { question: text, page } });
      if (seq !== askSeq.current) return;
      if (!result || result.success !== true || typeof result.answer_fa !== 'string') {
        throw new Error('پاسخ معتبری از سرور نرسید');
      }
      setAnswer(result);
    } catch (error) {
      if (seq !== askSeq.current) return;
      setAnswer(null);
      setAskError(error?.status === 403
        ? 'برای پرسش از تیم مالی به دسترسی خواندنی بخش مالی نیاز است.'
        : 'پاسخ‌گویی مالی اکنون در دسترس نیست؛ عدد یا تشخیصی از خودم نمی‌سازم.');
    } finally {
      if (seq === askSeq.current) setAsking(false);
    }
  }

  return (
    <>
      <button
        ref={openerRef}
        type="button"
        className="jojo-fab jojo-tone-guide"
        aria-label={`جوجو، راهنمای مالی — ${guide.title_fa}`}
        aria-haspopup="dialog"
        aria-expanded={open}
        title={`تیم مالی جوجو: ${guide.title_fa}`}
        onClick={() => setOpen(true)}
      >
        <span className="jojo-avatar-chip" aria-hidden="true">
          <img src={jojoAvatar} alt="" />
        </span>
        <span className="jojo-fab-label">جوجو</span>
        <span className="jojo-fab-dot" aria-hidden="true" />
      </button>

      {open && (
        <div
          className="jojo-stage"
          onMouseDown={(event) => { if (event.target === event.currentTarget) setOpen(false); }}
        >
          <section
            className="jojo-dialog jojo-tone-guide"
            role="dialog"
            aria-modal="true"
            aria-labelledby="jojo-dialog-title"
          >
            <button
              ref={closeRef}
              type="button"
              className="jojo-close"
              onClick={() => setOpen(false)}
              aria-label="بستن راهنمای جوجو"
            >×</button>

            <header className="jojo-hero">
              <div className="jojo-avatar-hero" aria-hidden="true">
                <img src={jojoAvatar} alt="" />
              </div>
              <div className="jojo-hero-copy">
                <span className="jojo-kicker">جوجو · تیم مالی · مدیر حسابداری</span>
                <h2 id="jojo-dialog-title">{guide.title_fa}</h2>
                <p>{guide.purpose_fa}</p>
              </div>
            </header>

            <div className="jojo-dialog-body">
              <section className="jojo-guide-section jojo-static-note">
                <h3>این نسخه چه می‌بیند؟</h3>
                <p>
                  جوجوی مالی اکنون شاخص‌های ثبت‌شدهٔ دفتر مالی و یافته‌های ناظر را فقط‌خواندنی می‌بیند.
                  پاسخ‌ها از همین شواهد ساخته می‌شوند و هیچ رکوردی را ثبت، حذف یا اصلاح نمی‌کند.
                  Viora AI اگر روی سرور فعال باشد فقط متن مشاوره را می‌نویسد؛ عدد و تصمیم از شواهد داخلی است.
                </p>
              </section>

              <section className="jojo-guide-section jojo-team-ask">
                <h3>از مدیر حسابداری بپرس</h3>
                <p className="jojo-team-intro">
                  سؤالت را بنویس؛ مثلاً «ماندهٔ خالص مهرداد قربانیان چقدر است؟» یا «چک‌های وصول‌نشده را لیست کن».
                  مدیر حسابداری با شاهد دفتری، هشدار و موارد نامعلوم پاسخ می‌دهد.
                </p>
                <div className="jojo-team-chips" aria-label="تیم مالی پشت پاسخ">
                  {FINANCE_TEAM.map(role => <span key={role} className="jojo-team-chip">{role}</span>)}
                </div>
                <div className="jojo-suggested-questions" aria-label="نمونه پرسش">
                  <button
                    type="button"
                    className="jojo-suggestion"
                    onClick={() => setQuestion('چک‌های وصول‌نشده را لیست کن')}
                  >
                    چک‌های وصول‌نشده را لیست کن
                  </button>
                </div>
                <form className="jojo-question-form" onSubmit={askQuestion}>
                  <label htmlFor="jojo-finance-question">سؤال خود را از مدیر حسابداری بپرس</label>
                  <textarea
                    id="jojo-finance-question"
                    rows={3}
                    maxLength={800}
                    value={question}
                    onChange={(event) => setQuestion(event.target.value)}
                    placeholder="مثلاً: مانده خالص مهرداد قربانیان چقدر است؟ یا: چک‌های وصول‌نشده را لیست کن"
                  />
                  <div className="jojo-question-actions">
                    <button type="submit" className="jojo-ask-button" disabled={asking || !question.trim()}>
                      {asking ? 'در حال بررسی…' : 'بپرس'}
                    </button>
                    <span>فقط‌خواندنی · پاسخ مشاوره‌ای، نه مجوز یا تأیید حسابرسی</span>
                  </div>
                </form>
                {askError && <p className="jojo-ask-error" role="alert">{askError}</p>}
                <TeamAnswer answer={answer} onPick={setQuestion} />
              </section>

              <section className="jojo-guide-section jojo-steps-guide">
                <h3>در این صفحه چه کاری انجام بدهم؟</h3>
                <ol>
                  {guide.steps_fa.map((step, index) => <li key={`step-${index}`}>{step}</li>)}
                </ol>
              </section>

              <div className="jojo-guide-columns">
                <GuideList title="پیش‌نیازها" items={guide.prerequisites_fa} className="jojo-prerequisites" />
                <GuideList title="راهنمایی‌ها" items={guide.tips_fa} className="jojo-tips" />
              </div>

              <GuideList title="هشدارها" items={guide.warnings_fa} className="jojo-warnings" />

              {nextAction && (
                <button type="button" className="jojo-action" onClick={goNext}>
                  {nextAction.label} ←
                </button>
              )}

              {guide.sources && guide.sources.length > 0 && (
                <details className="jojo-details">
                  <summary>منبع این راهنما</summary>
                  <p>{guide.sources.join(' · ')}</p>
                  <p className="jojo-footnote">راهنمای ثابت مالی · {FINANCE_JOJO_VERSION} · پرسش زنده فقط پس از ارسال سؤال</p>
                </details>
              )}

              <p className="jojo-footnote jojo-disclaimer">
                جوجو در این فاز فقط می‌بیند و توضیح می‌دهد؛ مسئولیت ثبت و تأیید نهایی با کاربر و فرم/سرور است.
                اگر داده‌ای در دسترس نیست یا گزارش کامل نیست، «نامعلوم» را باور کن، نه عدد صفر یا «انجام‌شده».
              </p>
            </div>
          </section>
        </div>
      )}
    </>
  );
}
