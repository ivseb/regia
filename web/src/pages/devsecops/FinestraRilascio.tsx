// La finestra di un rilascio (L26): «giovedì 10 dicembre, 20:00–23:00», dal change quando c'è, altrimenti dal
// piano. Server: devsecops/rilasci_finestra.go.
import { tr } from "../../i18n/core";
import { fmtDate, fmtDateTime, fmtTime } from "../../i18n/format";

export type Finestra = { start: string; end: string | null; source: "change" | "plan" };

const sameDay = (a: Date, b: Date) =>
  a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();

/** «giovedì 10 dicembre, 20:00–23:00»; su due giorni «dal 10/12 20:00 al 11/12 02:00». */
export function finestraTesto(f: Finestra): string {
  const s = new Date(f.start);
  const e = f.end ? new Date(f.end) : null;
  const giorno = fmtDate(s, { weekday: "long", day: "numeric", month: "long" });
  if (!e) return tr("rilasci.finestra.dalle", { giorno, ora: fmtTime(s) });
  if (sameDay(s, e)) return tr("rilasci.finestra.stesso_giorno", { giorno, da: fmtTime(s), a: fmtTime(e) });
  const breve: Intl.DateTimeFormatOptions = { day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit" };
  return tr("rilasci.finestra.piu_giorni", { da: fmtDateTime(s, breve), a: fmtDateTime(e, breve) });
}

/** La finestra con, se viene dal change, la nota. Senza finestra non scrive niente (chi chiama decide che cosa dire). */
export function FinestraRilascio({
  f,
  change,
  className = "",
}: {
  f: Finestra | null | undefined;
  change?: string | null;
  className?: string;
}) {
  if (!f) return null;
  return (
    <span className={className} data-testid="finestra-orario">
      {finestraTesto(f)}
      {f.source === "change" && change && (
        <span className="text-muted"> {tr("rilasci.finestra.dal_change", { change })}</span>
      )}
    </span>
  );
}

/** Un istante ISO nel formato di <input type="datetime-local"> (ora locale). */
export function toLocal(iso?: string | null): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}

export const localToIso = (local: string): string | undefined => (local ? new Date(local).toISOString() : undefined);
