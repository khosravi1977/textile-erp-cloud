import React, { useEffect, useRef, useState } from 'react';

const format = new Intl.NumberFormat('fa-IR', { maximumFractionDigits: 3 });
const weight = value => value == null ? 'نامشخص' : format.format(value) + ' کیلو';
const levels = { warehouse: 'انبار', warper: 'نزد چله‌پیچ', warp: 'تار', weft: 'پود', waste: 'ضایعات تخصیص‌نیافته' };
const documents = { receipt: 'رسید انبار', dispatch: 'حواله', beam: 'چله', allocation: 'گردش سالن', roll: 'طاقه', waste: 'ضایعات' };

function LedgerGroup({ group, roll }) {
  const label = [levels[group.level], group.owner, group.yarn, group.warper,
    group.machine && 'ماشین ' + group.machine, group.beam && 'شناسه چله ' + group.beam,
    group.batch && (group.level === 'waste' ? group.batch : 'هم‌بافت ' + group.batch)].filter(Boolean).join(' · ');
  return <details className="recon-group">
    <summary style={{ cursor: 'pointer' }}>
      <strong>{label}</strong> | {group.level === 'waste' ? 'جمع حرکت' : 'مانده'}: <bdi>{weight(group.balance)}</bdi>
      {group.uncertain && ' · نیازمند بررسی سند'}
      {group.first_negative && group.level !== 'waste' && <> · اولین کسری پایان روز: <bdi>{group.first_negative}</bdi></>}
    </summary>
    {group.abbreviated && <p>{format.format(group.movement_count)} سند تا <bdi>{group.last_date || 'تاریخ نامشخص'}</bdi> در این حساب ثبت شده است. برای دیدن ریز روزانه، شماره طاقه همان ماشین یا همان چله را جست‌وجو کنید.</p>}
    {!group.abbreviated &&
    <div className="table-wrap"><table>
      <thead><tr><th>روز</th><th>ابتدای روز</th><th>اسناد و تغییر وزن</th><th>پایان روز</th></tr></thead>
      <tbody>{group.days.map(day => <tr key={day.date}>
        <td><bdi>{day.date || 'تاریخ نامشخص'}</bdi></td><td>{weight(day.before)}</td>
        <td>{day.movements.map(entry => <div key={entry.source + ':' + entry.id}>
          {entry.source === 'roll' && entry.id === roll && <strong>طاقهٔ انتخابی · </strong>}
          {documents[entry.source]} {format.format(entry.id)}
          {entry.machine && ' · ماشین ' + entry.machine}
          {entry.beam_number && ' · چله ' + entry.beam_number}
          {' : '}<bdi>{weight(entry.change)}</bdi>
          {entry.issue && <strong> · {entry.issue}</strong>}
        </div>)}</td><td><strong>{weight(day.after)}</strong></td>
      </tr>)}</tbody>
    </table></div>}
  </details>;
}

export default function SalonReconciliation({ api }) {
  const [input, setInput] = useState('');
  const [result, setResult] = useState(null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const generation = useRef(0);
  useEffect(() => () => { generation.current++; }, [api]);

  async function read(code) {
    const current = ++generation.current;
    setError('');
    setResult(null);
    setBusy(true);
    try {
      const data = await api('/offline-salon/reconciliation' + (code ? '?roll=' + encodeURIComponent(code) : ''));
      if (data?.version !== 1 || !Array.isArray(data.groups)) throw new Error('گزارش کامل دریافت نشد.');
      if (current === generation.current) setResult(data);
    } catch (failure) {
      if (current === generation.current) setError(failure.message || 'خواندن اسناد ممکن نشد.');
    } finally {
      if (current === generation.current) setBusy(false);
    }
  }

  const roll = input.trim().replace(/[۰-۹٠-٩]/g, digit => String(digit.charCodeAt(0) & 15));
  return <section className="recon-section" aria-label="تطبیق اسناد و موجودی" dir="rtl">
    <h3>تطبیق اسناد و موجودی</h3>
    <form className="recon-form" onSubmit={event => { event.preventDefault(); if (!busy && /^[1-9][0-9]*$/.test(roll)) read(roll); }}>
      <button type="button" disabled={busy} onClick={() => read('')}>بررسی همهٔ مغایرت‌ها</button>
      <label> شماره طاقه <input inputMode="numeric" dir="ltr" value={input} onChange={event => setInput(event.target.value)} /></label>
      <button disabled={busy || !/^[1-9][0-9]*$/.test(roll)}>ردیابی تار و پود</button>
    </form>
    {busy && <p role="status">در حال بازسازی گردش اسناد…</p>}
    {error && <p role="alert">{error}</p>}
    {result && <>
      <p role="status">{result.roll ? 'گردش مرتبط با طاقه ' + format.format(result.roll) : 'گروه‌های بررسی‌شده: ' + format.format(result.checked) + ' · مانده منفی: ' + format.format(result.negative) + ' · نیازمند بررسی سند: ' + format.format(result.uncertain)}</p>
      <p>مانده‌ها بر اساس اسناد ثبت‌شده تا زمان گزارش هستند. ترتیب اسناد یک روز مشخص نیست. ضایعات پود و مشترک جداگانه بررسی می‌شوند. این مانده‌ها برای تخصیص نخ کافی نیستند.</p>
      {!result.groups.length && <p>{result.roll ? 'طاقه در تولید ثبت‌شده یافت نشد.' : result.checked ? 'در اسناد بررسی‌شده مغایرتی دیده نشد.' : 'سندی برای بررسی وجود ندارد.'}</p>}
      <div className="recon-groups">{result.groups.map((group, index) => <LedgerGroup key={index} group={group} roll={result.roll} />)}</div>
    </>}
  </section>;
}
