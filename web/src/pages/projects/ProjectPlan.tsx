// La scheda e la pagina intera condividono zoom, baseline e aggiornamento del piano.
// Sul telefono le voci sono in sola lettura, raggruppate per fase.
import { PlanScenario } from "./PlanScenario";
import { takeRemedy, remedyTarget } from "../../components/Remedy";
import { useEffect, useState } from "react";
import { Link, useParams } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { projectKeys, projectsApi, type ProjectPlan } from "../../api/projectsApi";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { ZoomSwitch, useNarrow, type Zoom } from "../../components/timeline";
import { BaselinePanel } from "./ProjectBaseline";
import { ConfirmStep } from "../../components/ConfirmStep";
import { CrossDepsPanel } from "./CrossDeps";
import { PhasesPanel } from "./PhaseControls";
import { PhoneItems, PhoneRows } from "./PlanMobile";
import { Gantt } from "./ProjectGantt";

export function ProjectPlanTab({ refKey }: { refKey: string }) {
  const plan = useQuery({ queryKey: projectKeys.plan(refKey), queryFn: () => projectsApi.plan(refKey) });
  useEffect(() => {
    if (!plan.data) return;
    const target = takeRemedy("project_gate");
    if (!target || !target.target?.startsWith(refKey + "/")) return;
    // Il piano può arrivare dopo il cambio di scheda. Si legge la fase, senza attivare il pulsante.
    const element = remedyTarget(target);
    if (element instanceof HTMLElement) {
      element.focus({ preventScroll: true });
      element.scrollIntoView({ block: "center" });
    }
  }, [plan.data, refKey]);
  if (plan.isPending) return <Loading className="text-muted" />;
  if (plan.error) return <ErrorNote error={plan.error} />;
  return <PlanView plan={plan.data} refKey={refKey} />;
}

export function ProjectPlanPage({ projectKey }: { projectKey: string }) {
  const t = useT();
  const plan = useQuery({ queryKey: projectKeys.plan(projectKey), queryFn: () => projectsApi.plan(projectKey) });
  if (plan.isPending) return <Loading className="p-8 text-muted" />;
  if (plan.error)
    return (
      <div className="p-8">
        <ErrorNote error={plan.error} />
      </div>
    );
  const p = plan.data;
  return (
    <>
      <PageHeader
        path={t("projects.piano.path", { key: p.project.key })}
        title={p.project.title}
        actions={
          <Link to="/e/$key" params={{ key: p.project.key }} className="btn">
            {t("projects.piano.openProject")}
          </Link>
        }
      />
      <div className="flex flex-col gap-4 px-4 pb-10 md:px-7">
        <PlanView plan={p} refKey={projectKey} />
      </div>
    </>
  );
}

/** Rotta /projects/$key/plan: il piano a tutta pagina. */
export function ProjectPlanRoute() {
  const { key } = useParams({ strict: false }) as { key: string };
  return <ProjectPlanPage key={key} projectKey={key} />;
}

function PlanView({ plan, refKey }: { plan: ProjectPlan; refKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const narrow = useNarrow();
  const [zoom, setZoom] = useState<Zoom>("settimane");
  const [err, setErr] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const [showBaseline, setShowBaseline] = useState(true);

  const invalidate = async () => {
    await qc.invalidateQueries({ queryKey: projectKeys.plan(refKey) });
    qc.invalidateQueries({ queryKey: projectKeys.overview(refKey) });
    // Uno spostamento oltre le tolleranze apre una change request.
    qc.invalidateQueries({ queryKey: projectKeys.changeRequests(refKey) });
  };
  /** Esegue un'azione sul server, poi ricarica il piano; l'errore si mostra sotto il Gantt. */
  const run = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    setErr(null);
    try {
      await fn();
    } catch (e) {
      setErr(e);
    } finally {
      await invalidate();
      setBusy(false);
    }
  };

  const undated = plan.items.filter((i) => !i.start && i.state_category !== "cancelled").length;
  const canEdit = plan.can_edit && !narrow;
  // «Fasi e cancelli» in cima; sul telefono le voci stanno sotto la loro fase, una lista sola.
  const phone = narrow ? <PhoneRows plan={plan} /> : null;
  return (
    <div className="flex flex-col gap-4">
      <PlanScenario key={refKey} plan={plan} refKey={refKey} invalidate={invalidate} />
      <PhasesPanel
        phases={plan.phases}
        refKey={refKey}
        canEdit={plan.can_edit}
        run={run}
        busy={busy}
        always={narrow && plan.phases.length > 0}
        extra={narrow ? (ph) => <PhoneItems plan={plan} phaseId={ph.id} /> : undefined}
      />
      {narrow && plan.phases.length > 0 && phone}
      <div className="flex flex-wrap items-center gap-2">
        {!narrow && <ZoomSwitch value={zoom} options={["giorni", "settimane", "mesi"]} onChange={setZoom} />}
        {!narrow && plan.baseline && (
          <label className="flex items-center gap-1.5 text-[13px]">
            <input
              type="checkbox"
              className="size-5 accent-[var(--accent)]"
              checked={showBaseline}
              onChange={(e) => setShowBaseline(e.target.checked)}
            />
            {t("projects.baseline.show", { number: plan.baseline.number })}
          </label>
        )}
        {plan.can_edit && undated > 0 && !narrow && (
          <ConfirmStep
            className="ml-auto"
            testId="piano-auto"
            label={t("projects.piano.autoPlan", { count: undated })}
            question={t("projects.governance.autoPlan.question", { count: undated })}
            confirmLabel={t("projects.governance.autoPlan.go")}
            disabled={busy}
            onConfirm={() => void run(() => projectsApi.autoPlan(refKey))}
          />
        )}
      </div>
      <ErrorNote error={err} />
      {narrow ? (
        (plan.phases.length === 0 || plan.items.length === 0) && <PhoneItems plan={plan} phaseId={null} />
      ) : (
        <Gantt
          plan={plan}
          refKey={refKey}
          zoom={zoom}
          canEdit={canEdit}
          busy={busy}
          run={run}
          showBaseline={showBaseline && plan.baseline != null}
        />
      )}
      <CrossDepsPanel plan={plan} refKey={refKey} run={run} busy={busy} />
      <BaselinePanel plan={plan} refKey={refKey} />
    </div>
  );
}
