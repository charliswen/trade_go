import { useState, type FormEvent } from 'react';
import { Alert, Button, Card, Input, Label, PercentInput } from '@/components/ui';
import { adminApi, type GlobalCircuitConfig, type SaveGlobalCircuitConfigPayload } from '@/lib/api';
import { decimalToPercentInput, isValidPercentInput, percentInputToDecimal } from '@/lib/percent';

const MAX_SQL_INT = 2_147_483_647;
const FIELDS = [
  { key: 'window_minutes', label: '统计滑动时间窗口', unit: '分钟', min: 1, max: Math.floor(MAX_SQL_INT / 60) },
  { key: 'min_samples', label: '最小触发采样笔数', unit: '笔', min: 1, max: MAX_SQL_INT },
  { key: 'min_success_rate', label: '触发熔断成功率下限', unit: '%' },
  { key: 'max_consec_failures', label: '连续失败直接跳闸次数', unit: '笔', min: 0, max: MAX_SQL_INT },
  { key: 'timeout_threshold_ms', label: '单笔超时失败判定', unit: 'ms', min: 0, max: MAX_SQL_INT },
  { key: 'cooldown_seconds', label: '熔断冷却时长（转半开前）', unit: '秒', min: 1, max: MAX_SQL_INT },
  { key: 'half_open_probes', label: '半开探测放量笔数', unit: '笔', min: 1, max: MAX_SQL_INT },
  { key: 'recover_rate', label: '半开自动恢复成功率', unit: '%' },
] as const;
type ConfigField = (typeof FIELDS)[number]['key'];

export function GlobalCircuitConfigCard({ config, loading, onSave }: {
  config?: GlobalCircuitConfig;
  loading: boolean;
  onSave: (config: GlobalCircuitConfig) => Promise<void>;
}) {
  const [draft, setDraft] = useState<Partial<Record<ConfigField, string>>>({});
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const value = (key: ConfigField) => draft[key] ?? (
    key === 'min_success_rate' || key === 'recover_rate'
      ? decimalToPercentInput(config?.[key], true)
      : String(config?.[key] ?? '')
  );

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!config || saving) return;
    setError('');

    for (const field of FIELDS) {
      const input = value(field.key).trim();
      const numeric = Number(input);
      const valid = input && (field.unit === '%'
        ? isValidPercentInput(input, { min: 0, max: 100 })
        : Number.isInteger(numeric) && numeric >= field.min && numeric <= field.max);
      if (!valid) {
        setError(field.unit === '%'
          ? `「${field.label}」请输入 0–100 之间的百分比。`
          : `「${field.label}」请输入 ${field.min}–${field.max} 之间的整数。`);
        return;
      }
    }

    const payload: SaveGlobalCircuitConfigPayload = {
      window_minutes: Number(value('window_minutes')),
      min_samples: Number(value('min_samples')),
      min_success_rate: percentInputToDecimal(value('min_success_rate')),
      max_consec_failures: Number(value('max_consec_failures')),
      timeout_threshold_ms: Number(value('timeout_threshold_ms')),
      cooldown_seconds: Number(value('cooldown_seconds')),
      half_open_probes: Number(value('half_open_probes')),
      recover_rate: percentInputToDecimal(value('recover_rate')),
    };

    setSaving(true);
    try {
      const result = await adminApi.saveGlobalCircuitConfig(payload);
      setDraft({});
      await onSave(result.config);
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存全局熔断阈值失败');
    } finally {
      setSaving(false);
    }
  }

  return (
    <Card id="global-circuit-config" className="scroll-mt-apple-lg p-apple-lg">
      <form onSubmit={submit} className="space-y-apple-lg" aria-busy={loading || saving}>
        <div className="flex flex-wrap items-start justify-between gap-apple-sm">
          <div className="space-y-apple-xxs">
            <h2 tabIndex={-1} className="text-apple-body-strong text-apple-ink">
              全局默认熔断器阈值配置（自动跳闸与半开恢复）
            </h2>
            <p className="text-apple-caption text-apple-ink-muted-80">
              所有未单独覆写熔断阈值的通道与路由均沿用本配置（代收/代付共用）；百分比类阈值直接填写数值（如填 75 表示 75%）。
            </p>
          </div>
          <Button type="submit" disabled={!config || saving || loading}>
            {saving ? '保存中…' : '保存全局熔断阈值'}
          </Button>
        </div>

        {error && <Alert tone="red">{error}</Alert>}
        {!config && !loading && <Alert tone="amber">全局阈值加载失败，请刷新重试。</Alert>}

        <div className="grid grid-cols-1 gap-apple-md sm:grid-cols-2 lg:grid-cols-4">
          {FIELDS.map((field) => {
            const id = `global-circuit-${field.key}`;
            const change = (input: string) => setDraft((previous) => ({ ...previous, [field.key]: input }));
            return (
              <div key={field.key}>
                <Label htmlFor={id} required>{field.label}</Label>
                {field.unit === '%' ? (
                  <PercentInput id={id} type="number" inputMode="decimal" min={0} max={100}
                    step="any" required value={value(field.key)} disabled={!config || saving}
                    onChange={(event) => change(event.target.value)} />
                ) : (
                  <div className="relative">
                    <Input id={id} type="number" inputMode="numeric" min={field.min} max={field.max}
                      step={1} required value={value(field.key)} disabled={!config || saving}
                      className="pr-apple-xxl font-mono tabular-nums"
                      onChange={(event) => change(event.target.value)} />
                    <span className="pointer-events-none absolute inset-y-0 right-apple-sm flex items-center text-apple-fine-print text-apple-ink-muted-48">
                      {field.unit}
                    </span>
                  </div>
                )}
              </div>
            );
          })}
        </div>
        <p className="text-apple-fine-print text-apple-ink-muted-80">
          连败次数或单笔超时填 0 时关闭该项判定；半开恢复成功率填 0 或 100 时要求所有探测均成功。
        </p>
      </form>
    </Card>
  );
}
