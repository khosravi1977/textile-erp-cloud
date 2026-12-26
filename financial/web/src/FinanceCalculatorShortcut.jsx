import React from 'react';
import './financeCalculatorShortcut.css';

export default function FinanceCalculatorShortcut() {
  return (
    <a
      href="ms-calculator:"
      className="finance-calculator-shortcut"
      aria-label="بازکردن ماشین حساب ویندوز"
      title="بازکردن ماشین حساب ویندوز"
    >
      <svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round">
        <rect x="5" y="2.5" width="14" height="19" rx="2.5" />
        <rect x="8" y="5.5" width="8" height="3" rx="0.6" />
        <path d="M8.5 12h.01M12 12h.01M15.5 12h.01M8.5 15.5h.01M12 15.5h.01M15.5 15.5h.01M8.5 19h7" />
      </svg>
      <span>ماشین حساب</span>
    </a>
  );
}
