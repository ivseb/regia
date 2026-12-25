// Modificare una seduta dal calendario, tutta o solo il quando (dopo averla trascinata). Prima di salvare si vede chi
// viene avvisato; una seduta che si ripete chiede se cambiare solo quella o tutta la serie.
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import type { GovBody, MeetingSummary } from "../../../api";
import { bodyCalendarApi, type Scope, type SessionChange } from "../../../api/bodyCalendarApi";
import { ErrorNote, useSingleSubmission } from "../../../components/ui";
import { useT } from "../../../i18n/react";
import { ChangeSummary, ScopeChoice, sessionWhen, useCalendarRefresh } from "./calendarParts";
import { DEFAULT_MINUTES, hhmm, instant, minutesBetween, minutesOf, startMinutes, ymd } from "./calendarModel";
import { SessionFields, seatsFor, type SessionDraft } from "./SessionFields";

/** Anteprima e salvataggio di un cambiamento: change è null finché non c'è niente da cambiare. */
function useChange(m: MeetingSummary, change: Omit<SessionChange, "scope"> | null, onDone: (count: number) => void) {
  const refresh = useCalendarRefresh();
  const [scope, setScope] = useState<Scope>("one");
  const input = { ...change, scope };
  const preview = useQuery({
    queryKey: ["meetings", "change", m.id, input],
    queryFn: () => bodyCalendarApi.previewChange(m.id, input),
    enabled: !!change,
    retry: false,
  });
  const save = useSingleSubmission({
    mutationFn: () => bodyCalendarApi.change(m.id, input),
    onSuccess: (r) => {
      refresh();
      onDone(r.moves.length);
    },
  });
  return { scope, setScope, preview: change ? preview.data : undefined, error: save.error ?? preview.error, save };
}

export function MoveSession({
  m,
  start,
  minutes,
  onDone,
  onLeave,
}: {
  m: MeetingSummary;
  start: string;
  /** La durata nuova, se è cambiata. */
  minutes?: number;
  onDone: (count: number) => void;
  onLeave: () => void;
}) {
  const t = useT();
  const moved = new Date(start).getTime() !== new Date(m.scheduled_at).getTime();
  const c = useChange(m, { ...(moved ? { start } : {}), ...(minutes ? { duration: minutes } : {}) }, onDone);
  return (
    <div className="flex flex-col gap-3" data-testid="sposta-seduta">
      <p className="m-0">
        <span className="text-muted line-through">{sessionWhen(m.scheduled_at, m.duration_minutes)}</span>
        <br />
        <span className="font-semibold">{sessionWhen(start, minutes ?? m.duration_minutes)}</span>
      </p>
      {m.series_id && <ScopeChoice value={c.scope} onChange={c.setScope} />}
      {c.preview && <ChangeSummary result={c.preview} />}
      <ErrorNote error={c.error} />
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary touch-44"
          disabled={!c.preview || c.save.isPending}
          onClick={() => c.save.mutate()}
        >
          {t(moved ? "bodies.cal.move" : "bodies.cal.save")}
        </button>
        <button type="button" className="btn touch-44" onClick={onLeave}>
          {t("bodies.cal.leave")}
        </button>
      </div>
    </div>
  );
}

const draftOf = (m: MeetingSummary, body?: GovBody): SessionDraft => {
  const start = startMinutes(m.scheduled_at);
  return {
    day: ymd(new Date(m.scheduled_at)),
    from: hhmm(start),
    to: hhmm(start + (m.duration_minutes ?? DEFAULT_MINUTES)),
    title: m.title,
    location: m.location,
    link: m.link,
    bookable: !!m.capacity,
    seats: m.capacity ? String(m.capacity) : seatsFor(body, m.duration_minutes),
  };
};

/** Solo ciò che è stato toccato: il resto della serie può avere luoghi e titoli suoi. */
function changesOf(m: MeetingSummary, was: SessionDraft, now: SessionDraft): Omit<SessionChange, "scope"> | null {
  const minutes = minutesBetween(now.from, now.to);
  if (!now.day || minutes === null || (now.bookable && Number(now.seats) < 1)) return null;
  const out: Omit<SessionChange, "scope"> = {};
  if (now.day !== was.day || now.from !== was.from) out.start = instant(now.day, minutesOf(now.from));
  if (minutes !== (m.duration_minutes ?? DEFAULT_MINUTES)) out.duration = minutes;
  if (now.title !== was.title) out.title = now.title;
  if (now.location !== was.location) out.location = now.location;
  if (now.link !== was.link) out.link = now.link;
  const seats = now.bookable ? Number(now.seats) : 0;
  if (seats !== (m.capacity ?? 0)) out.capacity = seats;
  return Object.keys(out).length ? out : null;
}

export function EditSession({
  m,
  body,
  onDone,
  onLeave,
}: {
  m: MeetingSummary;
  body?: GovBody;
  onDone: (count: number) => void;
  onLeave: () => void;
}) {
  const t = useT();
  const [was] = useState(() => draftOf(m, body));
  const [draft, setDraft] = useState(was);
  const change = changesOf(m, was, draft);
  const c = useChange(m, change, onDone);
  return (
    <form
      className="flex flex-col gap-3"
      data-testid="modifica-seduta"
      onSubmit={(e) => {
        e.preventDefault();
        if (change) c.save.mutate();
      }}
    >
      {m.series_id && <ScopeChoice value={c.scope} onChange={c.setScope} />}
      <SessionFields draft={draft} onChange={setDraft} body={body} />
      {c.preview && <ChangeSummary result={c.preview} />}
      <ErrorNote error={c.error} />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary touch-44" disabled={!change || c.save.isPending}>
          {t("bodies.cal.save")}
        </button>
        <button type="button" className="btn touch-44" onClick={onLeave}>
          {t("agenda.indietro")}
        </button>
      </div>
    </form>
  );
}
