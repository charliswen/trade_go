import { useId, useState, type FormEvent } from 'react';
import { formatDateTime } from '@trade/shared';
import { Check, X } from 'lucide-react';
import { Alert, Badge, Button, Card, CountrySelect, Input, Select, Textarea } from '@/components/ui';
import { adminApi, type MerchantInfo, type MerchantKYBInfo, type UpsertMerchantKYBReq } from '@/lib/api';
import { markElementFormDirty } from '@/lib/unsavedGuard';
import { ENTITY_TYPE_META, KYB_STATUS_META } from './constants';
import { errorMessage } from './merchantDetailData';
import { MerchantDetailField, MerchantDetailSectionHeading } from './MerchantDetailFields';
import { kybReviewPayload, kybSummary } from './merchantDetailView';

const TEXT_FIELDS = [
  ['legal_name', '法定全称'], ['dba_name', 'DBA 简称'], ['reg_no', '注册号'],
  ['tax_id', '税号'], ['mcc', 'MCC'], ['website_url', '官网'],
  ['contact_name', '联系人'], ['contact_email', '联系邮箱'],
] as const;

const LONG_FIELDS = [
  ['reg_address', '注册地址'], ['ubo_info', '最终受益人（UBO JSON）'], ['documents', '证照资料（JSON）'],
] as const;

function kybForm(merchant: MerchantInfo, record: MerchantKYBInfo | null): UpsertMerchantKYBReq {
  return {
    legal_name: record?.legal_name ?? '',
    dba_name: record?.dba_name ?? '',
    entity_type: record?.entity_type || 1,
    reg_country: record?.reg_country ?? merchant.country_code ?? '',
    reg_no: record?.reg_no ?? '',
    tax_id: record?.tax_id ?? '',
    mcc: record?.mcc ?? '',
    website_url: record?.website_url ?? '',
    reg_address: record?.reg_address ?? '',
    contact_name: record?.contact_name ?? '',
    contact_email: record?.contact_email ?? '',
    ubo_info: record?.ubo_info ?? '',
    documents: record?.documents ?? '',
    submit_for_review: false,
  };
}

