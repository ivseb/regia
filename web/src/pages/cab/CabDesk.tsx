import { usePages } from "../../components/Pages";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import type { GovBody } from "../../api";
import { CabContext, cabSession } from "../../cabSessionApi";
import { PageHeader, useMe } from "../../shell";
import { ErrorNote, Loading } from "../../ui";
import { managesAll } from "../../responsabiliApi";
import { useT } from "../../i18n/react";
import { dayTime, BodyForm, DaRatificare, NewMeeting } from "../Governance";
import { CabInbox } from "./CabFile";

export function CabDesk() {
  const t = useT();
  const me = useMe();
  const bodies = useQuery({ queryKey: ["bodies", "cab"], queryFn: cabSession.bodies });
  const meetings = useQuery({ queryKey: ["meetings", "cab"], queryFn: cabSession.meetings });
  const manageable = (bodies.data?.items ?? []).filter((b) => b.can_manage && !b.archived);
  const canCreate =
    me.data?.active_tenant?.permissions.some((p) => p === "*" || p === "portfolio.admin") || managesAll(me.data, "governance");
  const [creating, show] = useState(false);
  const [edit, setEdit] = useState<GovBody | "new">();
  const sessions = meetings.data?.items ?? [];
  const closed = sessions.filter((m) => m.status === "minuted" || m.status === "cancelled");
  const open = sessions.filter((m) => m.status === "planned" || m.status === "convened");
  const [needle, setNeedle] = useState("");
  const matching = (m: (typeof sessions)[number]) =>
    [m.title, m.body, dayTime(m.scheduled_at)].join(" ").toLowerCase().includes(needle.trim().toLowerCase());
  const pending = usePages(open.filter(matching), needle, 15);
  const held = usePages(
    sessions.filter((m) => m.status === "held" && matching(m)),
    needle,
    15,
  );
  const past = usePages(closed.reverse().filter(matching), needle, 15);
  return (
    <CabContext.Provider value={true}>
      <PageHeader path={t("rilasci.desk.change")} title={t("rilasci.desk.cab")} />
      <main className="flex max-w-6xl flex-col gap-5 px-4 py-5 md:px-7" data-testid="cab-desk">
        <div className="flex flex-wrap items-center gap-2">
          {!!manageable.length && (
            <button className="btn btn-primary" onClick={() => show(!creating)}>
              {t("rilasci.desk.createSession")}
            </button>
          )}
          <Link className="btn no-underline" to="/change/calendario">
            {t("rilasci.desk.calendar")}
          </Link>
          <Link className="btn no-underline" to="/configurazione/change/modelli">
            {t("rilasci.desk.models")}
          </Link>
          {canCreate && (
            <button className="btn" onClick={() => setEdit("new")}>
              {t("rilasci.desk.createBody")}
            </button>
          )}
        </div>
        <ErrorNote error={bodies.error || meetings.error} />
        {creating && <NewMeeting bodies={manageable} onDone={() => show(false)} />}
        {edit && (
          <BodyForm key={edit === "new" ? "new" : edit.id} body={edit === "new" ? undefined : edit} onDone={() => setEdit(undefined)} />
        )}
        <p className="m-0 max-w-3xl text-muted">{t("scala.cabText")}</p>
        <Link className="btn touch-44 self-start no-underline" to="/change/calendario" search={{ vista: "registro", filtro: "decisioni" }}>
          {t("scala.inbox")}
        </Link>
        <CabInbox />
        {sessions.length > 15 && (
          <input
            className="field max-w-sm"
            type="search"
            value={needle}
            onChange={(e) => setNeedle(e.target.value)}
            placeholder={t("scala.meet")}
            aria-label={t("scala.meet")}
          />
        )}
        {(meetings.isPending || bodies.isPending) && <Loading />}
        <section className="grid gap-4 md:grid-cols-2">
          {bodies.data?.items.map((b) => (
            <div key={b.id} className="flex min-w-0 flex-col gap-1 border-l-2 border-accent pl-3 [overflow-wrap:anywhere]">
              <strong>{b.name}</strong>
              <span>
                {t("lavoro.governance.chair")} · {b.chair || t("scala.unspecified")}
              </span>
              {b.secretary && (
                <span>
                  {t("lavoro.governance.secretary")} · {b.secretary}
                </span>
              )}
              <span>
                {t("lavoro.governance.quorum")} · {b.quorum_required}
              </span>
              {b.ratify_offsession && (
                <>
                  <span>{t("rilasci.desk.ratify")}</span>
                  <DaRatificare bodyId={b.id} cab />
                </>
              )}
              {b.can_edit && (
                <button className="touch-44 self-start text-accent underline" onClick={() => setEdit(b)}>
                  {t("rilasci.desk.configure")}
                </button>
              )}
            </div>
          ))}
        </section>
        {[pending, held, past].map(({ items: group, controls }, i) => (
          <section key={i} className="flex flex-col gap-2">
            <h2>{t(i === 0 ? "scala.scope.due" : i === 1 ? "scala.scope.minutes" : "scala.scope.archive")}</h2>
            {i === 1 && group.length > 0 && <p className="m-0 text-sm text-muted">{t("scala.scope.held")}</p>}
            {controls}
            {!group.length && <span className="text-muted">{t("rilasci.desk.noMeetings")}</span>}
            {group.map((m) => (
              <Link
                className="flex min-w-0 flex-wrap items-center justify-between gap-2 border-t border-hair py-3 [overflow-wrap:anywhere]"
                key={m.id}
                to="/change/cab/sedute/$id"
                params={{ id: m.id }}
              >
                <span>
                  {m.body} · {m.title || dayTime(m.scheduled_at)}
                </span>
                <span>
                  {dayTime(m.scheduled_at)} · {t(`lavoro.governance.status.${m.status}`)} ·{" "}
                  {t("scala.scope.decided", { done: m.decided, total: m.items })}
                </span>
              </Link>
            ))}
          </section>
        ))}
      </main>
    </CabContext.Provider>
  );
}
