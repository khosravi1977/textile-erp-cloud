let pendingDemand = null;

export function normalizeLeaseDemandCount(value) {
  const normalized = String(value ?? '').replace(/[۰-۹]/g, digit => String('۰۱۲۳۴۵۶۷۸۹'.indexOf(digit)))
    .replace(/[٠-٩]/g, digit => String('٠١٢٣٤٥٦٧٨٩'.indexOf(digit))).trim();
  const count = normalized === '' ? NaN : Number(normalized);
  if (!Number.isInteger(count) || count < 1 || count > 100) {
    throw new Error('تعداد باید عددی بین ۱ تا ۱۰۰ باشد.');
  }
  return count;
}

/* One request at a time across the entry and status controls. A retry after a
 * lost response uses the same device and active-lease coordinates; the server
 * returns that device's existing active block instead of issuing another. */
export function requestCodeLeaseForDemand({ db, requestCodeLease, count }) {
  const safeCount = normalizeLeaseDemandCount(count);
  if (pendingDemand) return pendingDemand;
  pendingDemand = (async () => {
    const deviceId = await db.getMeta('device_id');
    const current = await db.getActiveLease('production_roll');
    const result = await requestCodeLease({
      device_id: String(deviceId || ''),
      entity_type: 'production_roll',
      count: safeCount,
      need: current ? 'more' : 'ensure',
      existing_lease_id: current?.lease_id || '',
      client_next_code: current ? Number(current.next_code) : 0,
    });
    if (!result?.lease?.lease_id) throw new Error('پاسخ رزرو کد معتبر نبود.');
    await db.ensureLocalLease(result.lease);
    return result.lease;
  })().finally(() => { pendingDemand = null; });
  return pendingDemand;
}
