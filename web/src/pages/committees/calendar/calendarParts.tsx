// Pezzi comuni al calendario degli organi: chi può cambiare una seduta, i testi del quando, l'anteprima di un
// cambiamento e la scelta tra una seduta e la sua serie.
import { useQueryClient } from "@tanstack/react-query";
import type { GovBody, MeetingStatus, MeetingSummary } from "../../../api";
import type { Scope } from "../../../api/bodyCalendarApi";
import type { SlotsMoveResult } from "../../../api/agendaApi";
import type { Key } from "../../../i18n/core";
import { fmtDate, fmtTime } from "../../../i18n/format";
import { useT } from "../../../i18n/react";
import { DEFAULT_MINUTES } from "./calendarModel";

export const MEETING_STATUS: Record<MeetingStatus, Key> = {
  planned: "work.governance.status.planned",
  convened: "work.governance.status.convened",
  held: "work.governance.status.held",
  minuted: "work.governance.status.minuted",
  cancelled: "work.governance.status.cancelled",
};

/** La seduta si sposta e si annulla: chi guarda gestisce il calendario dell'organo e la seduta non si è ancora tenuta. */
export const canChange = (m: MeetingSummary, bodies: GovBody[]) =>
  (m.status === "planned" || m.status === "convened") &&
  bodies.some((b) => b.id === m.body_id && b.can_schedule && !b.archived);

/** Una seduta senza titolo si chiama come il suo organo. */
export const sessionName = (m: MeetingSummary) => m.title.trim() || m.body;

/** Il nome dell'organo accanto al titolo, se il titolo non lo dice già («Seduta del Comitato rischi»). */
export const bodyBeside = (m: MeetingSummary) =>
  sessionName(m).toLowerCase().includes(m.body.toLowerCase()) ? "" : m.body;

const dayText = (iso: string) => fmtDate(iso, { weekday: "short", day: "numeric", month: "short", year: "numeric" });

/** «mar 5 gen 2027, 10:00–11:00». */
export function sessionWhen(at: string, minutes: number | null): string {
  const end = new Date(new Date(at).getTime() + (minutes ?? DEFAULT_MINUTES) * 60_000);
  return `${dayText(at)}, ${fmtTime(at)}–${fmtTime(end)}`;
}

/** Le letture da rifare dopo aver toccato una seduta. */
export function useCalendarRefresh() {
  const qc = useQueryClient();
  return () => {
    for (const key of ["meetings", "meeting", "bodies", "agenda", "todo"]) qc.invalidateQueries({ queryKey: [key] });
  };
}

export function Holidays({ dates }: { dates: { at: string; holiday?: string }[] }) {
  const t = useT();
  if (dates.length === 0) return null;
  return (
    <p className="m-0 font-semibold text-flag" role="alert" data-testid="calendario-feste">
      {t("bodies.cal.holidays", {
        count: dates.length,
        dates: dates.map((d) => dayText(d.at) + (d.holiday ? ` (${d.holiday})` : "")).join(", "),
      })}
    </p>
  );
}

/** Che cosa succede confermando: quante sedute, quali feste, chi viene avvisato. */
export function ChangeSummary({ result }: { result: SlotsMoveResult }) {
  const t = useT();
  const n = result.moves.length;
  return (
    <div className="flex flex-col gap-1 text-[12.5px]" data-testid="calendario-anteprima">
      <p className="m-0">
        {n > 1 && t("bodies.cal.changesMany", { count: n }) + " "}
        {result.bookings > 0 && t("bodies.sposta.bookings", { count: result.bookings }) + " "}
        {t("bodies.sposta.notified", { count: result.notified })}
      </p>
      <Holidays dates={result.moves.filter((m) => m.is_holiday).map((m) => ({ at: m.to, holiday: m.holiday }))} />
    </div>
  );
}

/** Solo questa o tutta la serie: si chiede soltanto per le sedute che si ripetono. */
export function ScopeChoice({ value, onChange }: { value: Scope; onChange: (s: Scope) => void }) {
  const t = useT();
  return (
    <fieldset className="m-0 flex flex-wrap gap-x-5 gap-y-1 border-0 p-0">
      <legend className="label pb-1">{t("bodies.cal.scope")}</legend>
      {(["one", "series"] as const).map((s) => (
        <label key={s} className="touch-44 flex items-center gap-2">
          <input type="radio" name="calendar-scope" checked={value === s} onChange={() => onChange(s)} />
          {t(s === "one" ? "bodies.cal.scopeOne" : "bodies.cal.scopeSeries")}
        </label>
      ))}
    </fieldset>
  );
}
