// Un fatto dell'applicazione si legge e si cambia nello stesso punto: la riga, il modulo di un campo solo e la durata.
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useMutation } from "@tanstack/react-query";
import { Select } from "../../../components/select";
import { ErrorNote, SectionTitle } from "../../../components/ui";
import { useT } from "../../../i18n/react";
import { splitMinutes, toMinutes, type DurationUnit } from "../../continuity/continuityModel";

export type Fact = {
  id: string;
  label: string;
  /** Ciò che si legge; null se nessuno l'ha indicato. */
  value: ReactNode | null;
  /** Il modulo per cambiarlo; assente per chi può solo leggere. */
  editor?: (close: () => void) => ReactNode;
};

/** Un gruppo di fatti. Chi può solo leggere non vede le voci vuote, e un gruppo senza voci non c'è. */
export function FactGroup({
  title,
  facts,
  open,
  onOpen,
  onClose,
  children,
}: {
  title: string;
  facts: Fact[];
  open: string;
  onOpen: (id: string) => void;
  onClose: (id: string) => void;
  children?: ReactNode;
}) {
  const t = useT();
  const shown = facts.filter((f) => f.value !== null || f.editor);
  if (shown.length === 0 && !children) return null;
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={title}>
      <SectionTitle>{title}</SectionTitle>
      <div className="flex flex-col">
        {shown.map((f) => (
          <div
            key={f.id}
            data-fact={f.id}
            className="grid scroll-mt-24 grid-cols-[minmax(6rem,36%)_minmax(0,1fr)_auto] items-baseline gap-x-3 border-b border-hair py-1.5"
          >
            <span className="text-muted">{f.label}</span>
            {open === f.id && f.editor ? (
              <div className="col-span-3 pt-1.5 pb-2">{f.editor(() => onClose(f.id))}</div>
            ) : (
              <>
                <span className="min-w-0 break-words">
                  {f.value ?? <span className="text-muted">{t("ea.application.unknown")}</span>}
                </span>
                {f.editor && (
                  <button
                    type="button"
                    className="text-[12px] text-accent underline"
                    aria-label={t("ea.application.editOf", { what: f.label })}
                    onClick={() => onOpen(f.id)}
                  >
                    {t("ea.application.edit")}
                  </button>
                )}
              </>
            )}
          </div>
        ))}
      </div>
      {children}
    </section>
  );
}

/** Il modulo di un fatto: il suo campo, la spiegazione, «Salva» e «Annulla». Il campo riceve subito il fuoco. */
export function FactForm<V>({
  label,
  initial,
  hint,
  valid = () => true,
  onSave,
  onClose,
  children,
}: {
  label: string;
  initial: V;
  hint?: string;
  valid?: (v: V) => boolean;
  onSave: (v: V) => Promise<unknown>;
  onClose: () => void;
  children: (v: V, set: (v: V) => void) => ReactNode;
}) {
  const t = useT();
  const [v, set] = useState(initial);
  const form = useRef<HTMLFormElement>(null);
  useEffect(() => form.current?.querySelector<HTMLElement>("input, select, button")?.focus(), []);
  const save = useMutation({ mutationFn: () => onSave(v), onSuccess: onClose });
  return (
    <form
      ref={form}
      className="flex min-w-0 flex-col gap-2"
      aria-label={t("ea.application.editOf", { what: label })}
      onSubmit={(e) => {
        e.preventDefault();
        if (valid(v)) save.mutate();
      }}
      onKeyDown={(e) => e.key === "Escape" && !e.defaultPrevented && onClose()}
    >
      {children(v, set)}
      {hint && <p className="m-0 text-[12.5px] text-muted">{hint}</p>}
      <span className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending || !valid(v)}>
          {t("application.save")}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {t("application.cancel")}
        </button>
      </span>
      <ErrorNote error={save.error} />
    </form>
  );
}

/** Una durata in minuti, ore o giorni; vuota toglie il valore. */
export function DurationForm({
  label,
  minutes,
  hint,
  onSave,
  onClose,
}: {
  label: string;
  minutes: number | null;
  hint: string;
  onSave: (minutes: number | null) => Promise<unknown>;
  onClose: () => void;
}) {
  const t = useT();
  const bad = (v: string) => v.trim() !== "" && toMinutes(v, "min") == null;
  return (
    <FactForm
      label={label}
      initial={splitMinutes(minutes)}
      hint={`${hint} ${t("application.durationEmpty")}`}
      valid={(v) => !bad(v.value)}
      onSave={(v) => onSave(toMinutes(v.value, v.unit))}
      onClose={onClose}
    >
      {(v, set) => (
        <div className="flex flex-wrap items-center gap-2">
          <input
            className="field w-24 tabular"
            inputMode="decimal"
            aria-label={label}
            aria-invalid={bad(v.value) || undefined}
            value={v.value}
            onChange={(e) => set({ ...v, value: e.target.value })}
          />
          <Select
            className="field w-28"
            aria-label={label}
            value={v.unit}
            onChange={(e) => set({ ...v, unit: e.target.value as DurationUnit })}
          >
            {(["min", "h", "d"] as const).map((u) => (
              <option key={u} value={u}>
                {t(`application.unit.${u}`)}
              </option>
            ))}
          </Select>
          {bad(v.value) && <span className="text-[12.5px] text-danger">{t("application.badDuration")}</span>}
        </div>
      )}
    </FactForm>
  );
}
