// Pezzi comuni alle schede del pannello: una riga con etichetta e valore, il valore che si apre per
// essere cambiato e le scelte che compaiono sotto.
import { useId, type ReactNode } from "react";

export function TextButton({
  children,
  onClick,
  open,
  strong,
  label,
}: {
  children: ReactNode;
  onClick: () => void;
  open?: boolean;
  strong?: boolean;
  label?: string;
}) {
  return (
    <button
      type="button"
      className={`inline-flex min-h-11 min-w-0 items-center py-1.5 text-left font-semibold text-accent hover:underline ${strong ? "text-[15px]" : ""}`}
      onClick={onClick}
      aria-expanded={open}
      aria-label={label}
    >
      {children}
    </button>
  );
}

/** Un valore che si può cambiare: sottolineato, si clicca e sotto compaiono le scelte. */
export function Value({
  children,
  open,
  onClick,
  readOnly,
  small,
}: {
  children: ReactNode;
  open?: boolean;
  onClick: () => void;
  readOnly?: boolean;
  /** Una precisazione del valore che sta sopra. */
  small?: boolean;
}) {
  const size = small ? "text-[13px]" : "text-[15px]";
  if (readOnly)
    return (
      <span className={`inline-flex min-h-11 items-center py-1.5 ${size} ${small ? "-mt-3" : ""}`}>{children}</span>
    );
  return (
    <button
      type="button"
      className={`min-h-11 min-w-0 [overflow-wrap:anywhere] py-1.5 text-left ${size} ${small ? "-mt-3" : ""} text-fg underline decoration-accent decoration-2 underline-offset-[5px]`}
      aria-expanded={open}
      onClick={onClick}
    >
      {children}
    </button>
  );
}

export function Line({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-wrap gap-x-4 border-t border-hair py-1.5">
      <span className="w-full pt-2.5 text-[13px] text-muted sm:w-[190px]">{label}</span>
      <div className="min-w-0 flex-[1_1_280px]">{children}</div>
    </div>
  );
}

export type Option = { id: string; name: string; note?: string; on: boolean; pick: () => void };

export function Options({
  ask,
  options,
  many,
  stacked,
  children,
}: {
  ask: string;
  options: Option[];
  many?: boolean;
  /** Una scelta per riga: quando ognuna ha una spiegazione da leggere. */
  stacked?: boolean;
  children?: ReactNode;
}) {
  const group = useId();
  return (
    <fieldset className="m-0 mt-1 mb-2 min-w-0 border-0 bg-side p-3">
      <legend className="float-left w-full p-0 font-semibold">{ask}</legend>
      <div
        className={`clear-both grid gap-x-5 ${stacked ? "grid-cols-1" : "grid-cols-[repeat(auto-fill,minmax(min(100%,220px),1fr))]"}`}
      >
        {options.map((o) => (
          <label key={o.id} className="flex min-h-11 cursor-pointer items-center gap-2.5">
            <input
              type={many ? "checkbox" : "radio"}
              name={many ? undefined : group}
              className="size-4 flex-none accent-[var(--accent)]"
              checked={o.on}
              onChange={o.pick}
            />
            <span className="min-w-0 [overflow-wrap:anywhere]">
              {o.name}
              {o.note && <span className="text-[12.5px] text-muted"> {o.note}</span>}
            </span>
          </label>
        ))}
      </div>
      {children}
    </fieldset>
  );
}
