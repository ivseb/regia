import { byInstant } from "./agendaOrder";
import { ChangeRegister } from "./ChangeRegister";
import { DeliveryGuide } from "./DeliveryGuide";
// Calendario dei change: /change/calendar (router.tsx, changeCalendarRoute).
// Per mese: i change con la loro finestra (colore per classe), i blocchi dei rilasci, le sedute del CAB e
// del CAB ristretto, e i conflitti da guardare. Sotto il tablet la griglia lascia il posto a un elenco.
// I blocchi condivisi li gestisce chi configura il gate (devsecops.admin).
import { useMemo, useState, type FormEvent } from "react";
import { Link, useNavigate, useSearch } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { changeCalendarApi, type CalChange, type CalMeeting, type ChangeCalendar } from "../../api/changeCalendarApi";
import { MonthCalendar, monthRange, ymd, type CalendarEvent, type CalendarTone } from "../../components/MonthCalendar";
import { pathOn } from "../../modules";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, Loading, SectionTitle, useSingleSubmission } from "../../components/ui";
import { crumbs } from "../../lib/crumbs";
import { ReleasesTabs } from "../../components/portfolio-ui";
import { useT } from "../../i18n/react";
import { fmtDate, fmtDateTime, fmtTime } from "../../i18n/format";
import { PlanButton } from "../devsecops/PlanButton";
import { windowText } from "../devsecops/ReleaseWindow";
import { NewChangeButton, NewChangeDialog, useCanCreateChange } from "./NewChangeDialog";
import { ConfirmStep } from "../../components/ConfirmStep";

const CLASS_TONE: Record<string, CalendarTone> = {
  standard: "ok",
  normal: "accent",
  emergency: "danger",
  "": "muted",
};

const localDay = (iso: string) => ymd(new Date(iso));

