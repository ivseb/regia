import type { useT } from "../../i18n/react";
import { fmtDate, loc } from "../../i18n/format";

/**
 * Da quanto qualcosa aspetta: «2 minuti», «3 ore», «5 giorni» (per «In attesa da …», non «… fa»).
 * Sotto il minuto null; oltre un mese la data (waitingText).
 */
export function waitingFor(iso: string): string | null {
  const s = (Date.now() - new Date(iso).getTime()) / 1000;
  if (!(s >= 60)) return null;
  const [unit, n] = s < 3600 ? ["minute", s / 60] : s < 86400 ? ["hour", s / 3600] : ["day", s / 86400];
  return new Intl.NumberFormat(loc(), { style: "unit", unit, unitDisplay: "long", maximumFractionDigits: 0 }).format(
    Math.floor(n),
  );
}

/** «In attesa da 2 minuti», «In attesa da poco», «In attesa dal 3 ottobre». */
export function waitingText(t: ReturnType<typeof useT>, iso: string): string {
  if ((Date.now() - new Date(iso).getTime()) / 86400000 > 30) return t("todo.s.waitingSince", { date: fmtDate(iso) });
  const d = waitingFor(iso);
  return d ? t("todo.s.waiting", { ago: d }) : t("todo.s.waitingNow");
}
