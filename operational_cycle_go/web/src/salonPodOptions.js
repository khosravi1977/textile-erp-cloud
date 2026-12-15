function formatKg(value) {
  return Number(value || 0).toLocaleString('fa-IR');
}

export function podOptionLabel(x) {
  if (x.recorded) return `${x.hambaft} - ثبت‌شده روی طاقه`;
  const base = `${x.hambaft}${x.yarn ? ` - ${x.yarn}` : ''}`;
  if (x.selectable === false) {
    if (Number(x.balance) < 0) return `${base} - کسری ${formatKg(Math.abs(Number(x.balance)))} کیلو (غیرقابل انتخاب)`;
    return `${base} - مانده قابل استفاده ${formatKg(x.available ?? 0)} کیلو (غیرقابل انتخاب)`;
  }
  return `${base} - مانده ${formatKg(x.available ?? x.balance)} کیلو`;
}

export function podOptionsError(podData) {
  const options = podData?.items || [];
  if (options.some(x => x.selectable !== false)) return '';
  const shortage = Number(podData?.weft_shortage || 0);
  if (shortage > 0) return `مانده هم‌بافت پود این چله ${formatKg(shortage)} کیلو کسری دارد؛ ابتدا در «ورود نخ سالن» ثبت کنید.`;
  if (options.length > 0) return 'مانده هم‌بافت پود این چله پس از کسر ضایعات صفر است؛ ابتدا در «ورود نخ سالن» ثبت کنید.';
  return 'برای چله انتخاب‌شده هم‌بافت پود دارای مانده ثبت نشده است؛ ورود نخ سالن را کنترل کنید.';
}

export function selectablePodHambaft(options, current) {
  const selectable = (options || []).filter(x => x.selectable !== false);
  return selectable.find(x => x.hambaft === current)?.hambaft || selectable[0]?.hambaft || '';
}