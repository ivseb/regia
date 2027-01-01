// Schede «Work package» e «Milestone» del progetto, come tabelle (sul telefono, schede), con le date
// della baseline in vigore e lo scostamento calcolato dal server.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { projectKeys, projectsApi, type DeliveryMode, type PlanItem, type ProjectPlan } from "../../api/projectsApi";
import { EmptyState } from "../../components/emptyState";
import { Select } from "../../components/select";
import { ErrorNote, Loading, date, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { PartsSummary } from "./ProjectPart";
import { UnlockedBudget } from "./UnlockedBudget";
import { RemovalAsked } from "./ChangeScope";
import { ConflictChip, ItemLink, PendingChip, ProgressBar, useConflictText } from "./shared";

function usePlan(refKey: string) {
  return useQuery({ queryKey: projectKeys.plan(refKey), queryFn: () => projectsApi.plan(refKey) });
}

function range(i: { start: string | null; end: string | null }, none: string): string {
  if (i.start && i.end && i.start !== i.end) return `${date(i.start)} – ${date(i.end)}`;
  return i.end || i.start ? date(i.end ?? i.start) : none;
}

/** Date della baseline con lo scostamento della fine («+3 g»); «nuova» se la voce è nata dopo. */
function BaselineCell({ i, hasBaseline }: { i: PlanItem; hasBaseline: boolean }) {
  const t = useT();
  const none = t("projects.common.none");
  if (!hasBaseline) return <span className="text-muted">{none}</span>;
  if (!i.in_baseline) return <span className="text-muted">{t("projects.baseline.newItem")}</span>;
  const v = i.variance_days;
  return (
    <span className="tabular whitespace-nowrap">
      {range({ start: i.baseline_start, end: i.baseline_end }, none)}
      {v != null && v !== 0 && (
        <span className={`ml-2 font-semibold ${v > 0 ? "text-danger" : "text-muted"}`}>
          {t("projects.baseline.shift", { sign: v > 0 ? "+" : "−", count: Math.abs(v) })}
        </span>
      )}
    </span>
  );
}

const th = "label border-b-2 border-rule px-2 py-2 text-left font-semibold text-muted";
const td = "border-b border-hair px-2 py-2 align-top";

/**
 * Il passo che manca a un work package per far lavorare chi lo realizza, con dove si fa: lo stesso
 * percorso del processo di partenza (work_package_standard.json) e del pannello della voce
 * (PlanItemPanel.tsx). Il work package si apre sulla scheda «Dettagli», dove ci sono le azioni.
 */
function NextStep({ i, activities }: { i: PlanItem; activities: number }) {
  const t = useT();
  const link = (text: string, to = i.key) => (
    <Link to="/e/$key" params={{ key: to }} className="text-accent underline">
      {text}
    </Link>
  );
  if (i.state_category === "done" || i.state_category === "cancelled")
    return <span className="text-muted">{t("projects.common.none")}</span>;
  if (!i.delivery_mode) return link(t("projects.tables.next.chooseMode"));
  if (i.delivery_mode === "supplier")
    return i.supplier_id ? link(t("projects.tables.next.claims")) : link(t("projects.tables.next.chooseSupplier"));
  if (i.delivery_mode === "waterfall")
    return activities > 0
      ? link(t("projects.tables.next.activities", { count: activities }))
      : link(t("projects.tables.next.addActivities"));
  // Agile: il lavoro si fa sull'epic della board del team, dopo che il team ha accettato.
  if (i.epics.length > 0) return link(t("projects.tables.next.board", { key: i.epics[0].key }), i.epics[0].key);
  if (!i.team_id && !i.assignee_id) return link(t("projects.tables.next.chooseTeam"));
  if (i.state_category === "todo") {
    return i.offer === "proposed" ? (
      <span className="text-muted">{t("projects.tables.next.waiting", { who: i.team ?? i.assignee ?? "" })}</span>
    ) : (
      link(t("projects.tables.next.involve"))
    );
  }
  return link(t("projects.tables.next.createEpic"));
}

/** «Aggiungi un work package» direttamente dalla scheda: nome e modo di consegna; il resto nel suo pannello. */
function AddWorkPackage({ refKey }: { refKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const [title, setTitle] = useState("");
  const [mode, setMode] = useState<DeliveryMode>("agile");
  const add = useSingleSubmission({
    mutationFn: () =>
      projectsApi.createItem(refKey, { kind: "work_package", title: title.trim(), delivery_mode: mode }),
    onSuccess: () => {
      setTitle("");
      qc.invalidateQueries({ queryKey: projectKeys.plan(refKey) });
      qc.invalidateQueries({ queryKey: projectKeys.overview(refKey) });
    },
  });
  return (
    <form
      className="flex flex-col gap-2 border-t border-hair pt-4"
      aria-label={t("projects.tables.wpAdd")}
      onSubmit={(e) => {
        e.preventDefault();
        if (title.trim()) add.mutate();
      }}
    >
      <h3 className="label m-0 text-muted">{t("projects.tables.wpAdd")}</h3>
      <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
        <label className="flex min-w-0 flex-1 flex-col gap-1">
          <span className="text-[12.5px] text-muted">{t("projects.tables.wpAddTitle")}</span>
          <input className="field" value={title} onChange={(e) => setTitle(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1 sm:w-48">
          <span className="text-[12.5px] text-muted">{t("projects.tables.wpAddMode")}</span>
          <Select value={mode} onChange={(e) => setMode(e.target.value as DeliveryMode)}>
            <option value="agile">{t("projects.common.mode.agile")}</option>
            <option value="waterfall">{t("projects.common.mode.waterfall")}</option>
            <option value="supplier">{t("projects.common.mode.supplier")}</option>
          </Select>
        </label>
        <button className="btn btn-primary touch-44" disabled={!title.trim() || add.isPending}>
          {t("projects.tables.wpAddButton")}
        </button>
      </div>
      <ErrorNote error={add.error} />
    </form>
  );
}

/** In testa alla scheda, finché ci sono parti da accettare: come un work package diventa lavoro. */
function WorkPackagesHow() {
  const t = useT();
  return (
    <div className="flex max-w-3xl flex-col gap-1 border-l-2 border-accent pl-3 text-[13px]" data-testid="wp-come">
      <p className="m-0">{t("projects.tables.wpHow")}</p>
    </div>
  );
}

export function WorkPackagesTab({ refKey }: { refKey: string }) {
  const t = useT();
  const conflictText = useConflictText();
  const q = usePlan(refKey);
  const [mode, setMode] = useState<"" | DeliveryMode>("");
  if (q.error) return <ErrorNote error={q.error} />;
  if (!q.data) return <Loading className="m-0 text-muted" />;
  const plan: ProjectPlan = q.data;
  const all = plan.items.filter((i) => i.kind === "work_package");
  if (all.length === 0)
    return (
      <div className="flex flex-col gap-4">
        <WorkPackagesHow />
        <EmptyState title={t("projects.tables.wpEmptyTitle")} text={t("projects.tables.wpEmptyText")} />
        {plan.can_edit && <AddWorkPackage refKey={refKey} />}
      </div>
    );
  const acts = new Map<string, number>();
  for (const x of plan.items)
    if (x.kind === "plan_activity" && x.parent_id) acts.set(x.parent_id, (acts.get(x.parent_id) ?? 0) + 1);
  const phase = new Map(plan.phases.map((p) => [p.id, p.name]));
  const items = all.filter((i) => !mode || i.delivery_mode === mode);
  const none = t("projects.common.none");
  const owner = (i: PlanItem) => [i.team, i.assignee, i.supplier].filter(Boolean).join(" · ") || none;
  const modeOf = (i: PlanItem) => (i.delivery_mode ? t(`projects.common.mode.${i.delivery_mode}`) : none);
  return (
    <div className="flex flex-col gap-4">
      {all.some((i) => i.state_category === "todo") && <WorkPackagesHow />}
      <PartsSummary refKey={refKey} />
      <UnlockedBudget refKey={refKey} />
      <div className="flex max-w-xs flex-col gap-1">
        <label className="label text-muted" htmlFor="wp-mode">
          {t("projects.tables.filterMode")}
        </label>
        <Select id="wp-mode" value={mode} onChange={(e) => setMode(e.target.value as "" | DeliveryMode)}>
          <option value="">{t("projects.tables.allModes")}</option>
          <option value="agile">{t("projects.common.mode.agile")}</option>
          <option value="waterfall">{t("projects.common.mode.waterfall")}</option>
          <option value="supplier">{t("projects.common.mode.supplier")}</option>
        </Select>
      </div>
      {items.length === 0 && <p className="m-0 text-muted">{t("projects.tables.noMatch")}</p>}
      {items.length > 0 && (
        <>
          {/* La colonna centrale è stretta accanto al pannello laterale: la tabella scorre qui dentro invece di finirci sotto. */}
          <div className="hidden min-w-0 overflow-x-auto md:block">
            <table className="w-full border-collapse text-[13px]" aria-label={t("projects.tables.wpList")}>
              <thead>
                <tr>
                  <th className={th}>{t("projects.tables.title")}</th>
                  <th className={th}>{t("projects.tables.phase")}</th>
                  <th className={th}>{t("projects.tables.mode")}</th>
                  <th className={th}>{t("projects.tables.owner")}</th>
                  <th className={th}>{t("projects.tables.progress")}</th>
                  <th className={th}>{t("projects.tables.planned")}</th>
                  <th className={th}>{t("projects.tables.baseline")}</th>
                  <th className={th}>{t("projects.tables.state")}</th>
                </tr>
              </thead>
              <tbody>
                {items.map((i) => (
                  <tr key={i.id}>
                    <td className={`${td} min-w-[200px]`}>
                      <ItemLink itemKey={i.key} title={i.title} className="font-semibold" />
                      <span className="block text-[12.5px]">
                        <span className="text-muted">{t("projects.tables.next.column")}: </span>
                        <NextStep i={i} activities={acts.get(i.id) ?? 0} />
                      </span>
                      {/* SAL da accettare e conflitti sull'applicazione: sotto il titolo, così la tabella sta nella colonna. */}
                      {(i.claims_pending > 0 || (i.conflicts?.length ?? 0) > 0) && (
                        <span className="mt-1 flex flex-wrap gap-1.5">
                          <PendingChip count={i.claims_pending} />
                          <ConflictChip conflicts={i.conflicts ?? []} />
                          <RemovalAsked changeKey={i.removal_asked} />
                          <RemovalAsked changeKey={i.removal_asked} />
                        </span>
                      )}
                    </td>
                    <td className={td}>{(i.phase_id && phase.get(i.phase_id)) || t("projects.common.noPhase")}</td>
                    <td className={td}>{modeOf(i)}</td>
                    <td className={td}>{owner(i)}</td>
                    <td className={`${td} min-w-[110px]`}>
                      <div className="flex items-center gap-2">
                        <ProgressBar percent={i.progress} />
                        <span className="tabular w-9 shrink-0 text-right">{Math.round(i.progress)}%</span>
                      </div>
                    </td>
                    <td className={`${td} tabular whitespace-nowrap`}>{range(i, none)}</td>
                    <td className={td}>
                      <BaselineCell i={i} hasBaseline={plan.baseline != null} />
                    </td>
                    <td className={td}>{i.state}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <ul className="m-0 flex list-none flex-col p-0 md:hidden" aria-label={t("projects.tables.wpList")}>
            {items.map((i) => (
              <li key={i.id} className="flex flex-col gap-1.5 border-b border-hair py-3">
                <div className="flex items-baseline justify-between gap-3">
                  <ItemLink itemKey={i.key} />
                  <span className="text-[12.5px] text-muted">{i.state}</span>
                </div>
                <span className="font-semibold">{i.title}</span>
                <span className="text-[12.5px]">
                  {t("projects.tables.next.column")}: <NextStep i={i} activities={acts.get(i.id) ?? 0} />
                </span>
                <span className="text-[12.5px] text-muted">
                  {modeOf(i)} · {(i.phase_id && phase.get(i.phase_id)) || t("projects.common.noPhase")} · {owner(i)}
                </span>
                <div className="flex items-center gap-2">
                  <ProgressBar percent={i.progress} />
                  <span className="tabular w-9 shrink-0 text-right text-[12.5px]">{Math.round(i.progress)}%</span>
                </div>
                <span className="tabular text-[12.5px]">
                  {t("projects.tables.planned")}: {range(i, none)} · {t("projects.tables.baseline")}:{" "}
                  <BaselineCell i={i} hasBaseline={plan.baseline != null} />
                </span>
                {(i.claims_pending > 0 || (i.conflicts?.length ?? 0) > 0) && (
                  <span className="flex flex-wrap items-center gap-1.5">
                    <PendingChip count={i.claims_pending} />
                    <ConflictChip conflicts={i.conflicts ?? []} />
                  </span>
                )}
                {i.conflicts?.map((c) => (
                  <span key={c.item_id + c.application_id} className="text-[12px] text-flag">
                    {conflictText(c)}
                  </span>
                ))}
              </li>
            ))}
          </ul>
        </>
      )}
      {plan.can_edit && <AddWorkPackage refKey={refKey} />}
    </div>
  );
}

export function MilestonesTab({ refKey }: { refKey: string }) {
  const t = useT();
  const q = usePlan(refKey);
  const ov = useQuery({ queryKey: projectKeys.overview(refKey), queryFn: () => projectsApi.overview(refKey) });
  if (q.error) return <ErrorNote error={q.error} />;
  if (!q.data) return <Loading className="m-0 text-muted" />;
  const items = q.data.items.filter((i) => i.kind === "milestone");
  if (items.length === 0)
    return q.data.can_edit ? (
      <EmptyState
        title={t("projects.tables.msEmptyTitle")}
        text={t("projects.tables.msEmptyText")}
        action={
          <Link
            to="/e/$key"
            params={{ key: refKey }}
            search={{ tab: "plan" }}
            className="btn btn-primary touch-44 no-underline"
            data-testid="ms-apri-piano"
          >
            {t("projects.milestonesTable.openPlan")}
          </Link>
        }
      />
    ) : (
      <p className="m-0 text-muted">{t("projects.tables.msEmptyTitle")}</p>
    );
  const phase = new Map(q.data.phases.map((p) => [p.id, p.name]));
  const none = t("projects.common.none");
  // Il ritardo lo dice il server (stessa funzione della Panoramica): qui si legge.
  const late = new Map((ov.data?.numbers.late ?? []).map((l) => [l.id, l.days_late]));
  const delay = (i: PlanItem) => {
    const d = late.get(i.id);
    return d && d > 0 ? (
      <span className="font-semibold text-danger">{t("projects.common.daysLate", { count: d })}</span>
    ) : (
      <span className="text-muted">{i.state_category === "done" ? none : t("projects.tables.onTime")}</span>
    );
  };
  const ph = (i: PlanItem) => (i.phase_id && phase.get(i.phase_id)) || t("projects.common.noPhase");
  return (
    <div className="flex flex-col gap-4">
      <table className="hidden w-full border-collapse text-[13px] md:table" aria-label={t("projects.tables.msList")}>
        <thead>
          <tr>
            <th className={th}>{t("projects.tables.key")}</th>
            <th className={th}>{t("projects.tables.title")}</th>
            <th className={th}>{t("projects.tables.phase")}</th>
            <th className={th}>{t("projects.tables.date")}</th>
            <th className={th}>{t("projects.tables.baseline")}</th>
            <th className={th}>{t("projects.tables.state")}</th>
            <th className={th}>{t("projects.tables.late")}</th>
          </tr>
        </thead>
        <tbody>
          {items.map((i) => (
            <tr key={i.id}>
              <td className={td}>
                <ItemLink itemKey={i.key} />
              </td>
              <td className={`${td} font-semibold`}>{i.title}</td>
              <td className={td}>{ph(i)}</td>
              <td className={`${td} tabular whitespace-nowrap`}>{i.end || i.start ? date(i.end ?? i.start) : none}</td>
              <td className={td}>
                <BaselineCell i={i} hasBaseline={q.data.baseline != null} />
              </td>
              <td className={td}>{i.state}</td>
              <td className={td}>{delay(i)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <ul className="m-0 flex list-none flex-col p-0 md:hidden" aria-label={t("projects.tables.msList")}>
        {items.map((i) => (
          <li key={i.id} className="flex flex-col gap-1 border-b border-hair py-3">
            <div className="flex items-baseline justify-between gap-3">
              <ItemLink itemKey={i.key} />
              <span className="text-[12.5px] text-muted">{i.state}</span>
            </div>
            <span className="font-semibold">{i.title}</span>
            <span className="text-[12.5px] text-muted">{ph(i)}</span>
            <span className="tabular text-[12.5px]">
              {i.end || i.start ? date(i.end ?? i.start) : none} · {delay(i)}
            </span>
            {q.data.baseline && (
              <span className="text-[12.5px]">
                {t("projects.tables.baseline")}: <BaselineCell i={i} hasBaseline />
              </span>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}
