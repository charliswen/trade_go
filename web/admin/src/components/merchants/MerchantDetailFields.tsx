import type { ReactNode } from "react";
import { Label } from "@/components/ui";

export function MerchantDetailSectionHeading({ title, description, actions }: {
  title: string;
  description: string;
  actions?: ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-apple-sm border-b border-apple-divider-soft pb-apple-sm">
      <div className="space-y-apple-xxs">
        <h2 className="text-apple-body font-semibold">{title}</h2>
        <p className="text-apple-fine-print leading-normal text-apple-ink-muted-80">{description}</p>
      </div>
      {actions}
    </div>
  );
}

export function MerchantDetailField({ id, label, required, children }: {
  id?: string;
  label: string;
  required?: boolean;
  children: ReactNode;
}) {
  return (
    <div className="min-w-0">
      {id ? <Label htmlFor={id} required={required}>{label}</Label> :
        <span className="mb-apple-xxs block text-apple-fine-print font-semibold text-apple-ink-muted-80">{label}</span>}
      {children}
    </div>
  );
}
