import type { ButtonHTMLAttributes, HTMLAttributes, InputHTMLAttributes, SelectHTMLAttributes, TextareaHTMLAttributes } from 'react';
import { cn } from '@/lib/cn';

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
        'inline-flex items-center justify-center gap-1.5 rounded-lg font-medium transition-colors cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed',
        size === 'sm' ? 'h-8 px-3 text-xs' : 'h-9 px-4 text-sm',
        variant === 'primary' && 'bg-indigo-600 text-white hover:bg-indigo-700 shadow-xs',
        variant === 'secondary' && 'bg-white text-slate-700 border border-slate-200 hover:bg-slate-50 shadow-2xs',
        variant === 'ghost' && 'text-slate-600 hover:bg-slate-100 hover:text-slate-900',
        variant === 'danger' && 'bg-rose-600 text-white hover:bg-rose-700 shadow-xs',
        className,
      )}
      {...props}
    />
  );
}

export function Card({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      className={cn('rounded-xl border border-slate-200/80 bg-white shadow-2xs', className)}
      {...props}
    />
  );
}

type BadgeTone = 'slate' | 'green' | 'amber' | 'red' | 'indigo';

export function Badge({
  tone = 'slate',
  className,
  ...props
}: HTMLAttributes<HTMLSpanElement> & { tone?: BadgeTone }) {
  return (
    <span
      className={cn(
        'inline-flex items-center rounded-md px-2 py-0.5 text-xs font-medium ring-1 ring-inset',
        tone === 'slate' && 'bg-slate-50 text-slate-600 ring-slate-200',
        tone === 'green' && 'bg-emerald-50 text-emerald-700 ring-emerald-200',
        tone === 'amber' && 'bg-amber-50 text-amber-700 ring-amber-200',
        tone === 'red' && 'bg-rose-50 text-rose-700 ring-rose-200',
        tone === 'indigo' && 'bg-indigo-50 text-indigo-700 ring-indigo-200',
        className,
      )}
      {...props}
    />
  );
}

export function Label({
  required,
  className,
  children,
  ...props
}: HTMLAttributes<HTMLLabelElement> & { required?: boolean }) {
  return (
    <label className={cn('block text-xs font-medium text-slate-700 mb-1', className)} {...props}>
      {children}
      {required && <span className="ml-0.5 text-rose-500">*</span>}
    </label>
  );
}

export function Input({ className, ...props }: InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      className={cn(
        'h-9 w-full rounded-lg border border-slate-200 bg-white px-3 text-sm text-slate-900 placeholder:text-slate-400 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-500/15 disabled:bg-slate-50 disabled:text-slate-500',
        className,
      )}
      {...props}
    />
  );
}

export function Textarea({ className, ...props }: TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return (
    <textarea
      className={cn(
        'w-full rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm text-slate-900 placeholder:text-slate-400 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-500/15 disabled:bg-slate-50',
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
        'h-9 w-full rounded-lg border border-slate-200 bg-white px-2.5 text-sm text-slate-900 focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-500/15 disabled:bg-slate-50',
        className,
      )}
      {...props}
    />
  );
}

export function Alert({
  tone = 'red',
  className,
  children,
}: {
  tone?: 'red' | 'green' | 'indigo' | 'amber';
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div
      className={cn(
        'rounded-lg border px-3.5 py-2.5 text-sm',
        tone === 'red' && 'border-rose-200 bg-rose-50 text-rose-800',
        tone === 'green' && 'border-emerald-200 bg-emerald-50 text-emerald-800',
        tone === 'indigo' && 'border-indigo-200 bg-indigo-50 text-indigo-800',
        tone === 'amber' && 'border-amber-200 bg-amber-50 text-amber-800',
        className,
      )}
    >
      {children}
    </div>
  );
}