export function MerchantSingleKYBTab({ merchant, record, onChanged }: {
  merchant: MerchantInfo;
  record: MerchantKYBInfo | null;
  onChanged: (record: MerchantKYBInfo) => void;
}) {
  const [form, setForm] = useState<UpsertMerchantKYBReq | null>(null);
  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [opinion, setOpinion] = useState(record?.reject_reason ?? '');
  const [opinionRequired, setOpinionRequired] = useState(false);
  const [reviewError, setReviewError] = useState('');
  const [saveError, setSaveError] = useState('');
  const [notice, setNotice] = useState('');
  const editFormId = useId();
  const editActionId = `${editFormId}-action`;
  const opinionId = useId();
  const opinionErrorId = `${opinionId}-error`;
  const status = record?.kyb_status ?? 0;
  const meta = KYB_STATUS_META[status] ?? { label: '未知', tone: 'slate' as const };
  const summary = kybSummary(record);
  const canSubmitForReview = [0, 3, 4].includes(status);
  const summaryItems = [
    { label: '企业注册名称', value: summary.legalName },
    { label: '注册号 / 税号', value: summary.registration, mono: true },
    { label: '法定代表人 / UBO', value: summary.representative },
  ];

  function change<K extends keyof UpsertMerchantKYBReq>(key: K, value: UpsertMerchantKYBReq[K]) {
    setForm((previous) => previous && { ...previous, [key]: value });
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!form || busy) return;
    const element = event.currentTarget;
    setSaveError('');
    setReviewError('');
    setNotice('');
    if (!form.legal_name.trim()) {
      setSaveError('请填写企业法定全称');
      markElementFormDirty(element);
      return;
    }
    const payload = { ...form, submit_for_review: canSubmitForReview && form.submit_for_review };
    for (const [key] of [...TEXT_FIELDS, ...LONG_FIELDS]) payload[key] = payload[key]?.trim() ?? '';
    if (payload.mcc && !/^\d{4}$/.test(payload.mcc)) {
      setSaveError('MCC 须为四位数字');
      markElementFormDirty(element);
      return;
    }
    for (const [key, label] of LONG_FIELDS.slice(1)) {
      const value = payload[key];
      if (!value) continue;
      try { JSON.parse(value); } catch {
        setSaveError(`${label}不是有效的 JSON`);
        markElementFormDirty(element);
        return;
      }
    }

    setBusy(true);
    try {
      const result = await adminApi.upsertMerchantKYB(merchant.id, payload);
      const saved = result.kyb ?? (await adminApi.getMerchantKYB(merchant.id)).kyb;
      if (!saved) throw new Error('KYB 档案提交后未能读回，请刷新确认保存结果。');
      onChanged(saved);
      setOpinion((current) => current === (record?.reject_reason ?? '') ? saved.reject_reason ?? '' : current);
      setForm(null);
      setEditing(false);
      setNotice(payload.submit_for_review ? 'KYB 档案已保存并提交审核。' : 'KYB 档案已保存。');
    } catch (err) {
      setSaveError(errorMessage(err, '保存 KYB 档案失败'));
      markElementFormDirty(element);
    } finally {
      setBusy(false);
    }
  }

  async function review(target: 2 | 3) {
    if (!record || busy || (target === 2 && status === 2)) return;
    setReviewError('');
    setNotice('');
    const payload = kybReviewPayload(target, opinion);
    if (!payload) {
      setOpinionRequired(true);
      document.getElementById(opinionId)?.focus();
      return;
    }
    setOpinionRequired(false);
    setBusy(true);
    try {
      const result = await adminApi.reviewMerchantKYB(merchant.id, payload);
      const updated = result.kyb ?? (await adminApi.getMerchantKYB(merchant.id)).kyb;
      if (!updated) throw new Error('未能读回审核结果，请刷新确认。');
      onChanged(updated);
      setOpinion(updated.reject_reason ?? '');
      setNotice(target === 2 ? 'KYB 审核已通过。' : '已驳回并记录补件原因。');
    } catch (err) {
      setReviewError(errorMessage(err, 'KYB 审核失败'));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card className="space-y-apple-sm p-apple-md">
      <MerchantDetailSectionHeading
        title="企业主体 KYB 合规档案与审核"
        description="核验营业执照、法定代表人及受益人穿透材料，给出合规审核结论"
        actions={
          <div className="flex flex-wrap gap-apple-xs">
            <Button type="button" size="sm" variant="secondary" disabled={!record || status === 2 || busy} onClick={() => void review(2)}>
              <Check aria-hidden="true" className="size-apple-sm" />
              审核通过
            </Button>
            <Button type="button" size="sm" variant="secondary" className="border-apple-ink text-apple-ink hover:bg-apple-canvas-parchment"
              disabled={!record || busy} onClick={() => void review(3)}>
              <X aria-hidden="true" className="size-apple-sm" />
              驳回补件
            </Button>
            <Button id={editActionId} type={editing ? 'submit' : 'button'} size="sm" form={editing ? editFormId : undefined}
              disabled={busy} aria-expanded={editing} aria-controls={form ? editFormId : undefined}
              onClick={editing ? undefined : (event) => {
                event.preventDefault();
                setForm(form ?? kybForm(merchant, record));
                setEditing(true);
              }}>
              {editing ? '保存 KYB 档案' : record ? '编辑 KYB 档案' : '录入 KYB 档案'}
            </Button>
          </div>
        }
      />
      <div className="flex flex-wrap items-center gap-apple-xs text-apple-fine-print leading-normal text-apple-ink-muted-80">
        <Badge tone={meta.tone} dot>KYB {meta.label}</Badge>
        <span>审核人：{record?.reviewed_by ? `#${record.reviewed_by}` : '—'} · 提交时间：{formatDateTime(record?.updated_at || record?.created_at)}</span>
      </div>
      <dl className="grid grid-cols-1 md:grid-cols-3 gap-apple-sm">
        {summaryItems.map(({ label, value, mono }) => (
          <div key={label} className="min-w-0 space-y-apple-xxs rounded-apple-md border border-apple-divider-soft bg-apple-surface-pearl px-apple-md py-apple-sm">
            <dt className="text-apple-fine-print leading-normal text-apple-ink-muted-80">{label}</dt>
            <dd className={`wrap-anywhere text-apple-caption-strong text-apple-ink${mono ? ' font-mono' : ''}`}>{value}</dd>
          </div>
        ))}
      </dl>
      <MerchantDetailField id={opinionId} label="合规审核意见">
        <Input id={opinionId} value={opinion} disabled={busy}
          placeholder="填写合规核验结论或驳回补件原因…"
          aria-invalid={opinionRequired || undefined} aria-describedby={opinionRequired ? opinionErrorId : undefined}
          onChange={(event) => {
            setOpinion(event.target.value);
            if (event.target.value.trim()) setOpinionRequired(false);
          }} />
        {opinionRequired && (
          <p id={opinionErrorId} role="alert" className="mt-apple-xxs text-apple-fine-print leading-normal text-apple-ink">
            驳回补件时请先填写合规审核意见
          </p>
        )}
      </MerchantDetailField>
      {reviewError && <Alert>{reviewError}</Alert>}
      {notice && <Alert tone="green">{notice}</Alert>}
      {form && (
        <form id={editFormId} hidden={!editing} onSubmit={(event) => void save(event)} className="border-t border-apple-divider-soft pt-apple-sm">
          <fieldset disabled={busy} className="min-w-0 space-y-apple-md">
            <legend className="mb-apple-sm text-apple-caption-strong">KYB 档案编辑</legend>
            {saveError && <Alert>{saveError}</Alert>}
            <div className="grid grid-cols-1 gap-apple-sm md:grid-cols-2 xl:grid-cols-3">
              {TEXT_FIELDS.slice(0, 2).map(([key, label]) => (
                <MerchantDetailField key={key} id={`kyb-${key}`} label={label} required={key === 'legal_name'}>
                  <Input id={`kyb-${key}`} required={key === 'legal_name'} value={form[key] ?? ''} onChange={(event) => change(key, event.target.value)} />
                </MerchantDetailField>
              ))}
              <MerchantDetailField id="kyb-entity-type" label="主体类型">
                <Select id="kyb-entity-type" value={form.entity_type} onChange={(event) => change('entity_type', Number(event.target.value))}>
                  {Object.entries(ENTITY_TYPE_META).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                </Select>
              </MerchantDetailField>
              <MerchantDetailField id="kyb-country" label="注册国家">
                <CountrySelect id="kyb-country" value={form.reg_country ?? ''} onChange={(value) => change('reg_country', value)} emptyLabel="请选择注册国家" />
              </MerchantDetailField>
              {TEXT_FIELDS.slice(2).map(([key, label]) => (
                <MerchantDetailField key={key} id={`kyb-${key}`} label={label}>
                  <Input id={`kyb-${key}`} type={key === 'contact_email' ? 'email' : 'text'} value={form[key] ?? ''} onChange={(event) => change(key, event.target.value)} />
                </MerchantDetailField>
              ))}
              {LONG_FIELDS.map(([key, label]) => (
                <MerchantDetailField key={key} id={`kyb-${key}`} label={label}>
                  <Textarea id={`kyb-${key}`} rows={4} className={key === 'reg_address' ? undefined : 'font-mono'} value={form[key] ?? ''} onChange={(event) => change(key, event.target.value)} />
                </MerchantDetailField>
              ))}
            </div>
            {canSubmitForReview && (
              <label className="inline-flex cursor-pointer items-center gap-apple-xs text-apple-caption">
                <input type="checkbox" className="size-apple-md accent-apple-primary" checked={form.submit_for_review}
                  onChange={(event) => change('submit_for_review', event.target.checked)} />
                保存时提交审核
              </label>
            )}
            <div className="flex flex-wrap justify-end gap-apple-xs">
              <Button type="button" size="sm" variant="secondary" onClick={() => {
                setEditing(false);
                document.getElementById(editActionId)?.focus();
              }}>收起</Button>
              <Button type="submit" size="sm">保存 KYB 档案</Button>
            </div>
          </fieldset>
        </form>
      )}
    </Card>
  );
}
