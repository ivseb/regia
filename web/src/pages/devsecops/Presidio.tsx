import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { tr } from "../../i18n/core";
import { useMe } from "../../shell";
import { reads } from "../../lib/reads";
import { gateApi } from "../../api/gateApi";
import { pipelinesApi } from "../../api/pipelinesApi";
import { waits } from "../../lib/pipelines";
import { pathVisible } from "../../modules";
import { Loading, ErrorNote } from "../../components/ui";
import { Sezione } from "./parts";
import { useExposure } from "./ExposureBlock";
import { PipelineList, duration } from "./PipelineList";

export { duration };

export function Priority({ mine }: { mine: boolean }) {
  const me = useMe().data;
  const canVuln = reads(me?.active_tenant?.permissions ?? [], "vuln.read"),
    gate = pathVisible(me, "/devsecops/gate");
  const f = useQuery({
    queryKey: ["pannelli", "pipelines", "applications", mine],
    queryFn: () => pipelinesApi.list(mine),
    refetchInterval: 60000,
  });
  const lines = f.data?.items;
  const v = useExposure("", 0, "", "", mine, canVuln);
  const g = useQuery({
    queryKey: ["pannelli", "gate-summary"],
    queryFn: () => gateApi.decisions({ offset: 0, limit: 1 }),
    enabled: gate,
    refetchInterval: 60000,
  });
  // Finché nessuna pipeline racconta niente i contatori sarebbero tutti a zero: la pagina dice già come cominciare.
  const quiet =
    lines?.length === 0 &&
    (!canVuln || (!!v.data && v.data.open + v.data.accepted === 0)) &&
    (!gate || g.data?.page?.blocks === 0);
  if (quiet) return null;
  const style =
    "flex min-w-0 grow basis-52 flex-col border-l-2 border-rule py-1 pl-3 text-fg no-underline hover:bg-sel";
  return (
    <section aria-label={tr("oversight.work")} data-testid="presidio" className="flex flex-wrap gap-4">
      <Link to="/devsecops/pipeline" search={{ wait: "broken", mine: mine || undefined }} className={style}>
        <strong>{tr("oversight.failedService")}</strong>
        <b className="text-[24px] tabular">{lines?.filter((l) => waits(l, "broken") > 0).length ?? "—"}</b>
        <span className="text-muted">
          {tr("oversight.toReview")} · {lines?.reduce((n, l) => n + waits(l, "review"), 0) ?? "—"}
        </span>
      </Link>
      {canVuln && (
        <Link to="/devsecops/vulnerabilities" search={{ exposure: "open", mine: mine || undefined }} className={style}>
          <strong>{tr("oversight.open")}</strong>
          <b className="text-[24px] tabular">{v.data?.open ?? "—"}</b>
          <span className="text-muted">
            {tr("oversight.residual")} · {v.data?.accepted ?? "—"}
          </span>
        </Link>
      )}
      {gate && (
        <Link to="/devsecops/gate" className={style}>
          <strong>{tr("oversight.blocked")}</strong>
          <b className="text-[24px] tabular">{g.data?.page?.blocks ?? "—"}</b>
          <span className="text-muted">{tr(mine ? "oversight.gateNote" : "oversight.gate")}</span>
        </Link>
      )}
      <ErrorNote error={f.error || v.error || g.error} />
    </section>
  );
}

export function DependencyPath({ application }: { application: string }) {
  const me = useMe().data;
  const [expanded, set] = useState(false);
  return (
    <div data-testid="journey-links" className="flex min-w-0 flex-col gap-3">
      <div className="flex flex-wrap items-center gap-3">
        {pathVisible(me, "/devsecops/pipeline") && (
          <button type="button" className="btn" onClick={() => set(!expanded)} aria-expanded={expanded}>
            {tr("oversight.historyBtn")}
          </button>
        )}
        {pathVisible(me, "/devsecops/gate") && (
          <Link to="/e/$key" params={{ key: application }} search={{ tab: "gate" }}>
            {tr("oversight.gate")}
          </Link>
        )}
        {pathVisible(me, "/devsecops/metrics") && (
          <Link to="/devsecops/metrics" search={{ scope: "application", subject: application }}>
            {tr("oversight.metric")}
          </Link>
        )}
      </div>
      {expanded && <PipelineList application={application} />}
    </div>
  );
}

export function Delivery({ application = "", team = "" }: { application?: string; team?: string }) {
  const q = useQuery({
    queryKey: ["pannelli", "delivery", application, team],
    queryFn: () => pipelinesApi.delivery(application, team),
  });
  const d = q.data;
  const rows = d
    ? [
        [
          tr("oversight.rework"),
          d.successful
            ? d.reworked + " / " + d.successful + " · " + ((100 * d.reworked) / d.successful).toFixed(1) + "%"
            : "—",
        ],
        [tr("oversight.episodes"), d.episodes],
        [tr("oversight.pending"), d.pending],
        [tr("oversight.restore"), duration(d.recovery_seconds)],
      ]
    : [];
  // Nessuna consegna in produzione, riuscita o fallita: non c'è ancora un'affidabilità da raccontare.
  if (d && !d.successful && !d.episodes && !d.pending) return null;
  return (
    <Sezione title={tr("oversight.delivery")} testid="delivery-summary">
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={2} />}
      <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {rows.map(([label, value]) => (
          <div key={label} className="min-w-0 border-l-2 border-rule pl-3">
            <dt>{label}</dt>
            <dd className="m-0 text-xl font-bold tabular">{value}</dd>
          </div>
        ))}
      </dl>
      <p className="m-0 max-w-[105ch] text-sm text-muted">
        {tr("oversight.method")} {tr("oversight.reworkNote")}
      </p>
    </Sezione>
  );
}
