import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ButtonHTMLAttributes,
  type HTMLAttributes,
  type InputHTMLAttributes,
  type LabelHTMLAttributes,
  type ReactNode,
  type SelectHTMLAttributes,
  type TextareaHTMLAttributes,
} from 'react';
import { createPortal } from 'react-dom';
import { Check, ChevronDown, ChevronLeft, ChevronRight, Search, X } from 'lucide-react';
import { COUNTRY_OPTIONS, formatCountryLabel } from '@/config/countries';
import { cn } from '@/lib/cn';
import { FORM_DIRTY_EVENT, isTrackableControl, markElementFormDirty } from '@/lib/unsavedGuard';

type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'danger';
type ButtonSize = 'sm' | 'md';

export function Button({
  variant = 'primary',
  size = 'md',
  className,
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: ButtonVariant;
  size?: ButtonSize;
}) {
  return (
    <button
      className={cn(
        'inline-flex items-center justify-center gap-1.5 rounded-apple-pill transition-all duration-150 cursor-pointer active:scale-95 disabled:opacity-45 disabled:cursor-not-allowed disabled:active:scale-100 whitespace-nowrap focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-apple-primary-focus',
        size === 'sm' ? 'h-8 px-3.5 text-xs font-semibold' : 'h-9 px-5 text-sm font-normal',
        variant === 'primary' && 'bg-apple-primary text-apple-on-primary hover:bg-apple-primary-focus',
        variant === 'secondary' &&
          'bg-apple-surface-pearl text-apple-ink-muted-80 border border-apple-hairline hover:bg-apple-canvas hover:text-apple-ink',
        variant === 'ghost' && 'text-apple-ink-muted-80 hover:bg-apple-canvas-parchment hover:text-apple-ink',
        variant === 'danger' && 'bg-[#d70015] text-white hover:bg-[#b80012]',
        className,
      )}
      {...props}
    />
  );
}

export function Card({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn(
        'rounded-apple-lg border border-apple-hairline bg-apple-canvas',
        className,
      )}
      {...props}
    />
  );
}

export type BadgeTone = 'slate' | 'green' | 'amber' | 'red' | 'indigo' | 'cyan';

const BADGE_STYLES: Record<BadgeTone, string> = {
  slate: 'bg-apple-canvas-parchment text-apple-ink-muted-80 ring-apple-hairline',
  green: 'bg-emerald-50 text-emerald-700 ring-emerald-200/90',
  amber: 'bg-amber-50 text-amber-800 ring-amber-200/90',
  red: 'bg-rose-50 text-rose-700 ring-rose-200/90',
  indigo: 'bg-apple-ink/6 text-apple-ink ring-apple-ink/15',
  cyan: 'bg-apple-primary/8 text-apple-primary ring-apple-primary/20',
};

const DOT_STYLES: Record<BadgeTone, string> = {
  slate: 'bg-apple-ink-muted-48',
  green: 'bg-emerald-600',
  amber: 'bg-amber-600',
  red: 'bg-rose-600',
  indigo: 'bg-apple-ink',
  cyan: 'bg-apple-primary',
};

export function Badge({
  tone = 'slate',
  dot = false,
  className,
  children,
  ...props
}: HTMLAttributes<HTMLSpanElement> & { tone?: BadgeTone; dot?: boolean }) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 rounded-apple-pill px-2.5 py-0.5 text-xs font-medium ring-1 ring-inset whitespace-nowrap',
        BADGE_STYLES[tone],
        className,
      )}
      {...props}
    >
      {dot && <span className={cn('h-1.5 w-1.5 rounded-full shrink-0', DOT_STYLES[tone])} />}
      {children}
    </span>
  );
}

export function Label({
  required,
  className,
  children,
  ...props
}: LabelHTMLAttributes<HTMLLabelElement> & { required?: boolean }) {
  return (
    <label className={cn('block text-xs font-semibold text-apple-ink-muted-80 mb-1.5', className)} {...props}>
      {children}
      {required && <span className="ml-0.5 text-rose-600">*</span>}
    </label>
  );
}

export function Input({ className, ...props }: InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      className={cn(
        'h-10 w-full rounded-apple-md border border-apple-hairline bg-apple-canvas px-3.5 text-sm text-apple-ink placeholder:text-apple-ink-muted-48 focus:border-apple-primary-focus focus:outline-none focus:ring-2 focus:ring-apple-primary-focus/18 disabled:bg-apple-canvas-parchment disabled:text-apple-ink-muted-48 disabled:cursor-not-allowed transition-colors',
        className,
      )}
      {...props}
    />
  );
}

export function PercentInput({ className, ...props }: InputHTMLAttributes<HTMLInputElement>) {
  return (
    <div className="relative">
      <Input className={cn('pr-8 font-mono tabular-nums', className)} {...props} />
      <span className="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs font-medium text-apple-ink-muted-48">
        %
      </span>
    </div>
  );
}

export function Textarea({ className, ...props }: TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return (
    <textarea
      className={cn(
        'w-full rounded-apple-md border border-apple-hairline bg-apple-canvas px-3.5 py-2.5 text-sm text-apple-ink placeholder:text-apple-ink-muted-48 focus:border-apple-primary-focus focus:outline-none focus:ring-2 focus:ring-apple-primary-focus/18 disabled:bg-apple-canvas-parchment disabled:text-apple-ink-muted-48 transition-colors',
        className,
      )}
      {...props}
    />
  );
}

