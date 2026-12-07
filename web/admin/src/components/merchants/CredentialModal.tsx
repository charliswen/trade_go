import { useEffect, useState } from 'react';
import { Check, Copy, KeyRound, ShieldAlert } from 'lucide-react';
import { Alert, Badge, Button, Modal } from '@/components/ui';
import { copyToClipboard } from './constants';

export interface CredentialDisplayItem {
  label: string;
  value: string;
  mono?: boolean;
}

export function CredentialModal({
  open,
  onClose,
  title,
  subtitle,
  items,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  subtitle?: string;
  items: CredentialDisplayItem[];
}) {
  const [copiedKey, setCopiedKey] = useState<string>('');

  useEffect(() => {
    if (!open) setCopiedKey('');
  }, [open]);

  const handleCopy = async (key: string, value: string) => {
    const ok = await copyToClipboard(value);
    if (ok) {
      setCopiedKey(key);
      window.setTimeout(() => {
        setCopiedKey((prev) => (prev === key ? '' : prev));
      }, 1800);
    }
  };

  const handleCopyAll = async () => {
    const text = items.map((it) => `${it.label}: ${it.value}`).join('\n');
    await handleCopy('__all__', text);
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      closeOnBackdrop={false}
      size="md"
      title={
        <span className="inline-flex items-center gap-2">
          <KeyRound className="h-4 w-4 text-amber-600" />
          {title}
        </span>
      }
      subtitle={subtitle}
      badge={<Badge tone="amber">仅展示一次</Badge>}
      footer={
        <>
          <Button variant="secondary" size="sm" onClick={() => void handleCopyAll()}>
            {copiedKey === '__all__' ? (
              <>
                <Check className="h-3.5 w-3.5 text-emerald-600" />
                已复制全部信息
              </>
            ) : (
              <>
                <Copy className="h-3.5 w-3.5" />
                一键复制全部
              </>
            )}
          </Button>
          <Button size="sm" onClick={onClose}>
            我已妥善保存，关闭
          </Button>
        </>
      }
    >
      <Alert tone="amber" className="flex items-start gap-2.5 text-xs leading-relaxed">
        <ShieldAlert className="h-4 w-4 text-amber-700 shrink-0 mt-0.5" />
        <div>
          以下明文凭证由系统实时生成且不会写入任何日志或明文落库；弹窗关闭后将无法再次查看，请立即复制并通过安全通道交付商户。
        </div>
      </Alert>

      <div className="space-y-2.5">
        {items.map((item) => {
          const isCopied = copiedKey === item.label;
          return (
            <div
              key={item.label}
              className="rounded-xl border border-slate-200 bg-slate-50/80 px-3.5 py-2.5 flex items-center justify-between gap-3"
            >
              <div className="min-w-0">
                <div className="text-[11px] font-medium text-slate-500">{item.label}</div>
                <div
                  className={
                    item.mono === false
                      ? 'text-sm font-medium text-slate-900 mt-0.5 break-all'
                      : 'text-sm font-mono font-semibold text-slate-900 mt-0.5 break-all select-all'
                  }
                >
                  {item.value}
                </div>
              </div>
              <Button
                type="button"
                variant="secondary"
                size="sm"
                onClick={() => void handleCopy(item.label, item.value)}
                className="shrink-0"
              >
                {isCopied ? (
                  <>
                    <Check className="h-3.5 w-3.5 text-emerald-600" />
                    已复制
                  </>
                ) : (
                  <>
                    <Copy className="h-3.5 w-3.5" />
                    复制
                  </>
                )}
              </Button>
            </div>
          );
        })}
      </div>
    </Modal>
  );
}