export function ChangeCalendarPage() {
  const t = useT();
  const nav = useNavigate();
  const qc = useQueryClient();
  const me = useMe().data;
  const cab = pathOn(me, "/change/cab"),
    releases = pathOn(me, "/releases");
  const perms = me?.active_tenant?.permissions ?? [];
  const canEdit = perms.some((p) => ["*", "tenant.admin", "devsecops.admin"].includes(p));
  const canCreate = useCanCreateChange();
  // ⌘K → «Nuovo change» arriva qui con ?create=1 e il riquadro già aperto.
  const search = useSearch({ strict: false }) as { create?: boolean; view?: string; filter?: string; q?: string };
  const registry = search.view === "log";
  const [creating, setCreating] = useState(!!search.create);
  const [month, setMonth] = useState(() => {
    const d = new Date();
    return new Date(d.getFullYear(), d.getMonth(), 1);
  });
  const { from, to } = monthRange(month);
  const cal = useQuery({
    queryKey: ["change-calendar", from, to],
    enabled: !registry,
    queryFn: () => changeCalendarApi.calendar(from, to),
  });
  const data = useMemo(
    () =>
      cal.data && {
        ...cal.data,
        can_plan: releases && cal.data.can_plan,
        meetings: cab ? cal.data.meetings : [],
        releases: releases ? cal.data.releases : [],
      },
    [cal.data, cab, releases],
  );
  const conflicted = useMemo(() => new Set((data?.conflicts ?? []).flatMap((c) => c.changes)), [data]);
  const classLabel = (c: string) =>
    c ? t(`calendar.class.${c as "standard" | "normal" | "emergency"}`) : t("calendar.class.none");

  const events: CalendarEvent[] = useMemo(() => {
    if (!data) return [];
    const out: CalendarEvent[] = [];
    for (const b of data.blackouts) {
      out.push({
        id: `b-${b.id ?? b.from + b.label}`,
        start: b.from,
        end: b.to,
        band: true,
        tone: "flag",
        label: b.label || t("calendar.blackout"),
        title: `${b.label || t("calendar.blackout")} · ${fmtDate(b.from)} – ${fmtDate(b.to)}`,
      });
    }
    for (const m of data.meetings) {
      out.push({
        id: `m-${m.id}`,
        start: localDay(m.scheduled_at),
        label: `${fmtTime(m.scheduled_at)} ${m.body}`,
        title: t("calendar.meetingTitle", { body: m.body, when: fmtDateTime(m.scheduled_at) }),
        tone: "muted",
        onSelect: () => nav({ to: "/change/cab/meetings/$id", params: { id: m.id } }),
      });
    }
    for (const r of data.releases ?? []) {
      // Senza finestra, il giorno previsto; con la finestra, il giorno in cui comincia (in ora locale).
      const day = r.scheduled_window ? localDay(r.scheduled_window.start) : r.day;
      if (!day) continue;
      const quando = r.scheduled_window ? windowText(r.scheduled_window) : t("releases.calendario.no_window");
      out.push({
        id: `r-${r.id}`,
        start: day,
        end: r.scheduled_window?.end ? localDay(r.scheduled_window.end) : undefined,
        label: `${r.scheduled_window ? fmtTime(r.scheduled_window.start) + " " : ""}${t("releases.calendario.rilascio", { nome: r.name, versione: r.version })}`,
        title: t("releases.calendario.release_title", {
          nome: r.name,
          versione: r.version,
          quando,
          change: r.change ? ` · ${r.change}` : "",
        }),
        tone: "accent",
        onSelect: () => nav({ to: "/releases/$id", params: { id: r.id } }),
      });
    }
    for (const c of data.changes) {
      out.push({
        id: `c-${c.id}`,
        start: localDay(c.start),
        end: localDay(c.end),
        label: `${c.key} ${c.title}`,
        title: changeTitle(c),
        tone: CLASS_TONE[c.class] ?? "muted",
        warn: conflicted.has(c.key),
        onSelect: () => nav({ to: "/e/$key", params: { key: c.key } }),
      });
    }
    return out;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [data, conflicted]);

  function changeTitle(c: CalChange) {
    const auth = c.authorized ? t("calendar.authorized") : t("calendar.notAuthorized");
    return t("calendar.changeTitle", {
      key: c.key,
      title: c.title,
      class: classLabel(c.class),
      phase: c.phase,
      auth,
      from: fmtDateTime(c.start),
      to: fmtDateTime(c.end),
    });
  }

  const step = (n: number) => setMonth(new Date(month.getFullYear(), month.getMonth() + n, 1));
  return (
    <>
      <PageHeader
        path={`${crumbs("delivery")} / ${t("calendar.crumb")}`}
        title={t(registry ? "scale.register" : "calendar.title")}
        actions={
          data || registry ? (
            <span className="flex flex-wrap items-start gap-2">
              {registry && (
                <Link className="btn no-underline" to="/change/calendar">
                  {t("calendar.title")}
                </Link>
              )}
              {registry && canCreate && !creating && <NewChangeButton onClick={() => setCreating(true)} />}
              {cab && (
                <Link to="/change/cab" className="btn no-underline">
                  {t("releases.desk.cab")}
                </Link>
              )}
            </span>
          ) : undefined
        }
      />
      <ReleasesTabs />
      <div className="flex flex-col gap-6 px-4 pb-10 md:px-7">
        {canCreate && creating && <NewChangeDialog onClose={() => setCreating(false)} />}
        {registry ? (
          <ChangeRegister key={JSON.stringify([search.filter, search.q])} filter={search.filter} text={search.q} />
        ) : (
          <>
            {!creating && data && (
              <DeliveryGuide
                change={canCreate && <NewChangeButton onClick={() => setCreating(true)} />}
                plan={releases && <PlanButton canPlan={!!data.can_plan} />}
              />
            )}
            <p className="m-0 max-w-3xl text-muted">{t("calendar.intro")}</p>
            <section className="flex flex-col gap-3">
              <SectionTitle
                aside={
                  <span className="flex items-center gap-1">
                    <button
                      className="btn touch-44 px-2 py-0.5"
                      aria-label={t("calendar.prevMonth")}
                      onClick={() => step(-1)}
                    >
                      ←
                    </button>
                    <span className="w-32 text-center text-[13px] font-semibold capitalize">
                      {fmtDate(month, { month: "long", year: "numeric" })}
                    </span>
                    <button
                      className="btn touch-44 px-2 py-0.5"
                      aria-label={t("calendar.nextMonth")}
                      onClick={() => step(1)}
                    >
                      →
                    </button>
                  </span>
                }
              >
                {t("calendar.month")}
              </SectionTitle>
              <ErrorNote error={cal.error} />
              {cal.isLoading && <Loading />}
              {data && (
                <>
                  <Legend />
                  <MonthCalendar
                    month={month}
                    events={events}
                    dayAction={
                      data.can_plan
                        ? (day) => (
                            <Link
                              to="/releases"
                              search={{ plan: true, day }}
                              className="touch-44 px-1 font-mono text-[12px] leading-none text-accent no-underline hover:underline"
                              aria-label={t("releases.calendario.new_day", {
                                giorno: fmtDate(day, { weekday: "long", day: "numeric", month: "long" }),
                              })}
                              title={t("releases.calendario.nuovo")}
                              data-testid="pianifica-nel-giorno"
                            >
                              +
                            </Link>
                          )
                        : undefined
                    }
                  />
                  <AgendaList data={data} classLabel={classLabel} conflicted={conflicted} />
                </>
              )}
            </section>
            {data && <Conflicts data={data} />}
            {data && (
              <Blackouts
                data={data}
                canEdit={canEdit}
                onChanged={() => qc.invalidateQueries({ queryKey: ["change-calendar"] })}
              />
            )}
          </>
        )}
      </div>
    </>
  );
}

function Legend() {
  const t = useT();
  const item = (cls: string, label: string) => (
    <span className="flex items-center gap-1.5 text-[12px]">
      <span aria-hidden="true" className={`inline-block h-3 w-1 ${cls}`} />
      {label}
    </span>
  );
  return (
    <div className="flex flex-wrap gap-x-4 gap-y-1" aria-label={t("calendar.legend")}>
      {item("bg-ok", t("calendar.class.standard"))}
      {item("bg-accent", t("calendar.class.normal"))}
      {item("bg-danger", t("calendar.class.emergency"))}
      {item("bg-muted", t("calendar.legendMeeting"))}
      <span className="flex items-center gap-1.5 text-[12px]">
        <span aria-hidden="true" className="inline-block h-3 w-4 bg-flag/30" />
        {t("calendar.blackout")}
      </span>
      <span className="flex items-center gap-1.5 text-[12px]">
        <span aria-hidden="true" className="font-bold text-danger">
          !
        </span>
        {t("calendar.legendConflict")}
      </span>
    </div>
  );
}

/** Elenco per data: l'unica vista sotto il tablet, e un riepilogo accessibile sopra. */
function AgendaList({
  data,
  classLabel,
  conflicted,
}: {
  data: ChangeCalendar;
  classLabel: (c: string) => string;
  conflicted: Set<string>;
}) {
  const t = useT();
  const nav = useNavigate();
  type Row = { at: string; node: React.ReactNode; key: string };
  const rows: Row[] = [
    ...data.blackouts.map((b) => ({
      at: `${b.from}T00:00`,
      key: `b-${b.id ?? b.from + b.label}`,
      node: (
        <span>
          <span className="font-semibold">{b.label || t("calendar.blackout")}</span>{" "}
          <span className="text-muted">
            {fmtDate(b.from)} – {fmtDate(b.to)}
            {b.environments.length > 0 && ` · ${b.environments.join(", ")}`}
          </span>
        </span>
      ),
    })),
    ...data.meetings.map((m: CalMeeting) => ({
      at: m.scheduled_at,
      key: `m-${m.id}`,
      node: (
        <button
          type="button"
          className="touch-44 cursor-pointer bg-transparent p-0 text-left text-accent underline"
          onClick={() => nav({ to: "/change/cab/meetings/$id", params: { id: m.id } })}
        >
          {m.body}
        </button>
      ),
    })),
    ...(data.releases ?? []).flatMap((r) => {
      const at = r.scheduled_window?.start ?? (r.day ? `${r.day}T00:00` : "");
      return at
        ? [
            {
              at,
              key: `r-${r.id}`,
              node: (
                <span>
                  <button
                    type="button"
                    className="touch-44 cursor-pointer bg-transparent p-0 text-left text-accent underline"
                    onClick={() => nav({ to: "/releases/$id", params: { id: r.id } })}
                  >
                    {t("releases.calendario.rilascio", { nome: r.name, versione: r.version })}
                  </button>{" "}
                  <span className="text-muted">
                    · {r.scheduled_window ? windowText(r.scheduled_window) : t("releases.calendario.no_window")}
                    {r.change ? ` · ${r.change}` : ""}
                  </span>
                </span>
              ),
            },
          ]
        : [];
    }),
    ...data.changes.map((c) => ({
      at: c.start,
      key: `c-${c.id}`,
      node: (
        <span>
          <button
            type="button"
            className="touch-44 cursor-pointer bg-transparent p-0 font-mono text-accent underline"
            onClick={() => nav({ to: "/e/$key", params: { key: c.key } })}
          >
            {c.key}
          </button>{" "}
          {c.title}{" "}
          <span className="text-muted">
            · {classLabel(c.class)} · {c.phase}
          </span>
          {conflicted.has(c.key) && (
            <span className="ml-1 font-semibold text-danger">{t("calendar.conflictMark")}</span>
          )}
        </span>
      ),
    })),
  ].sort(byInstant);
  if (rows.length === 0) return <p className="m-0 text-muted">{t("calendar.empty")}</p>;
  return (
    <ul className="m-0 flex list-none flex-col p-0 md:hidden" aria-label={t("calendar.agenda")}>
      {rows.map((r) => (
        <li key={r.key} className="flex flex-wrap items-baseline gap-x-3 border-b border-hair py-2">
          <span className="w-36 shrink-0 font-mono text-[12.5px] tabular">
            {fmtDateTime(r.at, {
              weekday: "short",
              day: "numeric",
              month: "short",
              hour: r.at.endsWith("T00:00") ? undefined : "2-digit",
              minute: r.at.endsWith("T00:00") ? undefined : "2-digit",
            })}
          </span>
          <span className="min-w-0 flex-1">{r.node}</span>
        </li>
      ))}
    </ul>
  );
}

function Conflicts({ data }: { data: ChangeCalendar }) {
  const t = useT();
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("calendar.conflicts")}</SectionTitle>
      {data.conflicts.length === 0 ? (
        <p className="m-0 text-muted">{t("calendar.noConflicts")}</p>
      ) : (
        <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
          {data.conflicts.map((c, i) => (
            <li key={i} className="border-l-2 border-danger pl-2.5">
              <span className="label mr-2 text-danger">{t(`calendar.conflictKind.${c.kind}`)}</span>
              {c.message}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function Blackouts({ data, canEdit, onChanged }: { data: ChangeCalendar; canEdit: boolean; onChanged: () => void }) {
  const t = useT();
  const [form, setForm] = useState({ from: "", to: "", label: "", environments: "" });
  const add = useSingleSubmission({
    mutationFn: () =>
      changeCalendarApi.createBlackout({
        from: form.from,
        to: form.to || form.from,
        label: form.label.trim(),
        environments: form.environments
          .split(",")
          .map((x) => x.trim())
          .filter(Boolean),
      }),
    onSuccess: () => {
      setForm({ from: "", to: "", label: "", environments: "" });
      onChanged();
    },
  });
  const remove = useSingleSubmission({
    mutationFn: (id: string) => changeCalendarApi.deleteBlackout(id),
    onSuccess: onChanged,
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    add.mutate();
  };
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle>{t("calendar.blackouts")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("calendar.blackoutsHelp")}</p>
      {data.blackouts.length === 0 ? (
        <p className="m-0 text-muted">{t("calendar.noBlackouts")}</p>
      ) : (
        <ul className="m-0 flex list-none flex-col p-0">
          {data.blackouts.map((b) => (
            <li
              key={b.id ?? b.from + b.label + b.environments.join()}
              className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-2"
            >
              <span className="font-mono text-[12.5px] tabular">
                {fmtDate(b.from)} – {fmtDate(b.to)}
              </span>
              <span className="min-w-0 flex-1 font-semibold">{b.label || t("calendar.blackout")}</span>
              <span className="text-[12px] text-muted">
                {b.environments.length ? b.environments.join(", ") : t("calendar.allEnvs")}
              </span>
              <span className="text-[12px] text-muted">
                {b.source === "shared" ? t("calendar.sourceShared") : t("calendar.sourceRule")}
              </span>
              {canEdit && b.id && (
                <ConfirmStep
                  link
                  danger
                  className="text-[12px]"
                  label={t("calendar.remove")}
                  question={t("calendar.removeQuestion", {
                    name: b.label || t("calendar.blackout"),
                    from: fmtDate(b.from),
                    to: fmtDate(b.to),
                  })}
                  confirmLabel={t("calendar.removeConfirm")}
                  effects={[
                    b.environments.length
                      ? t("calendar.removeEffectEnvs", { envs: b.environments.join(", ") })
                      : t("calendar.removeEffect"),
                  ]}
                  disabled={remove.isPending}
                  onConfirm={() => remove.mutate(b.id!)}
                  testId="togli-blocco"
                />
              )}
            </li>
          ))}
        </ul>
      )}
      <ErrorNote error={remove.error} />
      {canEdit ? (
        <form className="flex flex-wrap items-end gap-3 border-l-2 border-accent pl-3" onSubmit={submit}>
          <label className="flex flex-col gap-1 text-[12.5px]">
            {t("calendar.from")}
            <input
              type="date"
              required
              className="field w-auto py-1 font-mono"
              value={form.from}
              onChange={(e) => setForm({ ...form, from: e.target.value })}
            />
          </label>
          <label className="flex flex-col gap-1 text-[12.5px]">
            {t("calendar.to")}
            <input
              type="date"
              className="field w-auto py-1 font-mono"
              value={form.to}
              min={form.from}
              onChange={(e) => setForm({ ...form, to: e.target.value })}
            />
          </label>
          <label className="flex min-w-0 flex-1 basis-48 flex-col gap-1 text-[12.5px]">
            {t("calendar.reason")}
            <input
              className="field py-1"
              maxLength={120}
              value={form.label}
              onChange={(e) => setForm({ ...form, label: e.target.value })}
            />
          </label>
          <label className="flex min-w-0 basis-48 flex-col gap-1 text-[12.5px]">
            {t("calendar.envs")}
            <input
              className="field py-1"
              placeholder={t("calendar.envsPlaceholder")}
              value={form.environments}
              onChange={(e) => setForm({ ...form, environments: e.target.value })}
            />
          </label>
          <button className="btn btn-primary py-1" type="submit" disabled={add.isPending || !form.from}>
            {t("calendar.add")}
          </button>
          <ErrorNote error={add.error} />
        </form>
      ) : (
        <p className="m-0 text-[12.5px] text-muted">{t("calendar.readOnly")}</p>
      )}
    </section>
  );
}
