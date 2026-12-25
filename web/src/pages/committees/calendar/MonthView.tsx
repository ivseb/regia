// Il mese: un clic su un giorno crea una seduta, trascinarne una su un altro giorno la sposta alla stessa ora.
import { useState } from "react";
import type { GovBody, MeetingSummary } from "../../../api";
import { MonthCalendar } from "../../../components/MonthCalendar";
import { fmtDate, fmtTime } from "../../../i18n/format";
import { useT } from "../../../i18n/react";
import { MEETING_STATUS, canChange, sessionName } from "./calendarParts";
import { dateOf, instant, startMinutes, ymd } from "./calendarModel";

export type CalendarHandlers = {
  /** Assente se chi guarda non gestisce nessun calendario. */
  onCreate?: (day: string, minutes?: number) => void;
  onOpen: (m: MeetingSummary) => void;
  onMove: (m: MeetingSummary, start: string, minutes?: number) => void;
};

export function MonthView({
  month,
  sessions,
  bodies,
  onCreate,
  onOpen,
  onMove,
}: CalendarHandlers & { month: Date; sessions: MeetingSummary[]; bodies: GovBody[] }) {
  const t = useT();
  const [dragged, setDragged] = useState<MeetingSummary | null>(null);
  const [over, setOver] = useState("");
  const byId = new Map(sessions.map((m) => [m.id, m]));
  return (
    <MonthCalendar
      month={month}
      events={sessions.map((m) => ({ id: m.id, start: ymd(new Date(m.scheduled_at)), label: sessionName(m) }))}
      renderEvent={(e) => {
        const m = byId.get(e.id)!;
        const mine = canChange(m, bodies);
        return (
          <button
            type="button"
            draggable={mine}
            data-testid="calendario-seduta"
            className={`mt-1 block w-full min-w-0 truncate border-l-2 bg-transparent pl-1 text-left text-[11.5px] hover:underline ${
              mine ? "cursor-grab border-accent text-fg" : "cursor-pointer border-muted"
            }`}
            title={`${sessionName(m)} · ${m.body} · ${t(MEETING_STATUS[m.status])}`}
            onClick={(ev) => {
              ev.stopPropagation();
              onOpen(m);
            }}
            onDragStart={(ev) => {
              ev.dataTransfer.setData("text/plain", m.id);
              ev.dataTransfer.effectAllowed = "move";
              setDragged(m);
            }}
            onDragEnd={() => (setDragged(null), setOver(""))}
          >
            <span className="font-mono tabular">{fmtTime(m.scheduled_at)}</span> {m.body}
          </button>
        );
      }}
      dayAction={
        onCreate &&
        ((day) => (
          <button
            type="button"
            className="cursor-pointer border-0 bg-transparent px-1 text-[13px] leading-none text-accent opacity-0 group-hover:opacity-100 focus-visible:opacity-100"
            aria-label={t("bodies.cal.newOn", { date: fmtDate(dateOf(day), { day: "numeric", month: "long" }) })}
            onClick={(ev) => {
              ev.stopPropagation();
              onCreate(day);
            }}
          >
            +
          </button>
        ))
      }
      dayProps={(day) => ({
        className: `group ${onCreate ? "cursor-pointer hover:bg-sel/40" : ""} ${over === day ? "outline-2 -outline-offset-2 outline-accent" : ""}`,
        onClick: onCreate && (() => onCreate(day)),
        onDragOver: (ev) => {
          if (!dragged) return;
          ev.preventDefault();
          setOver(day);
        },
        onDrop: (ev) => {
          ev.preventDefault();
          setOver("");
          if (dragged && ymd(new Date(dragged.scheduled_at)) !== day)
            onMove(dragged, instant(day, startMinutes(dragged.scheduled_at)));
        },
      })}
    />
  );
}
