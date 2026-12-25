// «Nuova seduta» dal calendario: una sola o ripetuta. Prima di creare si vedono le date, le feste e i giorni in cui
// l'organo ha già una seduta.
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import type { GovBody } from "../../../api";
import { bodyCalendarApi, type RepeatEvery, type SessionInput } from "../../../api/bodyCalendarApi";
import { Select } from "../../../components/select";
import { ErrorNote, useSingleSubmission } from "../../../components/ui";
import { fmtDate } from "../../../i18n/format";
import { useT } from "../../../i18n/react";
import { useMe } from "../../../shell";
import { Holidays, useCalendarRefresh } from "./calendarParts";
import {
  DEFAULT_MINUTES,
  addDays,
  dateOf,
  hhmm,
  instant,
  minutesBetween,
  minutesOf,
  weekOfMonth,
  ymd,
} from "./calendarModel";
import { SessionFields, seatsFor, type SessionDraft } from "./SessionFields";

/** L'organo proposto: quello del filtro, poi quello di cui la persona è segretaria o presidente, poi il primo. */
function defaultBody(bodies: GovBody[], preferred: string, meId?: string) {
  return (
    bodies.find((b) => b.id === preferred) ??
    (meId ? (bodies.find((b) => b.secretary_id === meId) ?? bodies.find((b) => b.chair_id === meId)) : undefined) ??
    bodies[0]
  );
}

