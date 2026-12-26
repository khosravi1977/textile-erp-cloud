import React, { useEffect, useRef, useState } from 'react';
import jojoAvatar from './assets/jojo-avatar.png';
import { FINANCE_JOJO_VERSION, financeJojoGuideFor } from './financeJojoGuides.js';
import './financeJojo.css';

const SEVERITY_LABELS = { critical: 'بحرانی', warning: 'هشدار', info: 'اطلاع' };
const CONTROL_ACCESS_PAGES = ['financialSupervisor', 'financialHealth', 'advisor'];

function stringList(value) {
  return Array.isArray(value) ? value.filter(item => typeof item === 'string' && item.trim()) : [];
}

function formatReportTime(value) {
  if (!value) return 'ثبت نشده';
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? 'نامعتبر' : date.toLocaleString('fa-IR');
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
 * JoJo's finance control-manager view. It reads the existing read-only
 * supervisor report and does not expose a question box or write action.
 */
export default function FinanceJoJoPilot({ page, allowedPageIds, onNavigate, api, revision }) {
  const [open, setOpen] = useState(false);
  const [report, setReport] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [refresh, setRefresh] = useState(0);
  const closeRef = useRef(null);
  const openerRef = useRef(null);
  const loadSeq = useRef(0);
  const guide = financeJojoGuideFor(page);
  const pageAllowed = Boolean(page && Array.isArray(allowedPageIds) && allowedPageIds.includes(page));
  const canViewControl = Array.isArray(allowedPageIds)
    && CONTROL_ACCESS_PAGES.some(pageId => allowedPageIds.includes(pageId));

  useEffect(() => {
    loadSeq.current += 1;
    setOpen(false);
    setReport(null);
    setError('');
    setBusy(false);
  }, [page]);

  useEffect(() => () => {
    loadSeq.current += 1;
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

  useEffect(() => {
    if (!open || !canViewControl || typeof api !== 'function') return undefined;
    const seq = ++loadSeq.current;
    let active = true;
    setBusy(true);
    setError('');
    api('/supervisor/report').then((result) => {
      if (!active || seq !== loadSeq.current) return;
      if (!result || !Array.isArray(result.findings) || typeof result.revision !== 'number') {
        throw new Error('گزارش معتبری از ناظر مالی نرسید');
      }
      setReport(result);
    }).catch((requestError) => {
      if (!active || seq !== loadSeq.current) return;
      setReport(null);
      setError(requestError?.status === 403
        ? 'برای دیدن کنترل‌های مدیر تیم حسابداری به مجوز ناظر مالی، سلامت مالی یا مشاور نیاز است.'
        : 'گزارش ناظر مالی اکنون در دسترس نیست؛ وضعیت کنترل قابل تأیید نیست.');
    }).finally(() => {
      if (active && seq === loadSeq.current) setBusy(false);
    });
    return () => {
      active = false;
      if (seq === loadSeq.current) loadSeq.current += 1;
    };
  }, [open, canViewControl, api, revision, refresh]);

  if (!pageAllowed || !guide || !canViewControl) return null;

  const nextAction = guide.next_action
    && guide.next_action.page !== page
    && allowedPageIds.includes(guide.next_action.page)
    ? guide.next_action
    : null;
  const findings = Array.isArray(report?.findings) ? report.findings : [];
  const criticalCount = findings.filter(item => item.severity === 'critical').length;
  const warningCount = findings.filter(item => item.severity === 'warning').length;
  const coverage = stringList(report?.coverage);
  const revisionMatches = typeof revision !== 'number' || report?.revision === revision;
  const fresh = Boolean(report && report.complete && revisionMatches);

  let statusKey = 'unknown';
  let statusLabel = 'در حال بررسی گزارش ناظر مالی…';
  if (!report) {
    statusLabel = error ? 'نامعلوم — گزارش در دسترس نیست' : 'در حال بررسی گزارش ناظر مالی…';
  } else if (!report.complete) {
    statusLabel = 'نامعلوم — پوشش کنترل کامل نیست';
  } else if (!revisionMatches) {
    statusLabel = 'نامعلوم — گزارش با نسخهٔ فعلی دفتر هم‌نسخه نیست';
  } else if (criticalCount > 0) {
    statusKey = 'critical';
    statusLabel = `نیازمند رسیدگی فوری — ${criticalCount} یافتهٔ بحرانی`;
  } else if (warningCount > 0) {
    statusKey = 'warning';
    statusLabel = `نیازمند بررسی — ${warningCount} هشدار`;
  } else {
    statusKey = 'clear';
    statusLabel = 'در محدودهٔ بررسی‌شده، یافته‌ای ثبت نشد';
  }

  function goNext() {
    if (!nextAction) return;
    setOpen(false);
    onNavigate(nextAction.page);
  }

  return (
    <>
      <button
        ref={openerRef}
        type="button"
        className="jojo-fab jojo-tone-guide"
        aria-label={`جوجو، مدیر تیم حسابداری — ${guide.title_fa}`}
        aria-haspopup="dialog"
        aria-expanded={open}
        title={`مدیر تیم حسابداری جوجو: ${guide.title_fa}`}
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
              aria-label="بستن پنل مدیر تیم حسابداری"
            >×</button>

            <header className="jojo-hero">
              <div className="jojo-avatar-hero" aria-hidden="true">
                <img src={jojoAvatar} alt="" />
              </div>
              <div className="jojo-hero-copy">
                <span className="jojo-kicker">جوجو · مدیر تیم حسابداری · کنترل و نگهداشت</span>
                <h2 id="jojo-dialog-title">{guide.title_fa}</h2>
                <p>{guide.purpose_fa}</p>
              </div>
            </header>

            <div className="jojo-dialog-body">
              <section className="jojo-guide-section jojo-static-note">
                <h3>نقش جوجو</h3>
                <p>
                  جوجو مدیر تیم حسابداری است: دفتر مالی، تراز، صحت ثبت تراکنش‌ها و یافته‌های ناظر را می‌پاید.
                  این نما فقط‌خواندنی است و هیچ سندی را ثبت، تأیید، اصلاح یا حذف نمی‌کند.
                  اگر گزارش کامل یا هم‌نسخه نباشد، وضعیت «نامعلوم» اعلام می‌شود.
                </p>
              </section>

              <section className="jojo-guide-section jojo-control-panel">
                <div className="jojo-control-heading">
                  <h3>کنترل‌های مدیر تیم حسابداری</h3>
                  <button
                    type="button"
                    className="jojo-suggestion"
                    onClick={() => setRefresh(value => value + 1)}
                    disabled={busy}
                  >
                    {busy ? 'در حال بازخوانی…' : 'بازخوانی کنترل‌ها'}
                  </button>
                </div>
                <p className="jojo-team-intro">
                  گزارش زندهٔ ناظر مالی برای همین شرکت: تراز و تطبیق اسناد، ثبت‌ها و گردش‌های متصل.
                </p>

                {error && <p className="jojo-ask-error" role="alert">{error}</p>}
                {(report || error) && (
                  <p className={`jojo-control-status jojo-control-${statusKey}`} role="status">
                    {statusLabel}
                  </p>
                )}
                {report && (
                  <>
                    <div className="jojo-control-meta">
                      <span>نسخهٔ دفتر: {report.revision}</span>
                      <span>یافته‌ها: {findings.length}</span>
                      <span>بحرانی: {criticalCount}</span>
                      <span>هشدار: {warningCount}</span>
                    </div>
                    <p className="jojo-footnote">
                      بررسی این گزارش: {formatReportTime(report.checkedAt)}
                      {report.checked != null ? ` · اقلام بررسی‌شده: ${report.checked}` : ''}
                      {report.backgroundCheckedAt ? ` · آخرین پایش پس‌زمینه: ${formatReportTime(report.backgroundCheckedAt)}` : ''}
                    </p>
                    {!fresh && !busy && (
                      <p className="jojo-footnote">
                        این گزارش کامل، تازه یا هم‌نسخهٔ دفتر فعلی نیست؛ نتیجه را «سالم» تفسیر نکن.
                      </p>
                    )}
                  </>
                )}
                {!report && busy && <p role="status">در حال دریافت گزارش کنترل از ناظر مالی…</p>}

                {findings.length > 0 && (
                  <div className="jojo-answer-block jojo-team-findings">
                    <h4>یافته‌های نیازمند بررسی · {findings.length} مورد</h4>
                    <ul>
                      {findings.map((finding, index) => (
                        <li key={`finding-${finding.id || index}`} className="jojo-finding">
                          <span className={`jojo-severity jojo-severity-${finding.severity || 'info'}`}>
                            {SEVERITY_LABELS[finding.severity] || finding.severity || 'اطلاع'}
                          </span>
                          <span>{finding.title || finding.detail}</span>
                          {finding.page && <span className="jojo-finding-page">صفحه: {finding.page}</span>}
                          {finding.reference && <span className="jojo-finding-page">مرجع: {finding.reference}</span>}
                        </li>
                      ))}
                    </ul>
                    <p className="jojo-footnote">
                      این فهرست از گزارش فقط‌خواندنی ناظر مالی همین نسخه آمده؛ یافته‌ها برای بازبینی انسانی‌اند، نه مجوز اصلاح خودکار.
                    </p>
                  </div>
                )}
                {report && fresh && findings.length === 0 && (
                  <p className="jojo-footnote">
                    نبود یافته در این گزارش به معنی سلامت کامل یا تأیید حسابرسی نیست؛ فقط در محدودهٔ قواعد بررسی‌شده مغایرتی ثبت نشد.
                  </p>
                )}

                {coverage.length > 0 && (
                  <div className="jojo-answer-block">
                    <h4>محدودهٔ بررسی</h4>
                    <ul>{coverage.map((item, index) => <li key={`coverage-${index}`}>{item}</li>)}</ul>
                  </div>
                )}

                <p className="jojo-footnote">
                  این پنل جای پرسش‌وپاسخ نیست؛ وضعیت کنترل را نشان می‌دهد و هیچ عددی را حدس نمی‌زند.
                </p>
              </section>

              <section className="jojo-guide-section jojo-steps-guide">
                <h3>راهنمای این صفحه</h3>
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
                  <p className="jojo-footnote">راهنمای ثابت مالی · {FINANCE_JOJO_VERSION} · کنترل‌ها از ناظر مالی خوانده می‌شوند</p>
                </details>
              )}

              <p className="jojo-footnote jojo-disclaimer">
                جوجو در این فاز فقط کنترل و راهنمایی می‌کند؛ مسئولیت ثبت و تأیید نهایی با کاربر و فرم/سرور است.
                اگر داده‌ای در دسترس نیست یا گزارش کامل نیست، «نامعلوم» را باور کن، نه عدد صفر یا «انجام‌شده».
              </p>
            </div>
          </section>
        </div>
      )}
    </>
  );
}