export function Select({ className, ...props }: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <select
      className={cn(
        'h-10 w-full rounded-apple-md border border-apple-hairline bg-apple-canvas px-3 text-sm text-apple-ink focus:border-apple-primary-focus focus:outline-none focus:ring-2 focus:ring-apple-primary-focus/18 disabled:bg-apple-canvas-parchment disabled:text-apple-ink-muted-48 transition-colors',
        className,
      )}
      {...props}
    />
  );
}

export function CountrySelect({
  id,
  value,
  onChange,
  emptyLabel,
  allowedCodes,
  extraCodes,
  disabled,
  required,
  className,
}: {
  id?: string;
  value: string;
  onChange: (code: string) => void;
  emptyLabel?: string;
  allowedCodes?: readonly string[];
  extraCodes?: readonly (string | undefined | null)[];
  disabled?: boolean;
  required?: boolean;
  className?: string;
}) {
  const normalizedValue = value.trim().toUpperCase();

  const options = useMemo(() => {
    const map = new Map<string, string>();
    if (allowedCodes !== undefined) {
      for (const raw of allowedCodes) {
        const code = raw.trim().toUpperCase();
        if (code && !map.has(code)) {
          map.set(code, formatCountryLabel(code));
        }
      }
    } else {
      for (const item of COUNTRY_OPTIONS) {
        map.set(item.code, item.label);
      }
      if (extraCodes) {
        for (const raw of extraCodes) {
          const code = raw?.trim().toUpperCase();
          if (code && !map.has(code)) {
            map.set(code, formatCountryLabel(code));
          }
        }
      }
    }
    if (normalizedValue && !map.has(normalizedValue)) {
      map.set(normalizedValue, formatCountryLabel(normalizedValue));
    }
    return Array.from(map.entries()).map(([code, label]) => ({ code, label }));
  }, [allowedCodes, extraCodes, normalizedValue]);

  return (
    <Select
      id={id}
      value={normalizedValue}
      onChange={(e) => onChange(e.target.value)}
      disabled={disabled}
      required={required}
      className={className}
    >
      {emptyLabel !== undefined && <option value="">{emptyLabel}</option>}
      {options.map((opt) => (
        <option key={opt.code} value={opt.code}>
          {opt.label}
        </option>
      ))}
    </Select>
  );
}

export interface CurrencyOption {
  code: string;
  name?: string;
  symbol?: string;
}

