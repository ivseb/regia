// Barre orizzontali con il loro numero scritto: il confronto fra gruppi. Una riga si può premere quando porta a
// qualcosa (le voci da cui nasce il valore, l'elenco).
import type { CSSProperties, ReactNode } from "react";

export type BarRow = {
  key: string;
  label: string;
  value: number;
  text: string;
  /** Una riga piccola sotto il nome: da che cosa nasce il numero. */
  sub?: string;
  hint?: string;
  tone?: "danger";
  /** Il valore supera ciò che era stato approvato: si legge nel numero, la barra resta del suo colore. */
  over?: boolean;
};

export function BarRows({
  rows,
  picked,
  onPick,
  label,
  scale = 1,
  mark,
}: {
  rows: BarRow[];
  picked?: string;
  onPick?: (key: string) => void;
  label: string;
  /** Quanto vale almeno la barra piena: 100 per le percentuali, così il 2% non sembra tutto. */
  scale?: number;
  /** Un valore di riferimento, disegnato come una riga verticale che attraversa tutte le barre. */
  mark?: number;
}) {
  const max = Math.max(scale, ...rows.map((r) => r.value));
  // Il numero ha la stessa larghezza in ogni riga: barre di righe diverse si confrontano solo se partono e finiscono uguali.
  const width = { "--value": `${Math.max(4, ...rows.map((r) => r.text.length)) + 1}ch` } as CSSProperties;
  return (
    <ul className="m-0 flex min-w-0 list-none flex-col gap-0.5 p-0" aria-label={label} style={width}>
      {rows.map((r) => (
        <li key={r.key} className="min-w-0">
          <Row row={r} on={picked === r.key} onPick={onPick}>
            <span className="flex min-w-0 flex-col text-left leading-snug" title={r.label}>
              <span className="line-clamp-2 [overflow-wrap:anywhere]">{r.label}</span>
              {r.sub && <span className="text-[13px] font-normal text-muted">{r.sub}</span>}
            </span>
            <span className="relative h-4 min-w-0" aria-hidden="true">
              <span
                className={`block h-full rounded-r-[4px] ${r.tone === "danger" ? "bg-danger" : "bg-accent"}`}
                style={{ width: r.value > 0 ? `max(3px, ${(r.value / max) * 100}%)` : 0 }}
              />
              {mark !== undefined && (
                <span
                  className="absolute -inset-y-1.5 w-0.5 -translate-x-1/2 bg-fg"
                  style={{ left: `${(mark / max) * 100}%` }}
                />
              )}
            </span>
            <span className={`text-right whitespace-nowrap tabular ${r.over ? "font-semibold text-danger" : ""}`}>
              {r.text}
            </span>
          </Row>
        </li>
      ))}
    </ul>
  );
}

const GRID =
  "grid w-[calc(100%+1rem)] min-w-0 grid-cols-[minmax(0,min(40%,15rem))_minmax(0,1fr)_var(--value)] items-center gap-3 rounded-md px-2 py-2 text-[14px]";

function Row({
  row,
  on,
  onPick,
  children,
}: {
  row: BarRow;
  on: boolean;
  onPick?: (key: string) => void;
  children: ReactNode;
}) {
  if (!onPick)
    return (
      <div className={`${GRID} -mx-2`} title={row.hint}>
        {children}
      </div>
    );
  return (
    <button
      type="button"
      aria-pressed={on}
      title={row.hint}
      onClick={() => onPick(row.key)}
      className={`${GRID} -mx-2 cursor-pointer border-0 text-fg hover:bg-sel ${on ? "bg-sel font-semibold" : "bg-transparent"}`}
    >
      {children}
    </button>
  );
}
