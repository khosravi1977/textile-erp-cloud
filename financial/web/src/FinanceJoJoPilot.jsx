import React, { useEffect, useRef, useState } from 'react';
import jojoAvatar from './assets/jojo-avatar.png';
import { FINANCE_JOJO_VERSION, financeJojoGuideFor } from './financeJojoGuides.js';
import './financeJojo.css';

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
 * JoJo's finance GUIDE pilot. It is deliberately client-side and static: it
 * explains the current finance page from reviewed guidance and never reads
 * balances, calls a model, writes a document, or relies on the current
 * fail-open page fallback. The parent passes null for any disallowed page.
 */
export default function FinanceJoJoPilot({ page, allowedPageIds, onNavigate }) {
  const [open, setOpen] = useState(false);
  const closeRef = useRef(null);
  const openerRef = useRef(null);
  const guide = financeJojoGuideFor(page);
  const pageAllowed = Boolean(page && Array.isArray(allowedPageIds) && allowedPageIds.includes(page));

  useEffect(() => {
    setOpen(false);
  }, [page]);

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

  return (
    <>
      <button
        ref={openerRef}
        type="button"
        className="jojo-fab jojo-tone-guide"
        aria-label={`جوجو، راهنمای مالی — ${guide.title_fa}`}
        aria-haspopup="dialog"
        aria-expanded={open}
        title={`راهنمای مالی: ${guide.title_fa}`}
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
                <span className="jojo-kicker">جوجو · راهنمای مالی</span>
                <h2 id="jojo-dialog-title">{guide.title_fa}</h2>
                <p>{guide.purpose_fa}</p>
              </div>
            </header>

            <div className="jojo-dialog-body">
              <section className="jojo-guide-section jojo-static-note">
                <h3>این راهنما چه می‌بیند؟</h3>
                <p>
                  نسخهٔ GUIDE مالی فقط توضیح این صفحه را نشان می‌دهد؛ هیچ مانده، سند یا وضعیت زندهٔ حسابداری را نمی‌خواند
                  و هیچ رکوردی را ثبت، حذف یا اصلاح نمی‌کند.
                </p>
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
                  <p className="jojo-footnote">راهنمای ثابت مالی · {FINANCE_JOJO_VERSION} · هنوز ارزیابی زندهٔ اسناد مالی ندارد</p>
                </details>
              )}

              <p className="jojo-footnote jojo-disclaimer">
                جوجو در این فاز فقط راهنمای صفحه است؛ تصمیم و ثبت نهایی با کاربر و همان فرم/سرور است.
                اگر داده‌ای در صفحه خطا نشان می‌دهد، آن را صفر یا «انجام‌شده» در نظر نگیر.
              </p>
            </div>
          </section>
        </div>
      )}
    </>
  );
}