export function CurrencyMultiSelect({
  value,
  onChange,
  options,
  placeholder = '请选择支持币种',
  disabled = false,
  minSelected = 0,
  label = '支持币种',
  className,
}: {
  value: readonly string[];
  onChange: (codes: string[]) => void;
  options: readonly CurrencyOption[];
  placeholder?: string;
  disabled?: boolean;
  minSelected?: number;
  label?: string;
  className?: string;
}) {
  const [open, setOpen] = useState(false);
  const [keyword, setKeyword] = useState('');
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const handleMouseDown = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpen(false);
        setKeyword('');
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setOpen(false);
        setKeyword('');
      }
    };
    document.addEventListener('mousedown', handleMouseDown);
    window.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('mousedown', handleMouseDown);
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [open]);

  const selectedCodes = useMemo(() => {
    const seen = new Set<string>();
    const list: string[] = [];
    for (const raw of value) {
      const code = raw.trim().toUpperCase();
      if (code && !seen.has(code)) {
        seen.add(code);
        list.push(code);
      }
    }
    return list;
  }, [value]);

  const selectedSet = useMemo(() => new Set(selectedCodes), [selectedCodes]);

  const mergedOptions = useMemo(() => {
    const map = new Map<string, CurrencyOption>();
    for (const item of options) {
      const code = item.code.trim().toUpperCase();
      if (code && !map.has(code)) {
        map.set(code, { code, name: item.name, symbol: item.symbol });
      }
    }
    for (const code of selectedCodes) {
      if (!map.has(code)) {
        map.set(code, { code });
      }
    }
    return Array.from(map.values());
  }, [options, selectedCodes]);

  const filteredOptions = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    if (!q) return mergedOptions;
    return mergedOptions.filter(
      (opt) =>
        opt.code.toLowerCase().includes(q) ||
        (opt.name && opt.name.toLowerCase().includes(q)) ||
        (opt.symbol && opt.symbol.toLowerCase().includes(q)),
    );
  }, [mergedOptions, keyword]);

  const toggleOpen = () => {
    if (disabled) return;
    setOpen((prev) => {
      const next = !prev;
      if (!next) setKeyword('');
      return next;
    });
  };

  const toggleCode = (code: string) => {
    if (disabled || (selectedSet.has(code) && selectedCodes.length <= minSelected)) return;
    markElementFormDirty(containerRef.current);
    if (selectedSet.has(code)) {
      onChange(selectedCodes.filter((c) => c !== code));
    } else {
      onChange([...selectedCodes, code]);
    }
  };

  const removeCode = (code: string) => {
    if (disabled || selectedCodes.length <= minSelected) return;
    markElementFormDirty(containerRef.current);
    onChange(selectedCodes.filter((c) => c !== code));
  };

  const handleSelectAll = () => {
    if (disabled) return;
    markElementFormDirty(containerRef.current);
    onChange(mergedOptions.map((opt) => opt.code));
  };

  const handleClear = () => {
    if (disabled || minSelected > 0) return;
    markElementFormDirty(containerRef.current);
    onChange([]);
  };

  return (
    <div ref={containerRef} className={cn('relative', className)}>
      <div
        role="button"
        tabIndex={disabled ? -1 : 0}
        aria-expanded={open}
        aria-label={label}
        aria-disabled={disabled}
        onClick={toggleOpen}
        onKeyDown={(e) => {
          if (e.target !== e.currentTarget) return;
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            toggleOpen();
          }
        }}
        className={cn(
          'min-h-10 w-full rounded-apple-md border border-apple-hairline bg-apple-canvas px-3 py-1.5 text-sm text-apple-ink flex items-center justify-between gap-2 cursor-pointer transition-colors',
          'focus:border-apple-primary-focus focus:outline-none focus:ring-2 focus:ring-apple-primary-focus/18',
          disabled && 'bg-apple-canvas-parchment text-apple-ink-muted-48 cursor-not-allowed',
        )}
      >
        <div className="flex flex-wrap items-center gap-1 min-w-0 flex-1">
          {selectedCodes.length === 0 ? (
            <span className="text-apple-ink-muted-48">{placeholder}</span>
          ) : (
            selectedCodes.map((code) => (
              <span
                key={code}
                className="inline-flex items-center gap-1 rounded-apple-xs bg-apple-canvas-parchment border border-apple-hairline px-1.5 py-0.5 text-xs font-mono font-medium text-apple-ink"
              >
                {code}
                {!disabled && selectedCodes.length > minSelected && (
                  <button
                    type="button"
                    aria-label={`移除 ${code}`}
                    onClick={(e) => {
                      e.stopPropagation();
                      removeCode(code);
                    }}
                    className="text-apple-ink-muted-48 hover:text-apple-ink cursor-pointer"
                  >
                    <X className="h-3 w-3" />
                  </button>
                )}
              </span>
            ))
          )}
        </div>
        <ChevronDown
          className={cn(
            'h-4 w-4 text-apple-ink-muted-48 shrink-0 transition-transform',
            open && 'rotate-180',
          )}
        />
      </div>

      {open && !disabled && (
        <div className="absolute left-0 right-0 z-30 mt-apple-xxs rounded-apple-lg border border-apple-hairline bg-apple-canvas overflow-hidden">
          <div className="p-2 border-b border-apple-divider-soft space-y-1.5">
            <div className="relative">
              <Search className="h-3.5 w-3.5 text-apple-ink-muted-48 absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
              <input
                type="text"
                aria-label="搜索币种编码或名称"
                data-dirty-ignore="true"
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
                placeholder="搜索币种编码或名称..."
                className="h-8 w-full rounded-apple-pill border border-apple-hairline bg-apple-canvas-parchment pl-8 pr-2.5 text-xs text-apple-ink placeholder:text-apple-ink-muted-48 focus:border-apple-primary-focus focus:bg-apple-canvas focus:outline-none"
              />
            </div>
            <div className="flex items-center justify-between px-1 text-[11px] text-apple-ink-muted-48">
              <span>已选 {selectedCodes.length} 项</span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={handleSelectAll}
                  className="text-apple-primary hover:text-apple-primary-focus font-medium cursor-pointer"
                >
                  全选
                </button>
                {minSelected === 0 && <button
                  type="button"
                  onClick={handleClear}
                  className="text-apple-ink-muted-48 hover:text-apple-ink cursor-pointer"
                >
                  清空
                </button>}
              </div>
            </div>
          </div>

          <div className="max-h-56 overflow-y-auto p-1">
            {filteredOptions.length === 0 ? (
              <div className="py-4 text-center text-xs text-apple-ink-muted-48">无匹配币种</div>
            ) : (
              filteredOptions.map((opt) => {
                const checked = selectedSet.has(opt.code);
                return (
                  <button
                    key={opt.code}
                    type="button"
                    aria-pressed={checked}
                    disabled={checked && selectedCodes.length <= minSelected}
                    onClick={() => toggleCode(opt.code)}
                    className={cn(
                      'w-full flex items-center justify-between gap-2 rounded-apple-sm px-2.5 py-1.5 text-xs text-left transition-colors cursor-pointer',
                      checked
                        ? 'bg-apple-primary/8 text-apple-primary'
                        : 'text-apple-ink-muted-80 hover:bg-apple-canvas-parchment',
                    )}
                  >
                    <div className="flex items-center gap-2 min-w-0">
                      <span
                        className={cn(
                          'h-4 w-4 rounded border flex items-center justify-center shrink-0',
                          checked
                            ? 'bg-apple-primary border-apple-primary text-apple-on-primary'
                            : 'border-apple-hairline bg-apple-canvas',
                        )}
                      >
                        {checked && <Check className="h-3 w-3" />}
                      </span>
                      <span className="font-mono font-semibold">{opt.code}</span>
                      {opt.name && <span className="truncate text-apple-ink-muted-48">{opt.name}</span>}
                    </div>
                    {opt.symbol && (
                      <span className="font-mono text-[11px] text-apple-ink-muted-48 shrink-0">
                        {opt.symbol}
                      </span>
                    )}
                  </button>
                );
              })
            )}
          </div>
        </div>
      )}
    </div>
  );
}

