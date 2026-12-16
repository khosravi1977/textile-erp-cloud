export function outInvoiceMissingFields(form) {
  const missing = [];
  if (!String(form?.invoice_no || '').trim()) missing.push('شماره فاکتور');
  if (!String(form?.customer || '').trim()) missing.push('مشتری');
  if (!String(form?.kala || '').trim()) missing.push('نام کالا');
  if (!Array.isArray(form?.items) || !form.items.length) missing.push('طاقه‌ها');
  return missing;
}

export function outInvoiceKalaError(invoiceKala, tagheKala) {
  const invoice = String(invoiceKala || '').trim();
  const taghe = String(tagheKala || '').trim();
  if (!invoice) return '';
  if (invoice.toLocaleLowerCase() === taghe.toLocaleLowerCase()) return '';
  return `کالای طاقه (${taghe || '-'}) با نام کالای فاکتور (${invoice}) یکسان نیست`;
}

export function outInvoiceErrorMessage(err) {
  const message = String(err?.message || '').trim();
  return message || 'ذخیره فاکتور خروج انجام نشد';
}
