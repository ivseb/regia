import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { portfolioApi, type GovBody } from "../../api";
import { PageHeader, useMe } from "../../shell";
import { managesAll } from "../../api/ownersApi";
import { OwnerLine } from "../../components/OwnersUi";
import { EmptyState } from "../../components/emptyState";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { PortfolioTabs } from "../../components/portfolio-ui";
import { LatestChanges } from "../../configHub/LatestChanges";
import { waiversApi } from "../../api/waiversApi";
import { BodyCalendar } from "./calendar/BodyCalendar";
import { ArchiveBody, Assenza, DoveInterviene, AbsentMembers, DuplicateBodies } from "./BodyExtras";
import { BodyForm } from "./BodyForm";
import { dayTime } from "./MeetingPage";

export { BodyForm };
export { dayTime, MeetingPage } from "./MeetingPage";
export { NewMeeting } from "./NewMeeting";

// Governance (demand.md §7): organi con presidente, segretario, membri e quorum;
// calendario delle sedute; dettaglio della seduta con ordine del giorno proposto dalle
// approvazioni attive dell'organo, presenze, decisioni e verbale.

export function Governance() {
  const t = useT();
  const bodies = useQuery({ queryKey: ["bodies", "all"], queryFn: portfolioApi.bodiesAll });
  const [showArchived, setShowArchived] = useState(false);
  const [editing, setEditing] = useState<GovBody | "new" | null>(null);
  const [savedBody, setSavedBody] = useState<string | null>(null);
  const me = useQuery({ queryKey: ["ranking"], queryFn: portfolioApi.ranking }); // can_admin
  const canAdmin = !!me.data?.can_admin;
  // Gli organi archiviati si vedono solo a chi li può ripristinare, e solo se ce n'è almeno uno.
  const archivedCount = (bodies.data?.items ?? []).filter((b) => b.archived && (canAdmin || b.can_edit)).length;
  const shown = (bodies.data?.items ?? []).filter((b) => !b.archived || (showArchived && (canAdmin || b.can_edit)));
  const noBodies = !!bodies.data && !bodies.data.items.some((b) => !b.archived);
  const meUser = useMe();
  // Creare un organo: chi gestisce tutta la governance. Modificarne uno: anche il suo responsabile (can_edit).
  const canNew = canAdmin || managesAll(meUser.data, "governance");

  return (
    <>
      <PageHeader path={t("work.governance.path")} title={t("work.governance.title")} />
      <PortfolioTabs />
      <div className="flex flex-col gap-7 px-4 pt-4 pb-10 md:px-7">
        <ErrorNote error={bodies.error} />
        {bodies.data && !noBodies && <BodyCalendar bodies={bodies.data.items} />}

        <section className="flex flex-col gap-2">
          <SectionTitle
            aside={
              canNew &&
              !noBodies && (
                <button className="text-[12px] text-accent underline" onClick={() => setEditing("new")}>
                  {t("work.governance.newBody")}
                </button>
              )
            }
          >
            {t("work.governance.bodies")}
          </SectionTitle>
          {canNew && <DuplicateBodies bodies={(bodies.data?.items ?? []).filter((b) => !b.archived)} />}
          {editing === "new" && <BodyForm onDone={(id) => (setEditing(null), setSavedBody(id ?? null))} />}
          {noBodies && editing !== "new" && (
            <EmptyState
              title={t("bodies.empty.title")}
              text={t("bodies.empty.text")}
              action={
                <div className="flex flex-wrap items-center gap-4">
                  {canNew && (
                    <button className="btn btn-primary" onClick={() => setEditing("new")}>
                      {t("bodies.empty.create")}
                    </button>
                  )}
                  {canNew && (
                    <Link to="/settings/who-approves" className="text-accent underline">
                      {t("bodies.empty.whoApproves")}
                    </Link>
                  )}
                </div>
              }
            />
          )}
          <ul className="m-0 flex list-none flex-col p-0">
            {shown.map((b) => (
              <li key={b.id} className="flex flex-col gap-1 border-b border-hair py-2.5">
                <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
                  <span className="text-[15px] font-semibold">{b.name}</span>
                  {b.kind_name.trim().toLowerCase() !== b.name.trim().toLowerCase() && (
                    <span className="text-[12px] text-muted">{b.kind_name}</span>
                  )}
                  {b.archived && <span className="text-[12px] text-muted">{t("work.governance.archived")}</span>}
                  {b.pending > 0 && (
                    <span className="font-mono text-[12px] font-semibold text-accent tabular">
                      {t("work.governance.pending", { count: b.pending })}
                    </span>
                  )}
                  {(canAdmin || b.can_edit) && (
                    <button
                      className="ml-auto text-[12px] text-accent underline"
                      onClick={() => setEditing(editing === b ? null : b)}
                    >
                      {editing === b ? t("work.governance.close") : t("work.governance.edit")}
                    </button>
                  )}
                </div>
                <OwnerLine area="governance" kind="governance_body" objectKey={b.id} />
                <div className="flex flex-wrap gap-x-5 gap-y-0.5 text-[12.5px]">
                  <span>
                    <span className="text-muted">{t("work.governance.chair")}</span>{" "}
                    {b.chair ?? <span className="text-flag">{t("bodies.form.assignLater")}</span>}
                    <Assenza away={b.chair_away} role="chair" />
                  </span>
                  <span>
                    <span className="text-muted">{t("work.governance.secretary")}</span> {b.secretary ?? "—"}
                    <Assenza away={b.secretary_away} role="secretary" />
                  </span>
                  <span>
                    <span className="text-muted">{t("work.governance.members")}</span>{" "}
                    <span className="tabular">
                      {t("work.governance.membersCount", {
                        total: b.effective.length,
                        voting: b.effective.filter((m) => m.voting).length,
                      })}
                    </span>
                    {b.groups.length > 0 && (
                      <span className="text-muted">
                        {t("work.governance.groupsList", { groups: b.groups.map((g) => g.name).join(", ") })}
                      </span>
                    )}
                  </span>
                  <AbsentMembers body={b} />
                  <span>
                    <span className="text-muted">{t("work.governance.quorum")}</span>{" "}
                    <span className="font-mono tabular">{b.quorum_required}</span>
                    {b.quorum == null && <span className="text-muted">{t("work.governance.majority")}</span>}
                  </span>
                  {b.quorum_unreachable && (
                    <span className="text-flag" role="status">
                      {t("separation.quorum.bodyUnreachable", {
                        voting: b.active_voting ?? 0,
                        required: b.quorum_required,
                      })}
                    </span>
                  )}
                  <span>
                    <span className="text-muted">{t("work.governance.decision")}</span>{" "}
                    {b.inline_decision ? t("work.governance.decisionInline") : t("work.governance.decisionAfter")}
                  </span>
                  <span>
                    <span className="text-muted">{t("work.governance.nextMeeting")}</span>{" "}
                    {b.next_meeting ? dayTime(b.next_meeting) : "—"}
                  </span>
                </div>
                {b.ratify_offsession && <DaRatificare bodyId={b.id} />}
                {savedBody === b.id && editing !== b && (
                  <p
                    role="status"
                    ref={(el) => el?.scrollIntoView({ block: "nearest" })}
                    className="m-0 text-[13px] font-semibold text-ok"
                    data-testid="organo-salvato"
                  >
                    {t("work.governance.body.saved", { name: b.name })}
                  </p>
                )}
                {editing === b && <BodyForm body={b} onDone={(id) => (setEditing(null), setSavedBody(id ?? null))} />}
                {/* Dove interviene si legge a organo salvato e ogni volta che lo si riapre. */}
                {(savedBody === b.id || editing === b) && <DoveInterviene body={b} />}
                {(canAdmin || b.can_edit) && editing !== b && <ArchiveBody body={b} />}
                {editing === b && <LatestChanges area="governance" kind="governance_body" objectKey={b.id} />}
              </li>
            ))}
          </ul>
          {archivedCount > 0 && (
            <button
              type="button"
              className="touch-44 self-start text-[12.5px] text-accent underline"
              aria-pressed={showArchived}
              onClick={() => setShowArchived(!showArchived)}
              data-testid="organi-mostra-archiviati"
            >
              {showArchived ? t("bodies.archive.hide") : t("bodies.archive.show", { count: archivedCount })}
            </button>
          )}
        </section>

        {/* Il registro viene dopo le sedute: prima ciò che sta per succedere, poi ciò che è cambiato. */}
        <LatestChanges area="governance" enabled={canNew} />
      </div>
    </>
  );
}