export function CountryMultiSelect({
  value,
  onChange,
  allowedCodes,
  placeholder = '默认不限制（全球）',
  disabled = false,
  className,
}: {
  value: readonly string[];
  onChange: (codes: string[]) => void;
  allowedCodes?: readonly string[];
  placeholder?: string;
  disabled?: boolean;
  className?: string;
}) {
  const [open, setOpen] = useState(false);
  const [keyword, setKeyword] = useState('');
  const containerRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const handleMouseDown = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpen(false);
        setKeyword('');
      }
    };
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setOpen(false);
        setKeyword('');
      }
    };
    document.addEventListener('mousedown', handleMouseDown);
    window.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('mousedown', handleMouseDown);
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [open]);

  const selectedCodes = useMemo(() => {
    const seen = new Set<string>();
    const list: string[] = [];
    for (const raw of value) {
      const code = raw.trim().toUpperCase();
      if (code && code !== '*' && !seen.has(code)) {
        seen.add(code);
        list.push(code);
      }
    }
    return list;
  }, [value]);

  const selectedSet = useMemo(() => new Set(selectedCodes), [selectedCodes]);

  const mergedOptions = useMemo(() => {
    const labelByCode = new Map<string, string>();
    for (const item of COUNTRY_OPTIONS) {
      if (!labelByCode.has(item.code)) {
        labelByCode.set(item.code, item.label);
      }
    }

    const cleanAllowed: string[] = [];
    let hasWildcard = false;
    if (allowedCodes && allowedCodes.length > 0) {
      const seenAllowed = new Set<string>();
      for (const raw of allowedCodes) {
        const code = raw.trim().toUpperCase();
        if (!code) continue;
        if (code === '*') {
          hasWildcard = true;
          break;
        }
        if (!seenAllowed.has(code)) {
          seenAllowed.add(code);
          cleanAllowed.push(code);
        }
      }
    }

    const map = new Map<string, string>();
    if (cleanAllowed.length > 0 && !hasWildcard) {
      for (const code of cleanAllowed) {
        map.set(code, labelByCode.get(code) ?? formatCountryLabel(code));
      }
      for (const code of selectedCodes) {
        if (!map.has(code)) {
          const base = labelByCode.get(code) ?? formatCountryLabel(code);
          map.set(code, `${base}（当前适配器未声明）`);
        }
      }
    } else {
      for (const item of COUNTRY_OPTIONS) {
        if (!map.has(item.code)) {
          map.set(item.code, item.label);
        }
      }
      for (const code of selectedCodes) {
        if (!map.has(code)) {
          map.set(code, formatCountryLabel(code));
        }
      }
    }
    return Array.from(map.entries()).map(([code, label]) => ({ code, label }));
  }, [allowedCodes, selectedCodes]);

  const filteredOptions = useMemo(() => {
    const q = keyword.trim().toLowerCase();
    if (!q) return mergedOptions;
    return mergedOptions.filter(
      (opt) => opt.code.toLowerCase().includes(q) || opt.label.toLowerCase().includes(q),
    );
  }, [mergedOptions, keyword]);

  const toggleOpen = () => {
    if (disabled) return;
    setOpen((prev) => {
      const next = !prev;
      if (!next) setKeyword('');
      return next;
    });
  };

  const toggleCode = (code: string) => {
    if (disabled) return;
    markElementFormDirty(containerRef.current);
    if (selectedSet.has(code)) {
      onChange(selectedCodes.filter((c) => c !== code));
    } else {
      onChange([...selectedCodes, code]);
    }
  };

  const removeCode = (code: string) => {
    if (disabled) return;
    markElementFormDirty(containerRef.current);
    onChange(selectedCodes.filter((c) => c !== code));
  };

  const handleSelectAll = () => {
    if (disabled) return;
    markElementFormDirty(containerRef.current);
    onChange(mergedOptions.map((opt) => opt.code));
  };

  const handleClear = () => {
    if (disabled) return;
    markElementFormDirty(containerRef.current);
    onChange([]);
  };

  return (
    <div ref={containerRef} className={cn('relative', className)}>
      <div
        role="button"
        tabIndex={disabled ? -1 : 0}
        aria-expanded={open}
        aria-disabled={disabled}
        onClick={toggleOpen}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            toggleOpen();
          }
        }}
        className={cn(
          'min-h-10 w-full rounded-apple-md border border-apple-hairline bg-apple-canvas px-3 py-1.5 text-sm text-apple-ink flex items-center justify-between gap-2 cursor-pointer transition-colors',
          'focus:border-apple-primary-focus focus:outline-none focus:ring-2 focus:ring-apple-primary-focus/18',
          disabled && 'bg-apple-canvas-parchment text-apple-ink-muted-48 cursor-not-allowed',
        )}
      >
        <div className="flex flex-wrap items-center gap-1 min-w-0 flex-1">
          {selectedCodes.length === 0 ? (
            <span className="text-apple-ink-muted-48">{placeholder}</span>
          ) : (
            selectedCodes.map((code) => (
              <span
                key={code}
                className="inline-flex items-center gap-1 rounded-apple-xs bg-apple-canvas-parchment border border-apple-hairline px-1.5 py-0.5 text-xs font-mono font-medium text-apple-ink"
              >
                {code}
                {!disabled && (
                  <button
                    type="button"
                    aria-label={`移除 ${code}`}
                    onClick={(e) => {
                      e.stopPropagation();
                      removeCode(code);
                    }}
                    className="text-apple-ink-muted-48 hover:text-apple-ink cursor-pointer"
                  >
                    <X className="h-3 w-3" />
                  </button>
                )}
              </span>
            ))
          )}
        </div>
        <ChevronDown
          className={cn(
            'h-4 w-4 text-apple-ink-muted-48 shrink-0 transition-transform',
            open && 'rotate-180',
          )}
        />
      </div>

      {open && !disabled && (
        <div className="absolute left-0 right-0 z-30 mt-1 rounded-apple-lg border border-apple-hairline bg-apple-canvas shadow-[0_12px_32px_rgba(0,0,0,0.08)] overflow-hidden">
          <div className="p-2 border-b border-apple-divider-soft space-y-1.5">
            <div className="relative">
              <Search className="h-3.5 w-3.5 text-apple-ink-muted-48 absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
              <input
                type="text"
                data-dirty-ignore="true"
                value={keyword}
                onChange={(e) => setKeyword(e.target.value)}
                placeholder="搜索国家代码或中文名称..."
                className="h-8 w-full rounded-apple-pill border border-apple-hairline bg-apple-canvas-parchment pl-8 pr-2.5 text-xs text-apple-ink placeholder:text-apple-ink-muted-48 focus:border-apple-primary-focus focus:bg-apple-canvas focus:outline-none"
              />
            </div>
            <div className="flex items-center justify-between px-1 text-[11px] text-apple-ink-muted-48">
              <span>{selectedCodes.length === 0 ? '未选择（默认不限制）' : `已选 ${selectedCodes.length} 个国家`}</span>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={handleSelectAll}
                  className="text-apple-primary hover:text-apple-primary-focus font-medium cursor-pointer"
                >
                  全选
                </button>
                <button
                  type="button"
                  onClick={handleClear}
                  className="text-apple-ink-muted-48 hover:text-apple-ink cursor-pointer"
                >
                  清空（不限）
                </button>
              </div>
            </div>
          </div>

          <div className="max-h-56 overflow-y-auto p-1">
            {filteredOptions.length === 0 ? (
              <div className="py-4 text-center text-xs text-apple-ink-muted-48">无匹配国家</div>
            ) : (
              filteredOptions.map((opt) => {
                const checked = selectedSet.has(opt.code);
                return (
                  <button
                    key={opt.code}
                    type="button"
                    onClick={() => toggleCode(opt.code)}
                    className={cn(
                      'w-full flex items-center justify-between gap-2 rounded-apple-sm px-2.5 py-1.5 text-xs text-left transition-colors cursor-pointer',
                      checked
                        ? 'bg-apple-primary/8 text-apple-primary'
                        : 'text-apple-ink-muted-80 hover:bg-apple-canvas-parchment',
                    )}
                  >
                    <div className="flex items-center gap-2 min-w-0">
                      <span
                        className={cn(
                          'h-4 w-4 rounded border flex items-center justify-center shrink-0',
                          checked
                            ? 'bg-apple-primary border-apple-primary text-apple-on-primary'
                            : 'border-apple-hairline bg-apple-canvas',
                        )}
                      >
                        {checked && <Check className="h-3 w-3" />}
                      </span>
                      <span className="truncate font-medium">{opt.label}</span>
                    </div>
                  </button>
                );
              })
            )}
          </div>
        </div>
      )}
    </div>
  );
}

