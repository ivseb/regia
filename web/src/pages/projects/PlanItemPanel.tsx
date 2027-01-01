// Le viste della parte condividono la stessa voce e gli stessi aggiornamenti.
// Chi ha can_edit modifica il piano. Chi ha can_update può aggiornare date e avanzamento.
import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { SupplierPanel } from "./SupplierPanel";
import { RemovalAsked } from "./ChangeScope";
import { useConflictText } from "./shared";
import { ConfirmStep } from "../../components/ConfirmStep";
import { PartPanel } from "./ProjectPart";
import { PartAccounts, PartHeadline, PartRisks, PartTimeline } from "./PartDashboard";
import { projectKeys, projectsApi } from "../../api/projectsApi";
import { DatesRow } from "./PlanItemDates";
import { PlanItemData } from "./PlanItemData";
import { PartWorkItems } from "./PartWorkItems";
import { DeclaredProgress } from "./PlanItemProgress";
import { Dependencies } from "./PlanItemDependencies";

/** Le viste del work package (la parte del progetto): il cruscotto, il piano, i conti, i dati. Senza vista: tutto. */
export type PartView = "parte" | "piano" | "conti" | "dati";

export function PlanItemPanel({ refKey, view }: { refKey: string; view?: PartView }) {
  const t = useT();
  const conflictText = useConflictText();
  const qc = useQueryClient();
  const navigate = useNavigate();
  // La fase dell'elemento nella chiave: un passaggio dalla testata («Coinvolgi il team», «Avvia») ricarica la voce.
  const phase = useQuery({ queryKey: ["element", refKey], queryFn: () => api.element(refKey) }).data?.element.state;
  const q = useQuery({ queryKey: [...projectKeys.item(refKey), phase], queryFn: () => projectsApi.item(refKey) });
  const item = q.data;
  const plan = useQuery({
    queryKey: projectKeys.plan(item?.project.key ?? ""),
    queryFn: () => projectsApi.plan(item!.project.key),
    enabled: !!item,
  });
  const [err, setErr] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);

  if (q.error) return <ErrorNote error={q.error} />;
  if (!item) return <Loading className="text-muted" />;

  const refresh = async () => {
    await Promise.all([
      qc.invalidateQueries({ queryKey: projectKeys.item(refKey) }),
      qc.invalidateQueries({ queryKey: projectKeys.item(item.id) }),
      qc.invalidateQueries({ queryKey: projectKeys.plan(item.project.key) }),
      qc.invalidateQueries({ queryKey: projectKeys.overview(item.project.key) }),
      qc.invalidateQueries({ queryKey: ["plan-item-progress", item.id] }),
      qc.invalidateQueries({ queryKey: ["element", refKey] }),
    ]);
  };
  /** Esegue un'azione e ricarica; l'errore del server resta in vista. */
  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    setErr(null);
    try {
      await fn();
      await refresh();
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };

  const siblings = plan.data?.items ?? [];
  const phases = plan.data?.phases ?? [];
  const canEdit = item.can_edit;
  const activities = siblings.filter((x) => x.kind === "plan_activity" && x.parent_id === item.id);
  const milestones = siblings.filter((x) => x.kind === "milestone" && x.parent_id === item.id);
  // Chi segue la parte la pianifica (attività, milestone, stima) anche senza pianificare il progetto.
  const canPart = canEdit || item.can_plan_part;
  const wp = item.kind === "work_package";
  // Il work package si legge per viste; attività e milestone restano in una pagina sola.
  const on = (v: PartView) => !wp || !view || view === v;

  // L'epic nasce all'accettazione (regola del processo del work package): prima non si crea a mano.
  const accepted = item.state_category === "in_progress" || item.state_category === "done";
  const aw = item.awaiting;
  const who = aw ? aw.who.join(", ") : "";
  const canDates = canEdit || item.can_update;

  // Cosa succede davvero (DeleteItem): le attività vanno con il work package, le dipendenze si tolgono; epic, SAL e
  // deliverable non si cancellano; una voce della baseline tolta è uno scostamento di perimetro.
  const removeQuestion = [
    t("projects.manageables.remove.ask", { title: item.title }),
    activities.length > 0 && t("projects.manageables.remove.activities", { count: activities.length }),
    (item.deps.length > 0 || siblings.some((x) => x.deps.some((d) => d.id === item.id))) &&
      t("projects.manageables.remove.deps"),
    wp && item.epics.length > 0 && t("projects.manageables.remove.epics", { count: item.epics.length }),
    wp && (item.deliverables > 0 || !!item.supplier_id) && t("projects.manageables.remove.supplier"),
    t(item.in_baseline ? "projects.manageables.remove.baseline" : "projects.manageables.remove.final"),
  ]
    .filter(Boolean)
    .join(" ");
  return (
    <div className="flex max-w-[1000px] flex-col gap-8">
      {wp && aw && on("parte") && (
        <p
          role="status"
          className="m-0 flex max-w-3xl flex-col gap-1 border-l-[3px] border-accent bg-sel/40 px-3 py-2"
          data-testid="wp-in-attesa"
        >
          <span className="font-semibold">
            {who && aw.team
              ? t("work.done.wp.awaitingWhoTeam", { who, team: aw.team })
              : who
                ? t("work.done.wp.awaitingWho", { who })
                : aw.team
                  ? t("work.done.wp.awaitingTeam", { team: aw.team })
                  : t("work.done.wp.awaitingAnyone")}
          </span>
          <span className="text-[12.5px] text-muted">
            {t("work.done.wp.awaitingHint", { state: item.state })}
            {item.delivery_mode === "agile" ? ` ${t("work.done.wp.awaitingEpic")}` : ""}
          </span>
        </p>
      )}
      <RemovalAsked changeKey={item.removal_asked} long />
      {wp && view === "parte" && <PartHeadline item={item} milestones={milestones} />}
      {wp && view === "piano" && <PartTimeline item={item} activities={activities} milestones={milestones} />}
      {wp && view === "piano" && (canDates || item.start || item.end) && (
        <section className="flex flex-col" aria-label={t("projects.cruscotto.dates.title")}>
          <SectionTitle>{t("projects.cruscotto.dates.title")}</SectionTitle>
          {canDates && !item.start && !item.end && (
            <p className="m-0 mb-1 max-w-3xl text-[12.5px] text-muted">{t("projects.cruscotto.time.noDates")}</p>
          )}
          <DatesRow item={item} busy={busy} onSave={(a, b) => run(() => projectsApi.schedule(item.id, a, b))} />
          {canEdit && item.in_baseline && (
            <p className="m-0 mt-2 max-w-3xl text-[12.5px] text-muted" data-testid="parte-variazione">
              {t("projects.cruscotto.change.hint")}{" "}
              <Link to="/e/$key" params={{ key: item.project.key }} search={{ tab: "plan" }} className="text-accent">
                {t("projects.cruscotto.change.go")}
              </Link>
            </p>
          )}
        </section>
      )}
      {on("dati") && (
        <PlanItemData
          item={item}
          busy={busy}
          run={run}
          phases={phases}
          siblings={siblings}
          canPart={canPart}
          splitView={!!view}
        />
      )}

      {wp && on("parte") && (item.conflicts?.length ?? 0) > 0 && (
        <section
          className="flex flex-col gap-2 border-l-2 border-flag pl-3"
          aria-label={t("projects.fornitori.conflict.itemTitle")}
          data-testid="wp-conflitti"
        >
          <h3 className="label m-0 text-flag">
            <span aria-hidden="true">▲ </span>
            {t("projects.fornitori.conflict.itemTitle")}
          </h3>
          <ul className="m-0 flex list-none flex-col gap-1 p-0">
            {item.conflicts!.map((c) => (
              <li key={c.item_id + c.application_id}>
                {conflictText(c)}
                {c.work_package && !c.restricted && (
                  <>
                    {" · "}
                    <Link
                      to="/e/$key"
                      params={{ key: c.work_package.key }}
                      className="font-mono text-[11.5px] text-accent no-underline hover:underline"
                    >
                      {c.work_package.key}
                    </Link>
                  </>
                )}
              </li>
            ))}
          </ul>
        </section>
      )}

      {wp && (
        <PartPanel
          item={item}
          milestones={milestones}
          busy={busy}
          run={run}
          show={
            !view
              ? undefined
              : view === "parte"
                ? ["chi"]
                : view === "conti"
                  ? ["conti"]
                  : view === "piano"
                    ? ["milestone"]
                    : []
          }
        />
      )}
      {wp && view === "conti" && <PartAccounts item={item} />}

      {wp && view === "piano" && item.delivery_mode !== "supplier" && (
        <SupplierPanel itemId={item.id} projectKey={item.project.key} only="deliverables" />
      )}
      {wp && on("dati") && item.delivery_mode === "supplier" && (
        <SupplierPanel itemId={item.id} projectKey={item.project.key} />
      )}
      {wp && on("piano") && (
        <PartWorkItems
          item={item}
          busy={busy}
          run={run}
          activities={activities}
          canPart={canPart}
          accepted={accepted}
        />
      )}

      {on("parte") && (item.kind === "plan_activity" || (wp && item.epics.length === 0 && activities.length === 0)) && (
        // Con un fornitore una sola strada per l'avanzamento: «Dichiara un SAL» nel pannello Fornitore.
        <DeclaredProgress
          item={item}
          busy={busy}
          canRecord={item.can_update && (!wp || accepted)}
          viaClaims={wp && item.delivery_mode === "supplier" && !!item.supplier_id}
          onRecord={(p, n) => run(() => projectsApi.recordProgress(item.id, p, n))}
        />
      )}

      {wp && view === "parte" && <PartRisks item={item} />}

      {on("piano") && (
        <Dependencies
          item={item}
          others={siblings.filter((x) => x.id !== item.id)}
          busy={busy}
          onSave={(deps) =>
            run(() =>
              projectsApi.setDeps(
                item.id,
                deps.map((d) => ({ ref: d.id, kind: d.kind, lag: d.lag })),
              ),
            )
          }
        />
      )}

      {canEdit && !item.removal_asked && on("dati") && (
        <section
          className="flex max-w-3xl flex-col gap-2 border-t border-hair pt-4"
          aria-label={t("projects.manageables.remove.title")}
        >
          <ConfirmStep
            primary={false}
            className="self-start"
            label={t("projects.manageables.remove.label")}
            question={removeQuestion}
            confirmLabel={t("projects.manageables.remove.yes")}
            disabled={busy}
            testId="voce-elimina"
            onConfirm={() =>
              run(async () => {
                const asked = await projectsApi.deleteItem(item.id);
                if (asked) {
                  // Aspetta una firma: la voce resta, e qui si legge chi decide.
                  await qc.invalidateQueries({ queryKey: projectKeys.item(refKey) });
                  return;
                }
                qc.removeQueries({ queryKey: projectKeys.item(item.id) });
                qc.removeQueries({ queryKey: projectKeys.item(refKey) });
                await Promise.all([
                  qc.invalidateQueries({ queryKey: projectKeys.plan(item.project.key) }),
                  qc.invalidateQueries({ queryKey: projectKeys.overview(item.project.key) }),
                ]);
                await navigate({ to: "/e/$key", params: { key: item.project.key } });
              })
            }
          />
        </section>
      )}
      {!canPart && !item.can_update && <p className="m-0 text-[12px] text-muted">{t("projects.voci.readOnly")}</p>}
      <ErrorNote error={err} />
    </div>
  );
}
