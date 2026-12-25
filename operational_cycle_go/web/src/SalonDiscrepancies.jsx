import React, { useCallback, useEffect, useRef, useState } from 'react';

const format = value => Number(value || 0).toLocaleString('fa-IR');
const entities = { production_roll: 'ثبت طاقه' };
const errors = {
  STOCK_INSUFFICIENT: 'موجودی کافی نیست',
  DUPLICATE_CODE: 'کد طاقه تکراری است',
  VALIDATION_FAILED: 'داده نامعتبر است',
  IDEMPOTENCY_KEY_REUSED: 'شناسه ارسال با داده دیگری استفاده شده است',
};

export default function SalonDiscrepancies({ api }) {
  const [data, setData] = useState(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const request = useRef(0);
  const load = useCallback(async () => {
    const current = ++request.current;
    setLoading(true);
    setError('');
    try {
      const result = await api('/offline-salon/discrepancies');
      if (result?.version !== 1 || !Array.isArray(result.rejected_receipts) || !Array.isArray(result.queue_blocked_devices) || !Array.isArray(result.stock_discrepancies) || !Array.isArray(result.revoked_lease_discrepancies)) {
        throw new Error('گزارش مغایرت‌ها کامل دریافت نشد.');
      }
      if (current === request.current) setData(result);
    } catch (failure) {
      if (current === request.current) {
        setData(null);
        setError(failure.message || 'دریافت مغایرت‌ها ممکن نشد؛ دوباره تلاش کنید.');
      }
    } finally {
      if (current === request.current) setLoading(false);
    }
  }, [api]);
  useEffect(() => { load(); return () => { request.current++; }; }, [load]);

  return <section aria-label="مغایرت‌های ثبت و ارسال">
    <h3>مغایرت‌های ثبت و ارسال</h3>
    <button type="button" onClick={load} disabled={loading}>{loading ? 'در حال دریافت...' : 'بررسی دوبارهٔ مغایرت‌ها'}</button>
    {loading && !data && <p role="status">در حال دریافت رکوردهای نیازمند پیگیری…</p>}
    {error && <p role="alert">{error}</p>}
    {data && <>
      <p>کد/رکورد ردشده: <strong>{format(data.rejected_count)}</strong> · دستگاه با صف حل‌نشده: <strong>{format(data.queue_blocked_device_count)}</strong> · موجودی نیازمند بررسی: <strong>{format(data.stock_discrepancy_count)}</strong> · رزرو لغوشده با کد بدون ردیف: <strong>{format(data.revoked_lease_discrepancy_count)}</strong></p>
      {data.rejected_count === 0
        ? <p>رکورد ردشده‌ای در سوابق ثبت نشده است.</p>
        : <div className="table-wrap"><table>
          <thead><tr><th>شناسه پیگیری</th><th>نوع</th><th>دستگاه</th><th>کاربر</th><th>علت</th><th>زمان</th></tr></thead>
          <tbody>{data.rejected_receipts.map(row => <tr key={row.client_uuid}>
            <td><bdi dir="ltr" title={row.client_uuid}>{String(row.client_uuid).slice(0, 8)}…</bdi></td>
            <td>{entities[row.entity_type] || row.entity_type}</td>
            <td><bdi dir="ltr">{String(row.device_id).slice(-8)}</bdi></td><td>{row.username}</td>
            <td>{errors[row.error_code] || row.error_code || 'خطای نامشخص'}{row.error_message && <div>{row.error_message}</div>}</td>
            <td><bdi dir="ltr">{new Date(row.updated_at).toLocaleString('fa-IR')}</bdi></td>
          </tr>)}</tbody>
        </table></div>}
      {data.queue_blocked_device_count > 0 && <>
        <h4>دستگاه‌های با صف حل‌نشده</h4>
        <ul>{data.queue_blocked_devices.map(row => <li key={row.device_id}>
          دستگاه <bdi dir="ltr">{String(row.device_id).slice(-8)}</bdi> · {row.username} ·
          {' '}{format(Number(row.queue_pending || 0) + Number(row.queue_sending || 0))} در صف ·
          {' '}{format(row.queue_rejected)} ردشده
        </li>)}</ul>
      </>}
      {data.stock_discrepancy_count > 0 && <>
        <h4>موجودی نخ ماشین‌های نیازمند بررسی</h4>
        <div className="table-wrap"><table>
          <thead><tr><th>ماشین</th><th>چله</th><th>مانده تار</th><th>مانده پود</th><th>کسری پود</th><th>وضعیت</th></tr></thead>
          <tbody>{data.stock_discrepancies.map(item => <tr key={`${item.machine}:${item.chelle_id}:${item.shom_chelle}`}>
            <td>{item.machine || 'نامشخص'}</td><td>{item.shom_chelle || item.chelle_id}</td>
            <td>{item.warp_balance == null ? 'نامشخص' : format(item.warp_balance)}</td>
            <td>{item.weft_balance == null ? 'نامشخص' : format(item.weft_balance)}</td>
            <td>{item.weft_shortage == null ? 'نامشخص' : format(item.weft_shortage)}</td>
            <td>{item.issue || 'موجودی یا رزرو نیازمند بررسی است'}</td>
          </tr>)}</tbody>
        </table></div>
      </>}
      {data.revoked_lease_discrepancy_count > 0 && <>
        <h4>رزروهای لغوشده با کد بدون ردیف فعلی</h4>
        <div className="table-wrap"><table>
          <thead><tr><th>دستگاه</th><th>کاربر</th><th>بازه رزرو</th><th>کد بدون ردیف فعلی</th><th>وضعیت</th></tr></thead>
          <tbody>{data.revoked_lease_discrepancies.map(row => <tr key={row.lease_id}>
            <td><bdi dir="ltr">{String(row.device_id).slice(-8)}</bdi></td><td>{row.username}</td>
            <td>{format(row.start_code)} تا {format(row.end_code)}</td><td>{format(row.without_current_roll)}</td>
            <td>رزرو لغوشده؛ نیازمند پیگیری</td>
          </tr>)}</tbody>
        </table></div>
      </>}
    </>}
  </section>;
}
