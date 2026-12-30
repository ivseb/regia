import { usePages } from "../../components/Pages";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { GovBody } from "../../api";
import { CabContext, cabSession } from "../../api/cabSessionApi";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import { managesAll } from "../../api/ownersApi";
import { useT } from "../../i18n/react";
import { dayTime, BodyForm, DaRatificare, NewMeeting } from "../committees/Governance";
import { CabInbox } from "./CabFile";

export function CabDesk() {
  const t = useT();
  const me = useMe();
  const bodies = useQuery({ queryKey: ["bodies", "cab"], queryFn: cabSession.bodies });
  const meetings = useQuery({ queryKey: ["meetings", "cab"], queryFn: cabSession.meetings });
  const manageable = (bodies.data?.items ?? []).filter((b) => b.can_schedule && !b.archived);
  const canCreate =
    me.data?.active_tenant?.permissions.some((p) => p === "*" || p === "portfolio.admin") ||
    managesAll(me.data, "governance");
  const [creating, show] = useState(false);
  const [edit, setEdit] = useState<GovBody | "new">();
  const sessions = meetings.data?.items ?? [];
  const closed = sessions.filter((m) => m.status === "minuted" || m.status === "cancelled");
  const open = sessions.filter((m) => m.status === "planned" || m.status === "convened");
  const [needle, setNeedle] = useState("");
  const matching = (m: (typeof sessions)[number]) =>
    [m.title, m.body, dayTime(m.scheduled_at)].join(" ").toLowerCase().includes(needle.trim().toLowerCase());
  const upcoming = open.filter(matching);
  const toRecord = sessions.filter((m) => m.status === "held" && matching(m));
  const history = closed.reverse().filter(matching);
  const pending = usePages(upcoming, needle, 15);
  const held = usePages(toRecord, needle, 15);
  const past = usePages(history, needle, 15);
  const groups = [
    { ...pending, title: t("scale.scope.due"), count: upcoming.length, hint: undefined },
    { ...held, title: t("scale.scope.minutes"), count: toRecord.length, hint: t("scale.scope.held") },
    { ...past, title: t("scale.scope.archive"), count: history.length, hint: undefined },
  ];
  // Una sezione senza sedute non si mostra; se sono vuote tutte lo dice una riga sola.
  const filled = groups.filter((g) => g.count > 0);
  return (
    <CabContext.Provider value={true}>
      <PageHeader path={t("releases.desk.change")} title={t("releases.desk.cab")} />
      <main className="flex max-w-6xl flex-col gap-5 px-4 py-5 md:px-7" data-testid="cab-desk">
        <div className="flex flex-wrap items-center gap-2">
          {!!manageable.length && (
            <button className="btn btn-primary" onClick={() => show(!creating)}>
              {t("releases.desk.createSession")}
            </button>
          )}
          <Link className="btn no-underline" to="/change/calendar">
            {t("releases.desk.calendar")}
          </Link>
          <Link className="btn no-underline" to="/settings/change/models">
            {t("releases.desk.models")}
          </Link>
          {canCreate && (
            <button className="btn" onClick={() => setEdit("new")}>
              {t("releases.desk.createBody")}
            </button>
          )}
        </div>
        <ErrorNote error={bodies.error || meetings.error} />
        {creating && <NewMeeting bodies={manageable} onDone={() => show(false)} />}
        {edit && (
          <BodyForm
            key={edit === "new" ? "new" : edit.id}
            body={edit === "new" ? undefined : edit}
            onDone={() => setEdit(undefined)}
          />
        )}
        <p className="m-0 max-w-3xl text-muted">{t("scale.cabText")}</p>
        <Link
          className="btn touch-44 self-start no-underline"
          to="/change/calendar"
          search={{ view: "log", filter: "decisions" }}
        >
          {t("scale.inbox")}
        </Link>
        <CabInbox />
        {sessions.length > 15 && (
          <input
            className="field max-w-sm"
            type="search"
            value={needle}
            onChange={(e) => setNeedle(e.target.value)}
            placeholder={t("scale.meet")}
            aria-label={t("scale.meet")}
          />
        )}
        {(meetings.isPending || bodies.isPending) && <Loading />}
        <section className="grid gap-4 md:grid-cols-2">
          {bodies.data?.items.map((b) => (
            <div
              key={b.id}
              className="flex min-w-0 flex-col gap-1 border-l-2 border-accent pl-3 [overflow-wrap:anywhere]"
            >
              <strong>{b.name}</strong>
              <span>
                {t("work.governance.chair")} · {b.chair || t("scale.unspecified")}
              </span>
              {b.secretary && (
                <span>
                  {t("work.governance.secretary")} · {b.secretary}
                </span>
              )}
              <span>
                {t("work.governance.quorum")} · {b.quorum_required}
              </span>
              {b.ratify_offsession && (
                <>
                  <span>{t("releases.desk.ratify")}</span>
                  <DaRatificare bodyId={b.id} cab />
                </>
              )}
              {b.can_edit && (
                <button className="touch-44 self-start text-accent underline" onClick={() => setEdit(b)}>
                  {t("releases.desk.configure")}
                </button>
              )}
            </div>
          ))}
        </section>
        {meetings.data && filled.length === 0 && (
          <p className="m-0 text-muted" data-testid="cab-senza-sedute">
            {t(needle.trim() ? "scale.empty" : "releases.desk.noMeetings")}
          </p>
        )}
        {filled.map(({ items: group, controls, title, count, hint }, i) => (
          <section key={i} className="flex min-w-0 flex-col gap-2">
            <h2
              className="m-0 flex items-center gap-2 text-[17px] font-semibold"
              aria-label={title}
              aria-describedby={`cab-conta-${i}`}
            >
              {title}
              <span id={`cab-conta-${i}`} className="rounded-full bg-sel px-2 py-0.5 text-sm tabular">
                {count}
              </span>
            </h2>
            {hint && <p className="m-0 text-sm text-muted">{hint}</p>}
            {controls}
            {group.map((m) => (
              <Link
                className="flex min-w-0 flex-wrap items-center justify-between gap-2 border-t border-hair py-3 [overflow-wrap:anywhere]"
                key={m.id}
                to="/change/cab/meetings/$id"
                params={{ id: m.id }}
              >
                <span className="min-w-0 font-semibold">
                  {!m.title ||
                  m.title === m.body ||
                  m.title.startsWith(`${m.body} `) ||
                  m.title.startsWith(`${m.body}:`)
                    ? m.title || m.body
                    : `${m.body} · ${m.title}`}
                </span>
                <span className="flex min-w-0 flex-wrap gap-x-4 gap-y-1 text-[13px] text-muted">
                  <span>
                    {dayTime(m.scheduled_at)} · {t(`work.governance.status.${m.status}`)}
                  </span>
                  <span>{t("scale.scope.decided", { done: m.decided, total: m.items })}</span>
                </span>
              </Link>
            ))}
          </section>
        ))}
      </main>
    </CabContext.Provider>
  );
}
