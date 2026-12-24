// Pagina di un rilascio (/releases/$id): gli elementi che contiene, cioè i commit dello stesso servizio fra il rilascio
// precedente nello stesso ambiente e questo, le note, da dove arriva e che cosa dice il gate. Con lo stesso indirizzo si
// apre il rilascio pianificato (id del piano).
import { ScopeSummary } from "../../components/Scope";
import { environmentName } from "../../components/environments";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { GateDelRilascio, useReleaseGate } from "./ReleaseGate";
import { detailChecks, gateCoverage } from "./releaseGateChecks";
import { releasesApi, type ReleaseDetail } from "../../api/releasesApi";
import { releaseName } from "./releaseNotes";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { crumbs } from "../../lib/crumbs";
import { CancelEntry, EntryCancelled } from "./FixRelease";
import { ReleaseChangesSection } from "./ReleaseChanges";
import { RelatedDiagrams } from "../ea/Proposal";
import { useMe } from "../../shell";
import { moduleOn } from "../../modules";
import { NextStepBox } from "./PlannedRelease";
import { ChangeLine, ScheduledWindowLine, PlanBody } from "./ReleasePlan";
import { ReleaseVerdict } from "./ReleaseVerdict";
import { Provenance } from "./ReleaseSource";
import { VersionSecurity, Arrived } from "./ReleaseSecurity";
import { Items } from "./ReleaseElements";
import { Notes } from "./ReleaseNotesSection";

export function ReleasePage({ id }: { id: string }) {
  const t = useT();
  const q = useQuery({ queryKey: ["release", id], queryFn: () => releasesApi.release(id), retry: false });
  const d = q.data;
  const me = useMe();
  const source = d?.release.change ?? d?.plan?.change;
  const planned = d?.plan && d.plan.status !== "released";
  const title = d ? releaseName(d.release.service, d.release.version) : t("releases.titolo");
  return (
    <>
      <PageHeader
        path={`${crumbs("delivery")} / ${t("releases.manage.titolo")}`}
        title={planned ? t("releases.manage.planned_title", { nome: title }) : title}
      />
      <div className="flex max-w-4xl flex-col gap-8 px-4 pb-10 md:px-7">
        <Link to="/releases" className="self-start text-[12.5px]" data-testid="tutti-i-rilasci">
          {t("releases.manage.tutti")}
        </Link>
        {q.isPending && <Loading className="m-0 text-muted" />}
        {q.error != null && <ErrorNote error={q.error} />}
        {source &&
          moduleOn(me.data, "architecture") &&
          [source.request_key, source.element_key].map((ref) => ref && <RelatedDiagrams key={ref} refKey={ref} via />)}
        {d && <ReleaseBody d={d} id={id} />}
      </div>
    </>
  );
}

function ReleaseBody({ d, id }: { d: ReleaseDetail; id: string }) {
  const t = useT();
  const r = d.release;
  const w = d.window;
  const checks = detailChecks(d);
  const coverage = gateCoverage(checks, useReleaseGate(checks));
  // Prima se si può installare, poi che cosa fare e perché il gate dice no; che cosa contiene e da dove viene seguono.
  if (d.plan && d.plan.status !== "released") {
    return (
      <>
        <ReleaseVerdict d={d} coverage={coverage} />
        <NextStepBox d={d} id={id} />
        <GateDelRilascio coverage={coverage} summary />
        <PlanBody d={d} id={id} />
        <ScopeSummary d={d} />
        <Items d={d} id={id} />
        <Notes d={d} />
      </>
    );
  }
  return (
    <>
      <ReleaseVerdict d={d} coverage={coverage} />
      <EntryCancelled d={d} />
      {d.arrived?.some((a) => !a.current && a.replaced_by) && (
        <section className="flex flex-col gap-1 border-l-4 border-flag bg-sel/30 p-3" data-testid="versione-sostituita">
          <strong>{t("testing.qa.now")}</strong>
          {d.arrived
            .filter((a) => !a.current && a.replaced_by)
            .map((a) => (
              <span key={a.environment}>
                {t("testing.qa.replaced", {
                  env: environmentName(a.environment),
                  old: r.version,
                  version: a.replaced_by!,
                  date: a.replaced_at ? date(a.replaced_at) : "—",
                })}
              </span>
            ))}
          <span className="text-muted">{t("testing.qa.history")}</span>
        </section>
      )}
      <NextStepBox d={d} id={id} />
      <GateDelRilascio coverage={coverage} summary />
      <section className="flex flex-col gap-1.5" aria-label={t("releases.dettagli")}>
        <p className="m-0 flex flex-wrap items-baseline gap-x-3 gap-y-1 text-[14px]">
          <span className={r.production ? "font-semibold" : "text-muted"}>{environmentName(r.environment)}</span>
          <span className="tabular">{date(r.at)}</span>
          {r.application && <span className="text-muted">{r.application}</span>}
          {r.manual && (
            <span
              className="border border-flag px-1.5 text-[12px] font-semibold text-flag"
              data-testid="etichetta-a-mano"
            >
              {t("releases.pianificato.manual_label")}
            </span>
          )}
        </p>
        <ScheduledWindowLine d={d} />
        <ChangeLine d={d} />
        <p className="m-0 text-[13px] text-muted" data-testid="finestra-rilascio">
          {w.from
            ? t("releases.finestra", { da: date(w.from), precedente: w.previous_version ?? "—", a: date(w.to) })
            : t("releases.window_before", { a: date(w.to) })}
        </p>
      </section>
      <Arrived d={d} />
      <ScopeSummary d={d} />
      <Items d={d} id={id} />
      <VersionSecurity d={d} />
      <ReleaseChangesSection d={d} />
      <Notes d={d} />
      <Provenance d={d} />
      <CancelEntry d={d} id={id} />
    </>
  );
}
