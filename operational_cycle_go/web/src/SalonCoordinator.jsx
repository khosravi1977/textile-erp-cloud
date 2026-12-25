import React, { useState } from 'react';
import SalonSessions from './SalonSessions.jsx';
import SalonReconciliation from './SalonReconciliation.jsx';
import SalonDiscrepancies from './SalonDiscrepancies.jsx';

const number = value => value == null ? '—' : new Intl.NumberFormat('fa-IR', { maximumFractionDigits: 3 }).format(value);

export default function SalonCoordinator({ api }) {
  const [open, setOpen] = useState(false);
  const [data, setData] = useState(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [reviewed, setReviewed] = useState(false);

  async function refresh() {
    setLoading(true);
    setError('');
    setReviewed(false);
    try {
      setData(await api('/offline-salon/coordination'));
    } catch (failure) {
      setData(null);
      setError(failure?.message || 'دریافت گزارش هماهنگی انجام نشد');
    } finally {
      setLoading(false);
    }
  }

  async function approveGap() {
    setLoading(true);
    setError('');
    try {
      await api('/offline-salon/coordination', { method: 'POST', body: { start_code: data.review_gap_start, end_code: data.review_gap_end } });
      await refresh();
    } catch (failure) {
      setError(failure?.message || 'ثبت بررسی کدها انجام نشد');
    } finally {
      setLoading(false);
      setReviewed(false);
    }
  }

  return <section className={`panel salon-coordinator${open ? ' is-open' : ''}`}>
    <div className="salon-coordinator-bar">
      <button type="button" aria-expanded={open} aria-controls="salon-coordination" onClick={() => {
        setOpen(!open);
        if (!open) refresh();
      }}>هماهنگ‌کننده کد طاقه و نخ شعب آفلاین</button>
      <span className="salon-coordinator-hint">نشست‌های آفلاین، بازه‌های رزرو کد و کنترل نخ ماشین‌ها</span>
    </div>
    {open && <div id="salon-coordination" className="salon-coordinator-body">
      <SalonSessions api={api} />
      <SalonDiscrepancies api={api} />
      <p>کد رزروشده، تولید قطعی نیست. کدهای هنوز دریافت‌نشده تا تعیین تکلیف شعبه به دستگاه دیگری واگذار نمی‌شوند.</p>
      <button type="button" className="coordinator-refresh" onClick={refresh} disabled={loading}>{loading ? 'در حال بررسی...' : 'بررسی دوباره'}</button>
      {error && <p role="alert">{error}</p>}
      {data && <>
        <SalonReconciliation api={api} />
        <p>کد آزاد بعدی پس از بررسی سالن و رزروها: <strong>{number(data.next_free_code)}</strong></p>
        <p>ابتدا مانده همان شعبه و سپس اولین شکاف آزادِ تأییدشده استفاده می‌شود. کدهای تاریخیِ تأییدنشده دوباره تخصیص نمی‌یابند.</p>
        {data.review_gap_start > 0 && <section aria-label="بررسی شکاف تاریخی">
          <h3>شکاف نیازمند بررسی مدیر: {number(data.review_gap_start)} تا {number(data.review_gap_end)}</h3>
          <p>این کدها در سوابق فعلی تولید، رزرو یا بارگیری دیده نشدند. نبود سابقه، چاپ‌نشدن یا حذف‌نشدن قدیمی را ثابت نمی‌کند. پیش از تأیید، دفتر تولید، برچسب‌ها و وضعیت شعب قطع‌شده را تطبیق دهید.</p>
          <label><input type="checkbox" checked={reviewed} onChange={event => setReviewed(event.target.checked)} /> بررسی کردم؛ این کدها قبلاً به طاقه واقعی اختصاص نیافته‌اند و قابل تخصیص هستند.</label>
          <button type="button" disabled={!reviewed || loading} onClick={approveGap}>ثبت تأیید مدیر برای تخصیص این شکاف</button>
        </section>}
        <h3>بازه‌های رزرو کد طاقه</h3>
        <p>{number(data.leases.length)} بازه برای {number(new Set(data.leases.map(lease => lease.device_id)).size)} دستگاه ثبت شده است. هر دستگاه می‌تواند چند بازه داشته باشد.</p>
        <div className="table-wrap"><table>
          <thead><tr><th>شعبه / دستگاه</th><th>کاربر</th><th>بازه رزروشده</th><th>ردیف تولید فعلی</th><th>بدون ردیف فعلی در سالن</th><th>وضعیت</th></tr></thead>
          <tbody>{data.leases.map(lease => <tr key={lease.lease_id}>
            <td>{lease.label} <bdi dir="ltr">{lease.device_id.slice(-8)}</bdi></td><td>{lease.username}</td>
            <td>{number(lease.start_code)} تا {number(lease.end_code)}</td>
            <td>{number(lease.registered)}</td><td>{number(lease.without_current_roll)}</td>
            <td>{lease.status === 'active' ? 'رزرو معتبر' : lease.status === 'revoked' ? 'لغوشده؛ نیازمند پیگیری' : 'پایان تخصیص'}</td>
          </tr>)}</tbody>
        </table></div>
        {data.leases.length === 0 && <p>رزرو آفلاینی ثبت نشده است.</p>}
        <p>بدون ردیف فعلی ممکن است کد استفاده‌نشده، ثبت محلی شعبه یا طاقه حذف‌شده باشد؛ به معنای کد آزاد یا صف واقعی شعبه نیست.</p>
        <h3>کنترل نخ اختصاص‌یافته به ماشین‌ها</h3>
        <div className="table-wrap"><table>
          <thead><tr><th>ماشین</th><th>چله</th><th>مانده تار مبدا kg</th><th>مانده پود kg</th><th>کسری هم‌بافت پود kg</th><th>رزرو پود شعب kg</th><th>پود آزاد آنلاین kg</th><th>کنترل موجودی و رزرو کل ماشین</th></tr></thead>
          <tbody>{data.stock.map(item => <tr key={`${item.machine}:${item.chelle_id}:${item.shom_chelle}`}>
            <td>{item.machine}</td><td>{item.shom_chelle}</td><td>{number(item.warp_balance)}</td>
            <td>{number(item.weft_balance)}</td><td>{number(item.weft_shortage)}
              {item.batch_shortages?.map(batch => <div key={batch.hambaft}><bdi>{batch.hambaft || 'بدون هم‌بافت'}</bdi>: {number(batch.kg)} کیلو</div>)}
            </td><td>{number(item.weft_locked)}</td><td>{number(item.weft_unreserved)}</td>
            <td>{item.issue || (item.balanced ? 'تراز' : 'نیازمند بررسی')}</td>
          </tr>)}</tbody>
        </table></div>
        {data.stock.length === 0 && <p>ماشین دارای چله یا تخصیص نخ ثبت نشده است.</p>}
        <p>موجودی قطعی پس از پذیرش طاقه در مبدا کم می‌شود. ثبت‌های شعب قطع‌شده تا اتصال بعدی برای سرور قابل مشاهده نیستند.</p>
        <p>رزرو پود، مصرف نیست. تار فعلاً سهمیه مستقل برای هر دستگاه ندارد؛ پذیرش ثبت آفلاین به کنترل موجودی هنگام همگام‌سازی وابسته است.</p>
      </>}
    </div>}
  </section>;
}
