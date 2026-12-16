import React, { useEffect, useState } from 'react';

function formatCount(value) {
  return Number(value || 0).toLocaleString('fa-IR');
}

export default function MachineFormulaFields({ form, set, Input, Select, api }) {
  const [chelles, setChelles] = useState([]);
  const machine = String(form.machine || '').trim();

  useEffect(() => {
    let cancelled = false;
    if (!machine) {
      setChelles([]);
      return undefined;
    }
    const timer = setTimeout(async () => {
      try {
        const rows = await api(`/formulas/machine-chelles?machine=${encodeURIComponent(machine)}`);
        if (!cancelled) setChelles(Array.isArray(rows) ? rows : []);
      } catch {
        if (!cancelled) setChelles([]);
      }
    }, 300);
    return () => { cancelled = true; clearTimeout(timer); };
  }, [machine, api]);

  const applyItems = [
    { id: 'none', name: 'نه؛ فقط چله‌های جدید (پیش‌فرض)' },
    { id: 'matching', name: 'بله؛ فقط چله‌هایی که روی فرمول قبلی این ماشین هستند' },
    { id: 'all', name: 'بله؛ همه چله‌ها و طاقه‌های این ماشین' },
    ...chelles.map(c => ({
      id: `chelle:${c.shom_chelle}`,
      name: `فقط چله ${c.shom_chelle}${Number(c.rolls) ? ` — ${formatCount(c.rolls)} طاقه ثبت‌شده` : ''}`,
    })),
  ];

  return <>
    <Input label="شماره یا نام ماشین" value={form.machine} onChange={v => {
      set('machine', v);
      if (String(form.apply_existing || '').startsWith('chelle:')) set('apply_existing', 'none');
    }} hint="عدد مثل ۷ یا شناسه متنی مثل M-1 و نام ماشین پذیرفته می‌شود." />
    <Input label="درصد پیش‌فرض تار" type="number" value={form.tar_percent} onChange={v => set('tar_percent', Number(v))} hint="برای چله جدید پیشنهاد می‌شود؛ جمع تار و پود باید دقیقاً ۱۰۰ باشد." />
    <Input label="درصد پیش‌فرض پود" type="number" value={form.pod_percent} onChange={v => set('pod_percent', Number(v))} hint="نسبت نهایی هر چله در سالن تولید تایید می‌شود." />
    <Input label="توضیحات" value={form.tozih} onChange={v => set('tozih', v)} />
    <Select label="اعمال روی محصولات ثبت‌شده" value={form.apply_existing || 'none'} onChange={v => set('apply_existing', v)} items={applyItems} />
  </>;
}