export function Alert({
  tone = 'red',
  className,
  children,
}: {
  tone?: 'red' | 'green' | 'indigo' | 'amber' | 'cyan';
  className?: string;
  children: ReactNode;
}) {
  return (
    <div
      role="alert"
      className={cn(
        'rounded-apple-lg border px-4 py-3 text-sm',
        tone === 'red' && 'border-rose-200 bg-rose-50 text-rose-800',
        tone === 'green' && 'border-emerald-200 bg-emerald-50 text-emerald-800',
        tone === 'indigo' && 'border-apple-hairline bg-apple-canvas-parchment text-apple-ink',
        tone === 'amber' && 'border-amber-200 bg-amber-50 text-amber-800',
        tone === 'cyan' && 'border-apple-primary/25 bg-apple-primary/6 text-apple-primary',
        className,
      )}
    >
      {children}
    </div>
  );
}

export function PageHeader({
  eyebrow,
  title,
  subtitle,
  actions,
  className,
}: {
  eyebrow?: ReactNode;
  title: ReactNode;
  subtitle?: ReactNode;
  actions?: ReactNode;
  className?: string;
}) {
  return (
    <div className={cn('flex flex-wrap items-start justify-between gap-4', className)}>
      <div className="min-w-0 space-y-1">
        {eyebrow && <div className="flex items-center gap-2">{eyebrow}</div>}
        <h1 className="text-xl sm:text-2xl font-semibold tracking-[-0.024em] text-apple-ink">{title}</h1>
        {subtitle && <p className="text-sm text-apple-ink-muted-48">{subtitle}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2 shrink-0">{actions}</div>}
    </div>
  );
}

export function StatCard({
  label,
  value,
  icon,
  badge,
  footer,
  className,
}: {
  label: string;
  value: ReactNode;
  icon?: ReactNode;
  badge?: ReactNode;
  footer?: ReactNode;
  className?: string;
}) {
  return (
    <Card className={cn('p-apple-lg flex flex-col justify-between gap-3', className)}>
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-semibold text-apple-ink-muted-48">{label}</span>
        <div className="flex items-center gap-2">
          {badge}
          {icon && (
            <span className="h-8 w-8 rounded-apple-md border border-apple-divider-soft bg-apple-canvas-parchment flex items-center justify-center text-apple-ink">
              {icon}
            </span>
          )}
        </div>
      </div>
      <div className="text-2xl font-semibold tracking-tight text-apple-ink font-mono tabular-nums">{value}</div>
      {footer && <div className="pt-2.5 border-t border-apple-divider-soft text-xs">{footer}</div>}
    </Card>
  );
}

export function UnsavedConfirmDialog({
  open,
  title = '放弃未保存的内容？',
  description = '当前表单有未保存的填写内容，关闭后已填信息将丢失。',
  confirmLabel = '放弃并关闭',
  cancelLabel = '继续编辑',
  onCancel,
  onConfirm,
}: {
  open: boolean;
  title?: string;
  description?: string;
  confirmLabel?: string;
  cancelLabel?: string;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        onCancel();
      }
    };
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [open, onCancel]);

  if (!open) return null;

  return createPortal(
    <div className="fixed inset-0 z-[60] flex items-center justify-center p-4 bg-apple-surface-black/30 backdrop-blur-sm">
      <div
        role="alertdialog"
        aria-modal="true"
        className="w-full max-w-sm rounded-apple-lg border border-apple-hairline bg-apple-canvas shadow-[0_20px_50px_rgba(0,0,0,0.14)] overflow-hidden"
      >
        <div className="px-5 py-4 space-y-2">
          <h3 className="text-base font-semibold text-apple-ink">{title}</h3>
          <p className="text-xs text-apple-ink-muted-80 leading-relaxed">{description}</p>
        </div>
        <div className="px-5 py-3.5 border-t border-apple-divider-soft bg-apple-surface-pearl flex items-center justify-end gap-2">
          <Button type="button" variant="secondary" size="sm" onClick={onCancel}>
            {cancelLabel}
          </Button>
          <Button type="button" variant="danger" size="sm" onClick={onConfirm}>
            {confirmLabel}
          </Button>
        </div>
      </div>
    </div>,
    document.body,
  );
}

