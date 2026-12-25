import type { HTMLAttributes, ReactNode } from "react";
import { fmtDate } from "../i18n/format";

// Griglia del mese generica (da tablet in su): una cella per giorno, con gli eventi che cadono quel giorno.
// Non sa nulla di sedute o di change: chi la usa passa gli eventi e, se serve, come si disegnano.
// Sotto il tablet non si vede: la pagina mostra un elenco (vedi md:hidden nelle pagine che la usano).

export type CalendarTone = "accent" | "ok" | "flag" | "danger" | "muted";

export type CalendarEvent = {
  id: string;
  /** Primo giorno, AAAA-MM-GG. */
  start: string;
  /** Ultimo giorno compreso, AAAA-MM-GG; se manca è un giorno solo. */
  end?: string;
  /** Testo breve dentro la cella. */
  label: string;
  /** Testo completo, per il suggerimento e per chi legge con lo schermo. */
  title?: string;
  tone?: CalendarTone;
  /** Fascia: tinge tutta la cella e mostra l'etichetta solo il primo giorno (blocchi, chiusure). */
  band?: boolean;
  /** Barrato (annullato, concluso). */
  struck?: boolean;
  /** Evento con un problema da guardare. */
  warn?: boolean;
  onSelect?: () => void;
};

const TONE_BORDER: Record<CalendarTone, string> = {
  accent: "border-accent",
  ok: "border-ok",
  flag: "border-flag",
  danger: "border-danger",
  muted: "border-muted",
};
const TONE_BAND: Record<CalendarTone, string> = {
  accent: "bg-sel/60",
  ok: "bg-ok/10",
  flag: "bg-flag/15",
  danger: "bg-danger/10",
  muted: "bg-hair/40",
};

const pad = (n: number) => String(n).padStart(2, "0");
export const ymd = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;

/** Il primo e l'ultimo giorno del mese, come AAAA-MM-GG. */
export function monthRange(month: Date): { from: string; to: string } {
  return {
    from: ymd(new Date(month.getFullYear(), month.getMonth(), 1)),
    to: ymd(new Date(month.getFullYear(), month.getMonth() + 1, 0)),
  };
}

function eventClass(e: CalendarEvent): string {
  return [
    "mt-1 block w-full min-w-0 truncate border-l-2 pl-1 text-left text-[11.5px]",
    TONE_BORDER[e.tone ?? "accent"],
    e.struck ? "text-muted line-through" : "text-fg",
  ].join(" ");
}

export function MonthCalendar({
  month,
  events,
  renderEvent,
  dayAction,
  dayProps,
}: {
  month: Date;
  events: CalendarEvent[];
  renderEvent?: (e: CalendarEvent, day: string) => ReactNode;
  dayAction?: (day: string) => ReactNode;
  /** Clic e trascinamento sulla cella del giorno, per i calendari che si modificano. */
  dayProps?: (day: string) => HTMLAttributes<HTMLDivElement>;
}) {
  // Vale qualsiasi giorno del mese; lunedì = 0.
  const first = (new Date(month.getFullYear(), month.getMonth(), 1).getDay() + 6) % 7;
  const days = new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate();
  const today = ymd(new Date());
  const cells: (number | null)[] = [...Array(first).fill(null), ...Array.from({ length: days }, (_, i) => i + 1)];
  while (cells.length % 7) cells.push(null);
  return (
    <div className="hidden grid-cols-7 border-t border-l border-hair md:grid">
      {Array.from({ length: 7 }, (_, i) => fmtDate(new Date(2024, 0, 1 + i), { weekday: "short" })).map((d) => (
        <span key={d} className="label border-r border-b border-hair px-2 py-1 text-muted">
          {d}
        </span>
      ))}
      {cells.map((d, i) => {
        const iso = d ? ymd(new Date(month.getFullYear(), month.getMonth(), d)) : "";
        const here = d ? events.filter((e) => iso >= e.start && iso <= (e.end ?? e.start)) : [];
        const band = here.find((e) => e.band);
        const { className = "", ...props } = d ? (dayProps?.(iso) ?? {}) : {};
        return (
          <div
            key={i}
            {...props}
            className={`${className} min-h-20 min-w-0 border-r border-b border-hair p-1.5 ${band ? TONE_BAND[band.tone ?? "flag"] : i % 7 >= 5 ? "bg-hair/25" : ""}`}
          >
            {d && (
              <span className="flex items-start justify-between gap-1">
                <span
                  className={`font-mono text-[11.5px] tabular ${iso === today ? "bg-accent px-1 font-semibold text-accent-fg" : "text-muted"}`}
                >
                  {d}
                </span>
                {dayAction?.(iso)}
              </span>
            )}
            {here.map((e) => {
              if (renderEvent) return <div key={e.id}>{renderEvent(e, iso)}</div>;
              // Una fascia mostra l'etichetta il primo giorno visibile (il primo del mese o l'inizio).
              if (e.band && iso !== e.start && d !== 1) return null;
              const cls = eventClass(e);
              const text = (
                <>
                  {e.warn && (
                    <span aria-hidden="true" className="mr-0.5 font-bold text-danger">
                      !
                    </span>
                  )}
                  {e.label}
                </>
              );
              return e.onSelect ? (
                <button
                  key={e.id}
                  type="button"
                  className={`${cls} cursor-pointer bg-transparent hover:underline`}
                  title={e.title ?? e.label}
                  onClick={e.onSelect}
                >
                  {text}
                </button>
              ) : (
                <span key={e.id} className={cls} title={e.title ?? e.label}>
                  {text}
                </span>
              );
            })}
          </div>
        );
      })}
    </div>
  );
}
