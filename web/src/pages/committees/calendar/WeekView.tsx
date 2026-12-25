// La settimana: sedute alte quanto durano. Un clic nel vuoto ne crea una a quell'ora, trascinare la sposta, tirare il
// bordo in basso ne cambia la durata, a passi di un quarto d'ora. Da tastiera si apre la seduta e si modifica lì; con
// il dito non si trascina, perché lo stesso gesto fa scorrere la pagina.
import { useRef, useState, type MouseEvent, type PointerEvent as ReactPointerEvent } from "react";
import type { GovBody, MeetingSummary } from "../../../api";
import { fmtDate } from "../../../i18n/format";
import { useT } from "../../../i18n/react";
import type { CalendarHandlers } from "./MonthView";
import { MEETING_STATUS, canChange, sessionName } from "./calendarParts";
import {
  MAX_MINUTES,
  addDays,
  hhmm,
  instant,
  mondayOf,
  placeDay,
  snap,
  startMinutes,
  weekHours,
  ymd,
  type Placed,
} from "./calendarModel";

const HOUR = 48; // px
const STEP = 15; // minuti
type Drag = { id: string; day: number; start: number; minutes: number };

export function WeekView({
  day,
  sessions,
  bodies,
  onCreate,
  onOpen,
  onMove,
}: CalendarHandlers & { day: Date; sessions: MeetingSummary[]; bodies: GovBody[] }) {
  const t = useT();
  const grid = useRef<HTMLDivElement>(null);
  const moved = useRef(false);
  const [drag, setDrag] = useState<Drag | null>(null);
  const days = Array.from({ length: 7 }, (_, i) => addDays(mondayOf(day), i));
  const [from, to] = weekHours(sessions);
  const hours = Array.from({ length: to - from }, (_, i) => from + i);
  const today = ymd(new Date());

  const begin = (e: ReactPointerEvent, p: Placed<MeetingSummary>, dayIndex: number, resize: boolean) => {
    if (e.button !== 0 || e.pointerType === "touch" || !canChange(p.session, bodies)) return;
    e.preventDefault();
    e.stopPropagation();
    moved.current = false;
    const width = (grid.current?.getBoundingClientRect().width ?? 700) / 7;
    const [x, y] = [e.clientX, e.clientY];
    let last: Drag | null = null;
    const move = (ev: PointerEvent) => {
      const [dx, dy] = [ev.clientX - x, ev.clientY - y];
      if (!moved.current && Math.hypot(dx, dy) < 5) return;
      moved.current = true;
      const by = snap((dy / HOUR) * 60, STEP);
      last = resize
        ? { id: p.session.id, day: dayIndex, start: p.start, minutes: clamp(p.minutes + by, STEP, MAX_MINUTES) }
        : {
            id: p.session.id,
            day: clamp(dayIndex + Math.round(dx / width), 0, 6),
            start: clamp(snap(p.start + by, STEP), from * 60, to * 60 - STEP),
            minutes: p.minutes,
          };
      setDrag(last);
    };
    const end = (ev: Event) => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", end);
      window.removeEventListener("pointercancel", end);
      setDrag(null);
      if (!last || ev.type === "pointercancel") return;
      const changed = last.day !== dayIndex || last.start !== p.start || last.minutes !== p.minutes;
      if (changed) onMove(p.session, instant(ymd(days[last.day]), last.start), resize ? last.minutes : undefined);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", end);
    window.addEventListener("pointercancel", end);
  };

  // Il clic nel vuoto è una scorciatoia: da tastiera si usa il «+» accanto al giorno.
  const createAt = (e: MouseEvent<HTMLDivElement>, d: Date) => {
    if (e.target !== e.currentTarget || moved.current) {
      moved.current = false;
      return;
    }
    const y = e.clientY - e.currentTarget.getBoundingClientRect().top;
    onCreate?.(ymd(d), from * 60 + Math.floor(((y / HOUR) * 60) / 30) * 30);
  };

  return (
    <div className="hidden border-t border-l border-hair md:block" data-testid="calendario-settimana">
      <div className="flex">
        <span className="w-12 shrink-0 border-r border-b border-hair" />
        {days.map((d) => (
          <span
            key={ymd(d)}
            className="flex min-w-0 flex-1 items-center justify-between gap-1 border-r border-b border-hair px-2 py-1"
          >
            <span
              className={`label truncate ${ymd(d) === today ? "bg-accent px-1 font-semibold text-accent-fg" : "text-muted"}`}
            >
              {fmtDate(d, { weekday: "short", day: "numeric" })}
            </span>
            {onCreate && (
              <button
                type="button"
                className="cursor-pointer border-0 bg-transparent px-1 text-[14px] leading-none text-accent"
                aria-label={t("bodies.cal.newOn", { date: fmtDate(d, { day: "numeric", month: "long" }) })}
                onClick={() => onCreate(ymd(d))}
              >
                +
              </button>
            )}
          </span>
        ))}
      </div>
      <div className="flex border-b border-hair">
        <div className="w-12 shrink-0 border-r border-hair" aria-hidden="true">
          {hours.map((h) => (
            <span
              key={h}
              className="block pt-0.5 pr-1 text-right font-mono text-[11px] text-muted tabular"
              style={{ height: HOUR }}
            >
              {hhmm(h * 60)}
            </span>
          ))}
        </div>
        <div ref={grid} className="grid min-w-0 flex-1 grid-cols-7">
          {days.map((d, i) => {
            const here = placeDay(sessions.filter((m) => ymd(new Date(m.scheduled_at)) === ymd(d)));
            const ghost = drag?.day === i ? drag : null;
            return (
              <div
                key={ymd(d)}
                className={`relative min-w-0 border-r border-hair ${i >= 5 ? "bg-hair/25" : ""} ${onCreate ? "cursor-pointer" : ""}`}
                style={{ height: hours.length * HOUR }}
                data-day={ymd(d)}
                onClick={(e) => createAt(e, d)}
              >
                {hours.slice(1).map((h, k) => (
                  <span
                    key={h}
                    aria-hidden="true"
                    className="pointer-events-none absolute inset-x-0 border-t border-hair"
                    style={{ top: (k + 1) * HOUR }}
                  />
                ))}
                {here.map((p) => (
                  <Session
                    key={p.session.id}
                    p={p}
                    from={from}
                    editable={canChange(p.session, bodies)}
                    faded={drag?.id === p.session.id}
                    onOpen={() => {
                      if (!moved.current) onOpen(p.session);
                      moved.current = false;
                    }}
                    onGrab={(e, resize) => begin(e, p, i, resize)}
                  />
                ))}
                {ghost && (
                  <span
                    className="pointer-events-none absolute inset-x-0.5 z-10 border-2 border-accent bg-sel px-1 font-mono text-[11px] tabular"
                    style={boxOf(ghost.start, ghost.minutes, from)}
                  >
                    {hhmm(ghost.start)}–{hhmm(ghost.start + ghost.minutes)}
                  </span>
                )}
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

const clamp = (n: number, min: number, max: number) => Math.min(max, Math.max(min, n));
const boxOf = (start: number, minutes: number, from: number) => ({
  top: ((start - from * 60) / 60) * HOUR,
  height: Math.max(20, (minutes / 60) * HOUR - 1),
});

function Session({
  p,
  from,
  editable,
  faded,
  onOpen,
  onGrab,
}: {
  p: Placed<MeetingSummary>;
  from: number;
  editable: boolean;
  faded: boolean;
  onOpen: () => void;
  onGrab: (e: ReactPointerEvent, resize: boolean) => void;
}) {
  const t = useT();
  const m = p.session;
  const range = `${hhmm(startMinutes(m.scheduled_at))}–${hhmm(p.start + p.minutes)}`;
  return (
    <button
      type="button"
      data-testid="calendario-seduta"
      className={`absolute flex flex-col justify-start overflow-hidden border border-l-4 bg-bg px-1 py-0.5 text-left text-[11.5px] leading-tight ${
        editable ? "cursor-grab border-hair border-l-accent" : "cursor-pointer border-hair border-l-muted"
      } ${faded ? "opacity-40" : ""} text-fg`}
      style={{
        ...boxOf(p.start, p.minutes, from),
        left: `calc(${(p.lane / p.lanes) * 100}% + 2px)`,
        width: `calc(${100 / p.lanes}% - 4px)`,
      }}
      title={`${range} · ${sessionName(m)} · ${m.body} · ${t(MEETING_STATUS[m.status])}`}
      onClick={onOpen}
      onPointerDown={(e) => onGrab(e, false)}
    >
      <span className="w-full shrink-0 truncate font-semibold">{m.body}</span>
      <span className="w-full shrink-0 truncate font-mono tabular">{range}</span>
      {m.location && p.minutes >= 60 && <span className="w-full shrink-0 truncate text-muted">{m.location}</span>}
      {editable && (
        <span
          aria-hidden="true"
          data-testid="calendario-durata"
          className="absolute inset-x-0 bottom-0 h-1.5 cursor-ns-resize"
          onPointerDown={(e) => onGrab(e, true)}
        />
      )}
    </button>
  );
}