/** Le decisioni che l'organo ha preso fuori seduta e che aspettano la ratifica (sola lettura: si ratifica in seduta). */
export function DaRatificare({ bodyId, cab = false }: { bodyId: string; cab?: boolean }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["to-ratify", bodyId, cab],
    queryFn: () => (cab ? waiversApi.cabToRatify(bodyId) : waiversApi.toRatify(bodyId)),
  });
  const items = q.data?.items ?? [];
  if (q.error) return <ErrorNote error={q.error} />;
  if (q.isPending || items.length === 0) return null;
  return (
    <section
      className="mt-2 flex flex-col gap-1 border-l-2 border-accent pl-3"
      aria-label={t("waivers.ratifica.title", { count: items.length })}
      data-testid="organo-da-ratificare"
    >
      <h3 className="m-0 text-[13px] font-semibold">{t("waivers.ratifica.title", { count: items.length })}</h3>
      <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
        {items.map((it) => (
          <li key={it.element_id} className="flex flex-wrap gap-x-2">
            <span className="font-mono text-[12.5px]">
              {it.numbers.length ? it.numbers.join(", ") : it.element_key}
            </span>
            {cab ? (
              <Link to="/e/$key" params={{ key: it.element_key }}>
                {it.element_title}
              </Link>
            ) : (
              <span>{it.subject || it.element_title}</span>
            )}
            <span className="text-muted">
              {it.steps
                .map((s) => t("waivers.ratifica.by", { name: s.decided_by, date: fmtDate(s.decided_at) }))
                .join("; ")}
            </span>
          </li>
        ))}
      </ul>
      <p className="m-0 text-[12.5px] text-muted">{t("waivers.ratifica.hint")}</p>
    </section>
  );
}