const DRAWER_SIZES = {
  md: 'max-w-[min(560px,92vw)]',
  lg: 'max-w-[min(820px,94vw)]',
  xl: 'max-w-[min(1080px,95vw)]',
} as const;

export function Drawer({
  open,
  onClose,
  title,
  subtitle,
  badge,
  footer,
  size = 'md',
  children,
}: {
  open: boolean;
  onClose: () => void;
  title: ReactNode;
  subtitle?: ReactNode;
  badge?: ReactNode;
  footer?: ReactNode;
  size?: keyof typeof DRAWER_SIZES;
  children: ReactNode;
}) {
  const backdropMouseDownRef = useRef(false);
  const dirtyRef = useRef(false);
  const panelRef = useRef<HTMLDivElement>(null);
  const [confirmCloseOpen, setConfirmCloseOpen] = useState(false);

  useEffect(() => {
    dirtyRef.current = false;
    setConfirmCloseOpen(false);
    backdropMouseDownRef.current = false;
  }, [open]);

  useEffect(() => {
    if (!open || !panelRef.current) return;
    const panelEl = panelRef.current;
    const handleCustomDirty = (e: Event) => {
      const target = e.target as HTMLElement | null;
      if (target && !target.closest('[data-dirty-ignore="true"]') && target.closest('form')) {
        dirtyRef.current = true;
      }
    };
    panelEl.addEventListener(FORM_DIRTY_EVENT, handleCustomDirty);
    return () => panelEl.removeEventListener(FORM_DIRTY_EVENT, handleCustomDirty);
  }, [open]);

  const requestClose = useCallback(() => {
    if (dirtyRef.current) {
      setConfirmCloseOpen(true);
      return;
    }
    onClose();
  }, [onClose]);

  useEffect(() => {
    if (!open || confirmCloseOpen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') requestClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, confirmCloseOpen, requestClose]);

  if (!open) return null;

  return (
    <>
      {createPortal(
        <div
          className="fixed inset-0 z-50 flex justify-end bg-apple-surface-black/30 backdrop-blur-sm"
          onMouseDown={(e) => {
            backdropMouseDownRef.current = e.target === e.currentTarget;
          }}
          onClick={(e) => {
            const startedOnBackdrop = backdropMouseDownRef.current;
            backdropMouseDownRef.current = false;
            if (startedOnBackdrop && e.target === e.currentTarget) requestClose();
          }}
        >
          <div
            ref={panelRef}
            role="dialog"
            aria-modal="true"
            onInputCapture={(e) => {
              if (isTrackableControl(e.target)) dirtyRef.current = true;
            }}
            onChangeCapture={(e) => {
              if (isTrackableControl(e.target)) dirtyRef.current = true;
            }}
            onSubmitCapture={() => {
              dirtyRef.current = false;
            }}
            onResetCapture={() => {
              dirtyRef.current = false;
            }}
            className={cn(
              'w-full h-full border-l border-apple-hairline bg-apple-canvas shadow-[0_20px_50px_rgba(0,0,0,0.12)] flex flex-col',
              DRAWER_SIZES[size],
            )}
          >
            <div className="px-5 py-4 border-b border-apple-divider-soft bg-apple-canvas/85 backdrop-blur-xl flex items-start justify-between gap-3">
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <h3 className="text-base font-semibold text-apple-ink truncate">{title}</h3>
                  {badge}
                </div>
                {subtitle && <p className="text-xs text-apple-ink-muted-48 mt-0.5 truncate">{subtitle}</p>}
              </div>
              <button
                type="button"
                onClick={requestClose}
                aria-label="关闭抽屉"
                className="p-1.5 rounded-apple-full bg-apple-canvas-parchment text-apple-ink-muted-80 hover:bg-apple-surface-chip-translucent/70 hover:text-apple-ink active:scale-95 cursor-pointer transition-all"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="flex-1 overflow-y-auto p-6 space-y-4">{children}</div>

            {footer && (
              <div className="px-5 py-4 border-t border-apple-divider-soft bg-apple-surface-pearl flex items-center justify-end gap-2">
                {footer}
              </div>
            )}
          </div>
        </div>,
        document.body,
      )}
      <UnsavedConfirmDialog
        open={confirmCloseOpen}
        onCancel={() => setConfirmCloseOpen(false)}
        onConfirm={() => {
          dirtyRef.current = false;
          setConfirmCloseOpen(false);
          onClose();
        }}
      />
    </>
  );
}

const MODAL_SIZES = {
  sm: 'max-w-[min(560px,92vw)]',
  md: 'max-w-[min(760px,92vw)]',
  lg: 'max-w-[min(980px,94vw)]',
  xl: 'max-w-[min(1140px,95vw)]',
} as const;

export function Modal({
  open,
  onClose,
  title,
  subtitle,
  badge,
  footer,
  size = 'md',
  closeOnBackdrop = true,
  children,
}: {
  open: boolean;
  onClose: () => void;
  title: ReactNode;
  subtitle?: ReactNode;
  badge?: ReactNode;
  footer?: ReactNode;
  size?: keyof typeof MODAL_SIZES;
  closeOnBackdrop?: boolean;
  children: ReactNode;
}) {
  const backdropMouseDownRef = useRef(false);
  const dirtyRef = useRef(false);
  const panelRef = useRef<HTMLDivElement>(null);
  const [confirmCloseOpen, setConfirmCloseOpen] = useState(false);

  useEffect(() => {
    dirtyRef.current = false;
    setConfirmCloseOpen(false);
    backdropMouseDownRef.current = false;
  }, [open]);

  useEffect(() => {
    if (!open || !panelRef.current) return;
    const panelEl = panelRef.current;
    const handleCustomDirty = (e: Event) => {
      const target = e.target as HTMLElement | null;
      if (target && !target.closest('[data-dirty-ignore="true"]') && target.closest('form')) {
        dirtyRef.current = true;
      }
    };
    panelEl.addEventListener(FORM_DIRTY_EVENT, handleCustomDirty);
    return () => panelEl.removeEventListener(FORM_DIRTY_EVENT, handleCustomDirty);
  }, [open]);

  const requestClose = useCallback(() => {
    if (dirtyRef.current) {
      setConfirmCloseOpen(true);
      return;
    }
    onClose();
  }, [onClose]);

  useEffect(() => {
    if (!open || !closeOnBackdrop || confirmCloseOpen) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') requestClose();
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [open, closeOnBackdrop, confirmCloseOpen, requestClose]);

  if (!open) return null;

  return (
    <>
      {createPortal(
        <div
          className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-apple-surface-black/30 backdrop-blur-sm"
          onMouseDown={(e) => {
            backdropMouseDownRef.current = e.target === e.currentTarget;
          }}
          onClick={(e) => {
            const startedOnBackdrop = backdropMouseDownRef.current;
            backdropMouseDownRef.current = false;
            if (startedOnBackdrop && closeOnBackdrop && e.target === e.currentTarget) {
              requestClose();
            }
          }}
        >
          <div
            ref={panelRef}
            role="dialog"
            aria-modal="true"
            onInputCapture={(e) => {
              if (isTrackableControl(e.target)) dirtyRef.current = true;
            }}
            onChangeCapture={(e) => {
              if (isTrackableControl(e.target)) dirtyRef.current = true;
            }}
            onSubmitCapture={() => {
              dirtyRef.current = false;
            }}
            onResetCapture={() => {
              dirtyRef.current = false;
            }}
            className={cn(
              'w-full rounded-apple-lg border border-apple-hairline bg-apple-canvas shadow-[0_20px_50px_rgba(0,0,0,0.14)] overflow-hidden flex flex-col max-h-[92vh]',
              MODAL_SIZES[size],
            )}
          >
            <div className="px-5 py-4 border-b border-apple-divider-soft bg-apple-canvas/85 backdrop-blur-xl flex items-start justify-between gap-3 shrink-0">
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <h3 className="text-base font-semibold text-apple-ink truncate">{title}</h3>
                  {badge}
                </div>
                {subtitle && <p className="text-xs text-apple-ink-muted-48 mt-0.5">{subtitle}</p>}
              </div>
              {closeOnBackdrop && (
                <button
                  type="button"
                  onClick={requestClose}
                  aria-label="关闭弹窗"
                  className="p-1.5 rounded-apple-full bg-apple-canvas-parchment text-apple-ink-muted-80 hover:bg-apple-surface-chip-translucent/70 hover:text-apple-ink active:scale-95 cursor-pointer transition-all"
                >
                  <X className="h-4 w-4" />
                </button>
              )}
            </div>

            <div className="flex-1 overflow-y-auto p-6 space-y-4">{children}</div>

            {footer && (
              <div className="px-5 py-3.5 border-t border-apple-divider-soft bg-apple-surface-pearl flex items-center justify-end gap-2 shrink-0">
                {footer}
              </div>
            )}
          </div>
        </div>,
        document.body,
      )}
      <UnsavedConfirmDialog
        open={confirmCloseOpen}
        onCancel={() => setConfirmCloseOpen(false)}
        onConfirm={() => {
          dirtyRef.current = false;
          setConfirmCloseOpen(false);
          onClose();
        }}
      />
    </>
  );
}

export const DEFAULT_PAGE_SIZE_OPTIONS = [10, 20, 50, 100] as const;

export function PaginationBar({
  total,
  page,
  pageSize,
  loading = false,
  unit = '条记录',
  pageSizeOptions = DEFAULT_PAGE_SIZE_OPTIONS,
  onPageChange,
  onPageSizeChange,
  className,
}: {
  total: number;
  page: number;
  pageSize: number;
  loading?: boolean;
  unit?: string;
  pageSizeOptions?: readonly number[];
  onPageChange: (nextPage: number) => void;
  onPageSizeChange: (nextPageSize: number) => void;
  className?: string;
}) {
  const safePageSize = Math.max(1, pageSize);
  const totalPages = Math.max(1, Math.ceil(total / safePageSize));
  const safePage = Math.min(Math.max(1, page), totalPages);

  return (
    <div
      className={cn(
        'px-4 py-3 border-t border-apple-divider-soft bg-apple-surface-pearl flex flex-wrap items-center justify-between gap-3 text-xs text-apple-ink-muted-80',
        className,
      )}
    >
      <div className="flex flex-wrap items-center gap-2">
        <span>
          共 <strong className="font-mono text-slate-900">{total}</strong> {unit}
        </span>
        <span className="text-slate-300">|</span>
        <span>每页</span>
        <Select
          value={safePageSize}
          disabled={loading}
          onChange={(e) => onPageSizeChange(Number(e.target.value))}
          className="h-7 w-22 text-xs"
        >
          {pageSizeOptions.map((opt) => (
            <option key={opt} value={opt}>
              {opt} 条
            </option>
          ))}
        </Select>
      </div>

      <div className="flex items-center gap-2">
        <Button
          type="button"
          variant="secondary"
          size="sm"
          disabled={safePage <= 1 || loading}
          onClick={() => onPageChange(Math.max(1, safePage - 1))}
        >
          <ChevronLeft className="h-3.5 w-3.5" />
          上一页
        </Button>
        <span className="font-mono px-1.5 text-slate-700">
          第 {safePage} / {totalPages} 页
        </span>
        <Button
          type="button"
          variant="secondary"
          size="sm"
          disabled={safePage >= totalPages || loading}
          onClick={() => onPageChange(Math.min(totalPages, safePage + 1))}
        >
          下一页
          <ChevronRight className="h-3.5 w-3.5" />
        </Button>
      </div>
    </div>
  );
}

export function useClientPagination<T>(items: readonly T[], initialPageSize = 20) {
  const [page, setPage] = useState(1);
  const [pageSize, setPageSizeState] = useState(initialPageSize);

  const total = items.length;
  const totalPages = Math.max(1, Math.ceil(total / Math.max(1, pageSize)));
  const safePage = Math.min(Math.max(1, page), totalPages);

  const pageItems = useMemo(() => {
    const start = (safePage - 1) * pageSize;
    return items.slice(start, start + pageSize);
  }, [items, safePage, pageSize]);

  const setPageSize = useCallback((nextSize: number) => {
    setPageSizeState(nextSize);
    setPage(1);
  }, []);

  const resetPage = useCallback(() => {
    setPage(1);
  }, []);

  return {
    page: safePage,
    pageSize,
    total,
    totalPages,
    pageItems,
    setPage,
    setPageSize,
    resetPage,
  };
}
