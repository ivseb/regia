// Il calendario delle sedute (pages/committees/Governance.tsx): mese, settimana o elenco, di tutti gli organi, dei
// propri o di uno solo. Chi siede in un organo ci lavora sopra; gli altri lo leggono.
import { useCallback, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { portfolioApi, type GovBody, type MeetingSummary } from "../../../api";
import { Select } from "../../../components/select";
import { Dialog } from "../../../components/work-ui";
import { ErrorNote, SectionTitle } from "../../../components/ui";
import { fmtDate } from "../../../i18n/format";
import { useT } from "../../../i18n/react";
import { useMe } from "../../../shell";
import { CalendarFeed } from "./CalendarFeed";
import { MoveSession } from "./EditSession";
import { MonthView } from "./MonthView";
import { NewSession } from "./NewSession";
import { SessionList } from "./SessionList";
import { SessionPanel } from "./SessionPanel";
import { WeekView } from "./WeekView";
import { sessionName } from "./calendarParts";
import { addDays, dateOf, mondayOf, periodOf, shift, ymd, type View } from "./calendarModel";

type Opened =
  | { kind: "new"; day: string; minutes?: number }
  | { kind: "session"; m: MeetingSummary }
  | { kind: "move"; m: MeetingSummary; start: string; minutes?: number }
  | { kind: "feed" };

const sits = (b: GovBody, me?: string) =>
  !!me && (b.chair_id === me || b.secretary_id === me || b.effective.some((e) => e.member_id === me));

export function BodyCalendar({ bodies }: { bodies: GovBody[] }) {
  const t = useT();
  const me = useMe().data?.active_tenant?.member_id;
  const active = bodies.filter((b) => !b.archived);
  const mine = active.filter((b) => sits(b, me));
  const schedulable = active.filter((b) => b.can_schedule);
  // Sul telefono la griglia non si legge: si parte dall'elenco.
  const [view, setView] = useState<View>(() => (window.matchMedia("(min-width: 768px)").matches ? "month" : "list"));
  const [day, setDay] = useState(() => new Date());
  const [filter, setFilter] = useState("");
  const [opened, setOpened] = useState<Opened | null>(null);
  const [message, setMessage] = useState("");
  const close = useCallback(() => setOpened(null), []);
  const period = periodOf(view, day);
  const meetings = useQuery({
    queryKey: ["meetings", period.from, period.to ?? ""],
    queryFn: () => portfolioApi.meetings(period.from, period.to),
    placeholderData: (prev) => prev,
  });
  const chosen = filter === "mine" ? mine : filter ? active.filter((b) => b.id === filter) : null;
  const sessions = (meetings.data?.items ?? []).filter((m) => !chosen || chosen.some((b) => b.id === m.body_id));
  // Nella griglia una seduta annullata occuperebbe un posto che è libero: resta leggibile nell'elenco.
  const held = sessions.filter((m) => m.status !== "cancelled");
  const next = (chosen ?? active)
    .flatMap((b) => b.next_meeting ?? [])
    .sort()
    .find((at) => ymd(new Date(at)) >= (period.to ?? "9999"));
  const create = schedulable.length
    ? (on: string, minutes?: number) => setOpened({ kind: "new", day: on, minutes })
    : undefined;
  const done = (text: string) => {
    setOpened(null);
    setMessage(text);
  };
  const handlers = {
    onCreate: create,
    onOpen: (m: MeetingSummary) => setOpened({ kind: "session", m }),
    onMove: (m: MeetingSummary, start: string, minutes?: number) => setOpened({ kind: "move", m, start, minutes }),
  };
  return (
    <section className="flex flex-col gap-3" data-testid="calendario-organi">
      <SectionTitle
        aside={
          <button
            type="button"
            className="text-[12px] text-accent underline"
            onClick={() => setOpened({ kind: "feed" })}
          >
            {t("bodies.feed.open")}
          </button>
        }
      >
        {t("work.governance.calendar")}
      </SectionTitle>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <Period view={view} day={day} onDay={setDay} />
        <Views value={view} onChange={setView} />
        {active.length > 1 && (
          <Select
            className="field w-64"
            aria-label={t("bodies.cal.which")}
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
          >
            <option value="">{t("bodies.cal.all")}</option>
            {mine.length > 0 && mine.length < active.length && <option value="mine">{t("bodies.cal.mine")}</option>}
            {active.map((b) => (
              <option key={b.id} value={b.id}>
                {b.name}
              </option>
            ))}
          </Select>
        )}
        {create && (
          <button type="button" className="btn btn-primary touch-44 md:ml-auto" onClick={() => create(ymd(new Date()))}>
            {t("work.governance.newMeeting")}
          </button>
        )}
      </div>
      {message && (
        <p role="status" className="m-0 text-[13px] font-semibold text-ok" data-testid="calendario-esito">
          {message}
        </p>
      )}
      <ErrorNote error={meetings.error} />
      {view === "month" && <MonthView month={day} sessions={held} bodies={bodies} {...handlers} />}
      {view === "week" && <WeekView day={day} sessions={held} bodies={bodies} {...handlers} />}
      <div className={view === "list" ? "" : "md:hidden"}>
        <SessionList sessions={sessions} bodies={bodies} onOpen={handlers.onOpen} />
      </div>
      {meetings.data && (view === "list" ? sessions : held).length === 0 && (
        <p className="m-0 text-[12.5px] text-muted" data-testid="calendario-vuoto">
          {t("bodies.cal.none")}{" "}
          {next && (
            <button type="button" className="text-accent underline" onClick={() => setDay(new Date(next))}>
              {t("bodies.cal.goNext", { date: fmtDate(next, { day: "numeric", month: "long", year: "numeric" }) })}
            </button>
          )}
        </p>
      )}
      {create && view !== "list" && (
        <p className="m-0 hidden text-[12.5px] text-muted md:block">
          {t(view === "month" ? "bodies.cal.helpMonth" : "bodies.cal.helpWeek")}
        </p>
      )}
      {opened && (
        <Dialog wide title={titleOf(t, opened)} onClose={close}>
          {opened.kind === "new" && (
            <NewSession
              bodies={schedulable}
              preferred={filter}
              day={opened.day}
              minutes={opened.minutes}
              onDone={(count, at) => {
                setDay(new Date(at));
                done(t("bodies.cal.created", { count }));
              }}
            />
          )}
          {opened.kind === "session" && (
            <SessionPanel
              m={opened.m}
              bodies={bodies}
              onDone={(o) =>
                done(t(o.kind === "changed" ? "bodies.cal.changed" : "bodies.cal.cancelled", { count: o.count }))
              }
            />
          )}
          {opened.kind === "move" && (
            <MoveSession
              m={opened.m}
              start={opened.start}
              minutes={opened.minutes}
              onDone={(count) => done(t("bodies.cal.changed", { count }))}
              onLeave={close}
            />
          )}
          {opened.kind === "feed" && <CalendarFeed />}
        </Dialog>
      )}
    </section>
  );
}

function titleOf(t: ReturnType<typeof useT>, o: Opened): string {
  if (o.kind === "new") return t("work.governance.newMeeting");
  if (o.kind === "feed") return t("bodies.feed.open");
  return o.kind === "move" ? t("bodies.cal.moveTitle", { name: sessionName(o.m) }) : sessionName(o.m);
}

function Period({ view, day, onDay }: { view: View; day: Date; onDay: (d: Date) => void }) {
  const t = useT();
  const { from, to } = periodOf(view, day);
  const month = fmtDate(day, { month: "long", year: "numeric" });
  const text =
    view === "week"
      ? `${fmtDate(mondayOf(day), { day: "numeric", month: "short" })} – ${fmtDate(addDays(mondayOf(day), 6), { day: "numeric", month: "short", year: "numeric" })}`
      : to
        ? month
        : t("bodies.cal.fromOn", { month: fmtDate(dateOf(from), { month: "long", year: "numeric" }) });
  return (
    <span className="flex items-center gap-1">
      <button
        type="button"
        className="btn touch-44 px-2 py-0.5"
        aria-label={t(view === "week" ? "bodies.cal.prevWeek" : "work.governance.prevMonth")}
        onClick={() => onDay(shift(view, day, -1))}
      >
        ←
      </button>
      <span className="min-w-40 text-center text-[13px] font-semibold first-letter:uppercase" aria-live="polite">
        {text}
      </span>
      <button
        type="button"
        className="btn touch-44 px-2 py-0.5"
        aria-label={t(view === "week" ? "bodies.cal.nextWeek" : "work.governance.nextMonth")}
        onClick={() => onDay(shift(view, day, 1))}
      >
        →
      </button>
      <button type="button" className="btn touch-44 px-2 py-0.5" onClick={() => onDay(new Date())}>
        {t("bodies.cal.today")}
      </button>
    </span>
  );
}

/** Mese, settimana o elenco: sul telefono non si sceglie, c'è solo l'elenco. */
function Views({ value, onChange }: { value: View; onChange: (v: View) => void }) {
  const t = useT();
  return (
    <span className="hidden gap-1 md:flex" role="group" aria-label={t("bodies.cal.view")}>
      {(["month", "week", "list"] as const).map((v) => (
        <button
          key={v}
          type="button"
          className={`btn px-2.5 py-0.5 ${value === v ? "bg-sel font-semibold" : ""}`}
          aria-pressed={value === v}
          onClick={() => onChange(v)}
        >
          {t(`bodies.cal.view.${v}`)}
        </button>
      ))}
    </span>
  );
}
