import type { ReactNode } from "react";
import { EntitySelect } from "../../components/select";
import { useT } from "../../i18n/react";

export function Row({ label, help, children }: { label: string; help?: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-1 gap-1 border-b border-hair py-2.5 sm:grid-cols-[180px_minmax(0,1fr)] sm:items-center sm:gap-4">
      <span className="flex flex-col">
        <span className="label">{label}</span>
        {help && <span className="text-[12px] text-muted">{help}</span>}
      </span>
      <div className="min-w-0">{children}</div>
    </div>
  );
}

export function Entity({
  kind,
  label,
  id,
  name,
  canEdit,
  busy,
  onPick,
}: {
  kind: "team" | "application" | "supplier" | "member";
  label: string;
  id: string | null;
  name: string | null;
  canEdit: boolean;
  busy: boolean;
  onPick: (v: string) => void;
}) {
  const t = useT();
  if (!canEdit) return <span>{name ?? t("projects.voci.none")}</span>;
  return (
    <EntitySelect
      kind={kind}
      className="field w-full sm:w-72"
      aria-label={label}
      noneLabel={t("projects.voci.none")}
      disabled={busy}
      hints={id && name ? { [id]: name } : undefined}
      value={id ?? ""}
      onChange={onPick}
    />
  );
}

/** Numero che si salva uscendo dal campo (o con Invio); vuoto = null. */
export function NumField({
  label,
  value,
  disabled,
  onSave,
}: {
  label: string;
  value: number | null;
  disabled: boolean;
  onSave: (n: number | null) => void;
}) {
  const commit = (input: HTMLInputElement) => {
    const text = input.value;
    const n = text.trim() === "" ? null : Number(text.replace(",", "."));
    if (n != null && (!Number.isFinite(n) || n < 0)) {
      input.value = value == null ? "" : String(value);
      return;
    }
    if (n !== value) onSave(n);
  };
  return (
    <input
      type="number"
      inputMode="decimal"
      min={0}
      step="any"
      className="field tabular w-28"
      aria-label={label}
      disabled={disabled}
      key={value}
      defaultValue={value ?? ""}
      onBlur={(e) => commit(e.currentTarget)}
      onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()}
    />
  );
}