export function NewSession({
  bodies,
  preferred,
  day,
  minutes = 10 * 60,
  onDone,
}: {
  bodies: GovBody[];
  preferred: string;
  day: string;
  minutes?: number;
  onDone: (created: number, at: string) => void;
}) {
  const t = useT();
  const refresh = useCalendarRefresh();
  const meId = useMe().data?.active_tenant?.member_id;
  const [bodyId, setBodyId] = useState(() => defaultBody(bodies, preferred, meId)?.id ?? "");
  const body = bodies.find((b) => b.id === bodyId);
  const [draft, setDraft] = useState<SessionDraft>(() => ({
    day,
    from: hhmm(minutes),
    to: hhmm(minutes + DEFAULT_MINUTES),
    title: "",
    location: "",
    link: "",
    bookable: !!body?.bookable,
    seats: seatsFor(body, DEFAULT_MINUTES),
  }));
  const [every, setEvery] = useState<RepeatEvery | "">("");
  const [until, setUntil] = useState("");
  const [skip, setSkip] = useState(true);
  const duration = minutesBetween(draft.from, draft.to);
  const seats = Number(draft.seats);
  const ready =
    !!body && !!draft.day && duration !== null && (!every || until > draft.day) && (!draft.bookable || seats >= 1);
  const input: SessionInput = {
    body_id: bodyId,
    title: draft.title,
    start: ready ? instant(draft.day, minutesOf(draft.from)) : "",
    duration: duration ?? 0,
    location: draft.location,
    link: draft.link,
    ...(body?.bookable && draft.bookable ? { capacity: seats } : {}),
    ...(every ? { repeat: { every, until }, skip_holidays: skip } : {}),
  };
  // Titolo, luogo e collegamento non cambiano le date: non fanno rifare l'anteprima.
  const dates = { ...input, title: "", location: "", link: "" };
  const preview = useQuery({
    queryKey: ["meetings", "preview", dates],
    queryFn: () => bodyCalendarApi.previewCreate(dates),
    enabled: ready,
    retry: false,
  });
  const create = useSingleSubmission({
    mutationFn: () => bodyCalendarApi.create(input),
    onSuccess: (r) => {
      refresh();
      const first = r.dates.find((d) => !d.taken && !(d.is_holiday && skip && every));
      onDone(r.meetings.length, first?.at ?? input.start);
    },
  });
  const found = preview.data;
  const holidays = (found?.dates ?? []).filter((d) => d.is_holiday);
  const born = (found?.dates ?? []).filter((d) => !d.taken && !(every && skip && d.is_holiday));
  return (
    <form
      className="flex flex-col gap-3"
      data-testid="nuova-seduta"
      onSubmit={(e) => {
        e.preventDefault();
        if (ready) create.mutate();
      }}
    >
      <SessionFields draft={draft} onChange={setDraft} body={body} />
      {bodies.length > 1 && (
        <label className="order-first flex flex-col gap-1">
          <span className="label">{t("work.governance.form.body")}</span>
          <Select
            className="field"
            value={bodyId}
            onChange={(e) => {
              const next = bodies.find((b) => b.id === e.target.value);
              setBodyId(e.target.value);
              setDraft({ ...draft, bookable: !!next?.bookable, seats: seatsFor(next, duration) });
            }}
          >
            {bodies.map((b) => (
              <option key={b.id} value={b.id}>
                {b.name}
              </option>
            ))}
          </Select>
        </label>
      )}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        <label className="flex flex-col gap-1">
          <span className="label">{t("bodies.cal.repeat")}</span>
          <Select
            className="field"
            value={every}
            onChange={(e) => {
              setEvery(e.target.value as RepeatEvery | "");
              if (!until && draft.day) setUntil(ymd(addDays(dateOf(draft.day), 91)));
            }}
          >
            <option value="">{t("bodies.cal.never")}</option>
            <option value="week">{t("bodies.cal.everyWeek")}</option>
            <option value="two_weeks">{t("bodies.cal.everyTwoWeeks")}</option>
            <option value="month">{monthly(t, draft.day)}</option>
          </Select>
        </label>
        {every && (
          <label className="flex flex-col gap-1">
            <span className="label">{t("bodies.cal.until")}</span>
            <input
              className="field"
              type="date"
              required
              min={draft.day}
              value={until}
              onChange={(e) => setUntil(e.target.value)}
            />
          </label>
        )}
      </div>
      {found && ready && (
        <div className="flex flex-col gap-1.5 text-[12.5px]" data-testid="nuova-seduta-anteprima">
          {every && born.length > 0 && (
            <p className="m-0">
              {t("bodies.cal.willCreate", {
                count: born.length,
                first: fmtDate(born[0].at, { weekday: "short", day: "numeric", month: "short" }),
                last: fmtDate(born[born.length - 1].at, {
                  weekday: "short",
                  day: "numeric",
                  month: "short",
                  year: "numeric",
                }),
              })}
            </p>
          )}
          {found.existing > 0 && <p className="m-0 text-flag">{t("bodies.cal.taken", { count: found.existing })}</p>}
          <Holidays dates={holidays} />
          {every && holidays.length > 0 && (
            <label className="touch-44 flex items-center gap-2">
              <input type="checkbox" checked={skip} onChange={(e) => setSkip(e.target.checked)} />
              {t("bodies.pubblica.salta")}
            </label>
          )}
        </div>
      )}
      <ErrorNote error={create.error ?? preview.error} />
      <div className="flex flex-wrap items-center gap-3">
        <button className="btn btn-primary touch-44" disabled={!ready || create.isPending || (!!found && !born.length)}>
          {every && born.length > 1 ? t("bodies.cal.createMany", { count: born.length }) : t("bodies.cal.create")}
        </button>
        {found && ready && (
          <span className="text-[12.5px] text-muted">{t("bodies.sposta.notified", { count: found.notified })}</span>
        )}
      </div>
    </form>
  );
}

/** «Ogni mese, il primo martedì». */
function monthly(t: ReturnType<typeof useT>, day: string) {
  if (!day) return t("bodies.cal.everyMonth");
  const weekday = fmtDate(dateOf(day), { weekday: "long" });
  const nth = (["first", "second", "third", "fourth", "last"] as const)[weekOfMonth(day) - 1];
  // Il genere del giorno conta in italiano: «la prima domenica».
  return t(dateOf(day).getDay() === 0 ? `bodies.cal.monthSunday.${nth}` : `bodies.cal.month.${nth}`, { day: weekday });
}
