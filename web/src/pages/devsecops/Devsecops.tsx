import { useHistoryPage, useHistorySearch } from "../../components/HistoryPages";
// DevSecOps, fase 1 (passo 21): cosa gira in produzione per
// un asset o un'applicazione, con quali CVE, approvato da chi e per quale richiesta.
// - ProductionPanel: scheda «Produzione» dell'asset logico e «Servizi e rilasci» dell'applicazione;
// - DevsecopsConfigPage: /settings/devsecops.
// I dati arrivano dalle pipeline (API di push e connettori): Regia non esegue scansioni.
import { environmentName, needsProductionLabel } from "../../components/environments";
import { EntitySelect, Select } from "../../components/select";
import { lazy, Suspense, useState, type FormEvent, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  dsoApi,
  type CVECounts,
  type ChangeGroup,
  type CheckResult,
  type ChecksStatus,
  type Config,
  type Env,
  type KPIs,
  type Panel,
  type Release,
  type RuntimeEOL,
  type ServiceRow,
  type Trend,
} from "../../api/devsecopsApi";
import { PageHeader, useMe } from "../../shell";
import { enterpriseOn } from "../../modules";
import { ErrorNote, SectionTitle, ago, date, Loading } from "../../components/ui";
import { useNarrow } from "../../components/timeline";
import { tr } from "../../i18n/core";
import { Trans } from "../../i18n/Trans";
import { loc } from "../../i18n/format";
import { crumbs } from "../../lib/crumbs";
import { StartOperation } from "../vulnerabilities/Operations";
import { EnvironmentsAndBranches } from "../vulnerabilities/EnvironmentsAndBranches";
import { WhereApplicationRuns, type CellNote } from "./EnvironmentsMatrix";
import { ApplicationInstallations, ApplicationVersions } from "./Installations";
import { WhatPromotionBrings } from "./Promotion";
import { LinkChange } from "./FixRelease";

// Fase 3: politica della pipeline e adozione guidata, caricate a parte.
const PipelineSection = lazy(() =>
  import("../adherence/PipelineAdherence").then((m) => ({ default: m.PipelineSection })),
);
// Rilasci: chiusura con le parole chiave e sezioni della certificazione (ReleaseSettings.tsx).
const ReleaseSettingsSection = lazy(() =>
  import("./ReleaseSettings").then((m) => ({ default: m.ReleaseSettingsSection })),
);
const ServicePipelinesSection = lazy(() =>
  import("./ServicePipelines").then((m) => ({ default: m.ServicePipelinesSection })),
);
const RenovateSection = lazy(() =>
  import("../vulnerabilities/RenovateService").then((m) => ({ default: m.RenovateSection })),
);

// ---------------------------------------------------------------------
// Pezzi comuni

/** Parti da azienda (change, approvazioni, asset logici): solo con demand o GRC accesi. */
function useEnterprise(): boolean {
  return enterpriseOn(useMe().data);
}

function when(iso: string | null | undefined): string {
  return iso ? new Date(iso).toLocaleDateString(loc(), { day: "2-digit", month: "2-digit", year: "numeric" }) : "—";
}

/** Numero grande con il confronto a sette giorni (in rosso se peggiora, in verde se migliora). */
function KpiNumber({ label, t, note, i }: { label: string; t: Trend; note?: ReactNode; i?: number }) {
  const diff = t.now - t.week_ago;
  const tone = diff > 0 ? "text-danger" : diff < 0 ? "text-ok" : "text-muted";
  const delta =
    diff === 0
      ? tr("governance.devsecops.same_as_7_days_ago")
      : tr("governance.devsecops.compared_to_7_days_ago", { p: diff > 0 ? "+" : "−", p2: Math.abs(diff) });
  return (
    <div className="flex min-w-0 flex-col gap-1.5 border-l border-hair pl-3" data-i={i}>
      <span className="text-[12.5px] text-muted">{label}</span>
      <span
        className={`font-mono text-[28px] leading-none font-semibold tabular ${t.now > 0 ? "text-fg" : "text-muted"}`}
      >
        {t.now}
      </span>
      <span className={`text-[12px] tabular ${tone}`}>
        {delta} <span className="text-muted">({t.week_ago})</span>
      </span>
      {note && <span className="text-[12px] text-muted">{note}</span>}
    </div>
  );
}

function Kpis({ k }: { k: KPIs }) {
  return (
    <section aria-label={tr("governance.compliance.in_summary")} className="grid grid-cols-1 gap-3 sm:grid-cols-3">
      <KpiNumber
        i={0}
        label={tr("governance.devsecops.critical_cves_in_production")}
        t={k.critical_cves}
        note={
          <>
            {tr("governance.devsecops.still_to_fix_not_in")}
            {!!k.unscanned && (
              <>
                {" "}
                · {k.unscanned}{" "}
                {k.unscanned === 1
                  ? tr("governance.devsecops.service_without_scan")
                  : tr("governance.devsecops.services_without_scan")}{" "}
                {tr("governance.devsecops.of_that_version")}
              </>
            )}
            {!!k.third_party_critical && (
              <span className="block" data-testid="cve-terze-parti">
                {tr("governance.devsecops.cve_third_parties", { count: k.third_party_critical })}
              </span>
            )}
          </>
        }
      />
      <KpiNumber
        i={1}
        label={tr("governance.devsecops.blocking_controls_failed_or_in")}
        t={k.blocking_checks}
        note={
          <>
            {tr("governance.devsecops.services_on_production_release")}
            {!!k.no_checks && (
              <>
                {" "}
                ·{" "}
                <span data-testid="senza-esiti">{tr("governance.devsecops.no_outcomes", { count: k.no_checks })}</span>
              </>
            )}
          </>
        }
      />
      <KpiNumber
        i={2}
        label={tr("governance.devsecops.not_released_for_more_than", { stale_days: k.stale_days })}
        t={k.stale}
        note={
          <>
            <Trans
              k="governance.devsecops.of_services_on_pipeline"
              slots={{
                on: <span className="font-mono tabular text-fg">{k.on_pipeline}</span>,
                total: <span className="font-mono tabular">{k.services}</span>,
              }}
            />
          </>
        }
      />
    </section>
  );
}

/** Critiche e alte, con lo strato (immagine o applicazione) se c'è. */
function Cves({ c, layers }: { c: CVECounts | null; layers?: boolean }) {
  if (!c) return <span className="text-muted">—</span>;
  return (
    <span className="inline-flex flex-col gap-0.5">
      <span className="font-mono tabular whitespace-nowrap">
        <span className={c.critical > 0 ? "font-semibold text-danger" : ""} title={tr("governance.devsecops.critiche")}>
          {c.critical} C
        </span>
        <span className="text-muted"> · </span>
        <span className={c.high > 0 ? "font-semibold" : ""} title={tr("governance.devsecops.high_pl_2")}>
          {c.high} H
        </span>
      </span>
      {layers && !c.declared && c.critical + c.high > 0 && (
        <span className="text-[11.5px] whitespace-nowrap text-muted">
          {tr("governance.devsecops.app_image", {
            critical: c.image.critical,
            high: c.image.high,
            critical2: c.app.critical,
            high2: c.app.high,
          })}
        </span>
      )}
      {c.declared && <span className="text-[11.5px] text-muted">{tr("governance.devsecops.declared_by_release")}</span>}
      {!c.declared && c.scanned_at && (
        <span className="text-[11.5px] whitespace-nowrap text-muted">
          {(c.scanners ?? []).join(", ")} · {ago(c.scanned_at)}
        </span>
      )}
    </span>
  );
}

const STATUS_TEXT: Record<ChecksStatus, string> = {
  get ok() {
    return tr("governance.devsecops.exceeded");
  },
  get warn() {
    return tr("governance.devsecops.avvisi");
  },
  get exception() {
    return tr("governance.devsecops.under_exception");
  },
  get failed() {
    return tr("governance.devsecops.blocking_failed");
  },
  get none() {
    return tr("governance.devsecops.no_data");
  },
};

function ChecksBadge({ status, checks }: { status: ChecksStatus; checks: CheckResult[] }) {
  const tone =
    status === "failed"
      ? "border-danger text-danger"
      : status === "exception"
        ? "border-danger text-fg"
        : status === "warn"
          ? "border-hair text-fg"
          : "border-hair text-muted";
  const detail = checks
    .map(
      (c) =>
        `${c.name} (${c.mode}): ${c.outcome}${c.skip ? `${tr("governance.devsecops.exception_of", { by: c.skip.by })}${c.skip.reason ? ": " + c.skip.reason : ""}` : ""}`,
    )
    .join("\n");
  const exc = checks.filter((c) => c.skip);
  return (
    <span className="inline-flex flex-col gap-0.5" title={detail || undefined}>
      <span className={`self-start border px-1.5 text-[11.5px] font-semibold whitespace-nowrap ${tone}`}>
        {STATUS_TEXT[status]}
      </span>
      {exc.length > 0 && (
        <span className="text-[11.5px] text-muted">{exc.map((c) => `${c.name}: ${c.skip!.by}`).join(", ")}</span>
      )}
    </span>
  );
}

function Runtimes({ list }: { list: ServiceRow["runtimes"] }) {
  if (list.length === 0) return <span className="text-muted">—</span>;
  return (
    <span className="inline-flex flex-col gap-0.5">
      {list.map((r) => (
        <span
          key={r.name + r.version}
          className={`whitespace-nowrap ${r.unsupported ? "font-semibold text-danger" : ""}`}
          title={
            r.end_of_support
              ? tr("governance.devsecops.end_of_support", { when: when(r.end_of_support) })
              : tr("governance.devsecops.end_of_support_not_configured")
          }
        >
          {r.name} <span className="font-mono tabular">{r.version}</span>
          {r.unsupported && (
            <span className="text-[11.5px] font-normal">{tr("governance.devsecops.out_of_support")}</span>
          )}
        </span>
      ))}
    </span>
  );
}

function ChangeLink({ r }: { r: Release }) {
  if (!r.change) return <span className="text-muted">{r.change_number ?? "—"}</span>;
  return (
    <span className="inline-flex flex-col gap-0.5">
      {r.change.element_key ? (
        <Link
          to="/e/$key"
          params={{ key: r.change.element_key }}
          className="font-mono text-[12px] no-underline"
          data-testid="change-elemento"
        >
          {r.change.number}
        </Link>
      ) : (
        <span className="font-mono text-[12px]">{r.change.number}</span>
      )}
      {r.change.request_key && r.change.request_key !== r.change.number && (
        <Link
          to="/e/$key"
          params={{ key: r.change.request_key }}
          className="text-[12px] no-underline"
          title={r.change.request_title ?? undefined}
        >
          {r.change.request_key}
        </Link>
      )}
    </span>
  );
}

function Released({ r }: { r: Release }) {
  return (
    <span className="inline-flex flex-col gap-0.5">
      <span className="tabular whitespace-nowrap">{when(r.at)}</span>
      {r.requested_by && (
        <span className="text-[12px] text-muted">
          {tr("governance.devsecops.asked_by", { requested_by: r.requested_by })}
        </span>
      )}
      {r.approved_by && (
        <span className="text-[12px]">{tr("governance.devsecops.approved_by", { approved_by: r.approved_by })}</span>
      )}
    </span>
  );
}

// ---------------------------------------------------------------------
// Pannello dell'asset o dell'applicazione

export function ProductionPanel({ refKey }: { refKey: string }) {
  const panel = useQuery({ queryKey: ["dso-panel", refKey], queryFn: () => dsoApi.panel(refKey) });
  const enterprise = useEnterprise();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const p = panel.data;
  if (panel.isPending) return <Loading className="m-0 text-muted" />;
  if (!p) return <ErrorNote error={panel.error} />;
  const isAsset = p.subject.type === "logical_asset";
  const canPlan = perms.some((x) => ["*", "tenant.admin", "release.manage", "devsecops.admin"].includes(x));
  if (p.services.length === 0) {
    return (
      <div className="flex flex-col gap-3">
        <p className="m-0 max-w-2xl text-muted">
          {isAsset
            ? tr("governance.devsecops.no_service_for_the_applications")
            : tr("governance.devsecops.no_service_for_this_application")}{" "}
          {tr("governance.devsecops.services_come_from_pipelines")}
        </p>
        {p.can_configure && <PlannedService panel={p} />}
        <Suspense fallback={null}>
          <PipelineSection refKey={refKey} />
        </Suspense>
      </div>
    );
  }
  return (
    <div className="flex min-w-0 flex-col gap-7">
      <Kpis k={p.kpis} />
      {isAsset ? (
        <div className="flex flex-wrap gap-2">
          <Link
            to="/devsecops/dashboard"
            search={{ asset: refKey }}
            className="btn no-underline"
            data-testid="vai-cruscotto"
          >
            {tr("panels.cru.go_to_dashboard")}
          </Link>
          {canPlan && (
            <Link
              to="/releases"
              search={{ plan: true, asset: refKey }}
              className="btn no-underline"
              data-testid="vai-pianifica"
            >
              {tr("releases.manage.plan")}
            </Link>
          )}
        </div>
      ) : (
        <Link
          to="/devsecops/applications/$key"
          params={{ key: refKey }}
          className="btn self-start no-underline"
          data-testid="vai-stato"
        >
          {tr("panels.cru.go_to_status")}
        </Link>
      )}
      {/* Dove gira: per l'applicazione la matrice per ambiente (con le CVE di ogni versione e i rami);
          l'asset logico raggruppa più applicazioni e la matrice filtra per applicazione: lì resta la tabella degli ambienti. */}
      {!isAsset && <WhereApplicationRuns application={refKey} note={deployNote(p.services)} />}
      {!isAsset && (
        <ApplicationInstallations application={refKey} services={p.services.map((s) => ({ id: s.id, name: s.name }))} />
      )}
      {!isAsset && <ApplicationVersions application={refKey} manyServices={p.services.length > 1} />}
      {!isAsset && <WhatPromotionBrings application={refKey} />}
      <ProductionTable panel={p} />
      {isAsset && <Environments services={p.services} envs={p.environments} />}
      {!isAsset && (
        <Suspense fallback={null}>
          <ServicePipelinesSection refKey={refKey} />
        </Suspense>
      )}
      <Suspense fallback={null}>
        <RenovateSection services={p.services} />
      </Suspense>
      {enterprise && <Changes refKey={refKey} canSet={p.can_configure} />}
      <Suspense fallback={null}>
        <PipelineSection refKey={refKey} />
      </Suspense>
      {p.can_configure && (
        <div className="flex flex-col gap-2">
          <PlannedService panel={p} />
          <Link to="/settings/devsecops" className="self-start text-[12.5px]">
            {tr("governance.devsecops.devsecops_configuration")}
          </Link>
        </div>
      )}
    </div>
  );
}

function ProductionTable({ panel }: { panel: Panel }) {
  const narrow = useNarrow();
  const enterprise = useEnterprise();
  const multiApp = panel.applications.length > 1;
  const active = panel.services.filter((s) => s.on_pipeline);
  const pending = panel.services.filter((s) => !s.on_pipeline);
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("governance.devsecops.produzione")}>
      <SectionTitle
        aside={
          <span className="text-[12px] text-muted">
            {tr("governance.devsecops.on_the_pipeline_to_bring", { length: active.length, length2: pending.length })}
          </span>
        }
      >
        {tr("governance.devsecops.produzione")}
      </SectionTitle>
      {narrow ? (
        <ul className="m-0 flex list-none flex-col p-0">
          {[...active, ...pending].map((s) => (
            <ServiceCard key={s.id} s={s} multiApp={multiApp} enterprise={enterprise} />
          ))}
        </ul>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[980px] border-collapse">
            <thead>
              <tr className="label h-9 text-left">
                <th scope="col" className="border-b-2 border-rule pr-3">
                  {tr("governance.devsecops.servizio")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-3">
                  {tr("governance.compliance.versione")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-3">
                  {tr("governance.devsecops.released")}
                </th>
                {enterprise && (
                  <th scope="col" className="border-b-2 border-rule px-3">
                    {tr("governance.devsecops.change")}
                  </th>
                )}
                <th scope="col" className="border-b-2 border-rule px-3">
                  {tr("governance.devsecops.cve_today")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-3">
                  {tr("governance.devsecops.at_release")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-3">
                  {tr("governance.compliance.controlli")}
                </th>
                <th scope="col" className="border-b-2 border-rule pl-3">
                  {tr("governance.devsecops.runtime")}
                </th>
              </tr>
            </thead>
            <tbody>
              {active.map((s) => (
                <ServiceTr key={s.id} s={s} multiApp={multiApp} enterprise={enterprise} />
              ))}
              {pending.map((s) => (
                <tr key={s.id} className="border-b border-hair text-muted">
                  <td className="py-2 pr-3">
                    <span className="font-medium">{s.name}</span>
                    {multiApp && s.application && <span className="block text-[12px]">{s.application}</span>}
                  </td>
                  <td colSpan={enterprise ? 7 : 6} className="px-3 py-2 text-[12.5px]">
                    {tr("governance.devsecops.non_ancora_sulla_pipeline")}
                    {s.repository ? ` · ${s.repository}` : ""}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

function ServiceName({ s, multiApp }: { s: ServiceRow; multiApp: boolean }) {
  return (
    <span className="inline-flex min-w-0 flex-col gap-0.5">
      {s.url ? (
        <a href={s.url} target="_blank" rel="noreferrer" className="font-medium whitespace-nowrap text-fg">
          {s.name}
        </a>
      ) : (
        <span className="font-medium whitespace-nowrap">{s.name}</span>
      )}
      {multiApp && s.application_key && (
        <Link
          to="/e/$key"
          params={{ key: s.application_key }}
          className="text-[12px] text-muted no-underline hover:text-accent"
        >
          {s.application}
        </Link>
      )}
      {s.stale && (s.cves_today?.fixable_critical ?? 0) > 0 ? (
        <span className="text-[12px] font-semibold text-danger" data-testid="fermo">
          {tr("governance.devsecops.stuck_with_criticals", {
            days: s.days_since_release ?? "",
            count: s.cves_today?.fixable_critical ?? 0,
          })}
        </span>
      ) : s.stale ? (
        <span className="text-[12px] text-muted" data-testid="fermo">
          {tr("governance.devsecops.ultimo_rilascio_giorni", { days: s.days_since_release ?? "" })}
        </span>
      ) : null}
      {s.on_pipeline && <StartOperation kind="rescan" service={s.id} compact />}
    </span>
  );
}

function ServiceTr({ s, multiApp, enterprise }: { s: ServiceRow; multiApp: boolean; enterprise: boolean }) {
  const [open, setOpen] = useState(false);
  const r = s.release;
  return (
    <>
      <tr className="border-b border-hair align-top">
        <td className="py-2 pr-3">
          <div className="flex items-start gap-2">
            <button
              className="mt-0.5 w-4 shrink-0 font-mono text-[12px] text-muted hover:text-fg"
              aria-expanded={open}
              aria-label={tr(
                open
                  ? "governance.devsecops.hide_previous_versions_of"
                  : "governance.devsecops.show_previous_versions_of",
                { name: s.name },
              )}
              onClick={() => setOpen((o) => !o)}
            >
              {open ? "−" : "+"}
            </button>
            <ServiceName s={s} multiApp={multiApp} />
          </div>
        </td>
        <td className="px-3 py-2 font-mono text-[12.5px] tabular">
          {s.prod_version ? (
            r && r.version === s.prod_version ? (
              <Link to="/releases/$id" params={{ id: r.id }} title={tr("releases.open_release")}>
                {s.prod_version}
              </Link>
            ) : (
              s.prod_version
            )
          ) : (
            <span className="font-sans text-muted">{tr("governance.devsecops.never_in_production")}</span>
          )}
          {r?.image && (
            <span
              className="block max-w-[180px] [overflow-wrap:anywhere] text-[11px] text-muted"
              title={`${r.image}${r.digest ? "@" + r.digest : ""}`}
            >
              {r.digest?.slice(0, 19) ?? r.image}
            </span>
          )}
        </td>
        <td className="px-3 py-2">
          {r ? <Released r={r} /> : <span className="text-muted">{s.prod_since ? when(s.prod_since) : "—"}</span>}
        </td>
        {enterprise && (
          <td className="px-3 py-2">{r ? <ChangeLink r={r} /> : <span className="text-muted">—</span>}</td>
        )}
        <td className="px-3 py-2">
          <Cves c={s.cves_today} layers />
        </td>
        <td className="px-3 py-2">
          <Cves c={s.cves_at_release} />
        </td>
        <td className="px-3 py-2">
          {r ? <ChecksBadge status={r.checks_status} checks={r.checks} /> : <span className="text-muted">—</span>}
        </td>
        <td className="py-2 pl-3">
          <Runtimes list={s.runtimes} />
        </td>
      </tr>
      {open && (
        <tr className="border-b border-hair bg-sel/30">
          <td colSpan={enterprise ? 8 : 7} className="px-3 py-3">
            <History id={s.id} />
          </td>
        </tr>
      )}
    </>
  );
}

function ServiceCard({ s, multiApp, enterprise }: { s: ServiceRow; multiApp: boolean; enterprise: boolean }) {
  const [open, setOpen] = useState(false);
  const r = s.release;
  if (!s.on_pipeline) {
    return (
      <li className="border-b border-hair py-3 text-muted">
        <span className="font-medium">{s.name}</span>{" "}
        <span className="text-[12.5px]">{tr("governance.devsecops.non_ancora_sulla_pipeline_2")}</span>
      </li>
    );
  }
  const row = (k: string, v: ReactNode) => (
    <div className="grid grid-cols-[96px_minmax(0,1fr)] gap-2 py-0.5">
      <dt className="label pt-0.5 text-muted">{k}</dt>
      <dd className="m-0 min-w-0">{v}</dd>
    </div>
  );
  return (
    <li className="flex flex-col gap-2 border-b border-hair py-3">
      <div className="flex items-baseline justify-between gap-3">
        <ServiceName s={s} multiApp={multiApp} />
        <span className="font-mono text-[13px] tabular">{s.prod_version || "—"}</span>
      </div>
      <dl className="m-0 flex flex-col">
        {row(tr("governance.devsecops.released"), r ? <Released r={r} /> : "—")}
        {enterprise && row(tr("governance.devsecops.change"), r ? <ChangeLink r={r} /> : "—")}
        {row(tr("governance.devsecops.cve_today"), <Cves c={s.cves_today} layers />)}
        {row(tr("governance.devsecops.at_release"), <Cves c={s.cves_at_release} />)}
        {row(
          tr("governance.compliance.controlli"),
          r ? <ChecksBadge status={r.checks_status} checks={r.checks} /> : "—",
        )}
        {row(tr("governance.devsecops.runtime"), <Runtimes list={s.runtimes} />)}
      </dl>
      <button
        className="self-start text-[12.5px] text-accent underline"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        {open ? tr("governance.devsecops.hide_previous_versions") : tr("governance.devsecops.previous_versions")}
      </button>
      {open && <History id={s.id} />}
    </li>
  );
}

/** Storico delle versioni di un servizio, caricato all'apertura. */
function History({ id }: { id: string }) {
  const versions = useHistoryPage(id);
  const h = useQuery({
    queryKey: ["dso-service", id, versions.params],
    queryFn: () => dsoApi.service(id, versions.params),
  });
  if (h.isPending) return <Loading className="m-0 text-muted" />;
  if (!h.data) return <ErrorNote error={h.error} />;
  const rels = h.data.history;
  if (!h.data.page?.total && rels.length === 0)
    return <p className="m-0 text-muted">{tr("governance.devsecops.no_release_recorded")}</p>;
  return (
    <>
      {versions.controls(h.data.page?.total, h.isFetching)}
      <ol className="m-0 flex list-none flex-col p-0 text-[12.5px]">
        {rels.map((r) => (
          <li
            key={r.id}
            className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-3 gap-y-0.5 border-b border-hair py-1.5 last:border-b-0 sm:grid-cols-[110px_90px_minmax(0,1fr)_auto]"
          >
            <Link
              to="/releases/$id"
              params={{ id: r.id }}
              className="font-mono tabular"
              title={tr("releases.open_release")}
            >
              {r.version}
            </Link>
            <span className={r.production ? "font-semibold" : "text-muted"}>{environmentName(r.environment)}</span>
            <span className="col-span-2 text-muted sm:col-span-1">
              {when(r.at)}
              {r.approved_by ? tr("governance.devsecops.approved_by_2", { approved_by: r.approved_by }) : ""}
              {r.change ? ` · ${r.change.number}` : ""}
              {r.change?.request_key && r.change.request_key !== r.change.number ? ` (${r.change.request_key})` : ""}
            </span>
            <span className="col-span-2 sm:col-span-1">
              <ChecksBadge status={r.checks_status} checks={r.checks} />
            </span>
          </li>
        ))}
      </ol>
    </>
  );
}

/**
 * Lo stato dell'ultimo deploy che la matrice non dice da sola: in corso, tornato indietro, oppure
 * fallito dove non gira ancora nessuna versione (il fallito dopo una versione che gira lo dice la cella).
 */
function deployNote(services: ServiceRow[]): CellNote {
  const by = new Map(services.map((s) => [s.id, s.environments]));
  return (id, env, cell) => {
    const c = by.get(id)?.[env];
    if (!c) return null;
    const at = new Date(c.last_at).toLocaleString(loc());
    if (c.last_status === "running")
      return (
        <span className="block text-[11.5px] text-muted" title={at}>
          {tr("governance.devsecops.in_progress")}
        </span>
      );
    if (c.last_status === "rolled_back")
      return (
        <span className="block text-[11.5px] text-danger" title={at}>
          {tr("governance.devsecops.going_back")}
        </span>
      );
    if (c.last_status === "failed" && !cell)
      return (
        <span className="block text-[11.5px] text-danger" title={at}>
          {tr("governance.devsecops.last_deploy_failed")}
        </span>
      );
    return null;
  };
}

function Environments({ services, envs }: { services: ServiceRow[]; envs: Env[] }) {
  const active = services.filter((s) => Object.keys(s.environments).length > 0);
  if (envs.length === 0 || active.length === 0) return null;
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("governance.devsecops.ambienti")}>
      <SectionTitle
        aside={<span className="text-[12px] text-muted">{tr("governance.devsecops.bold_differing_versions")}</span>}
      >
        {tr("governance.devsecops.ambienti")}
      </SectionTitle>
      <div className="overflow-x-auto">
        <table className="w-full border-collapse" style={{ minWidth: 160 + envs.length * 130 }}>
          <thead>
            <tr className="label h-9 text-left">
              <th scope="col" className="border-b-2 border-rule pr-3">
                {tr("governance.devsecops.servizio")}
              </th>
              {envs.map((e) => (
                <th key={e.id} scope="col" className="border-b-2 border-rule px-3">
                  {environmentName(e.name)}
                  {needsProductionLabel(e.name, e.production) && (
                    <span className="ml-1 font-mono text-[10px] text-muted normal-case">
                      {tr("governance.devsecops.production_2")}
                    </span>
                  )}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {active.map((s) => (
              <tr key={s.id} className="border-b border-hair">
                <td className="py-1.5 pr-3 font-medium">{s.name}</td>
                {envs.map((e) => {
                  const c = s.environments[e.name];
                  if (!c)
                    return (
                      <td key={e.id} className="px-3 py-1.5 text-muted">
                        —
                      </td>
                    );
                  const differs = !e.production && !!c.version && c.version !== s.prod_version;
                  return (
                    <td
                      key={e.id}
                      className="px-3 py-1.5"
                      title={tr("governance.devsecops.last_attempt_on", {
                        last_status: c.last_status,
                        p: new Date(c.last_at).toLocaleString(loc()),
                      })}
                    >
                      <span
                        className={`font-mono text-[12.5px] tabular ${differs ? "font-semibold" : e.production ? "" : "text-muted"}`}
                      >
                        {c.version || "—"}
                      </span>
                      {(c.last_status === "failed" || c.last_status === "rolled_back") && (
                        <span className="block text-[11.5px] text-danger">
                          {c.last_status === "failed"
                            ? tr("governance.devsecops.last_deploy_failed")
                            : tr("governance.devsecops.going_back")}
                        </span>
                      )}
                      {c.last_status === "running" && (
                        <span className="block text-[11.5px] text-muted">{tr("governance.devsecops.in_progress")}</span>
                      )}
                    </td>
                  );
                })}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}

function Changes({ refKey, canSet }: { refKey: string; canSet: boolean }) {
  const history = useHistoryPage(refKey, 10);
  const changes = useQuery({
    queryKey: ["dso-panel", refKey, "changes", history.params],
    queryFn: () => dsoApi.changeGroups(refKey, history.params),
  });
  const groups = changes.data?.items ?? [];
  if (!history.params.offset && !groups.length && !changes.error) return null;
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("governance.devsecops.releases_per_change")}>
      <SectionTitle>{tr("governance.devsecops.releases_per_change")}</SectionTitle>
      <ErrorNote error={changes.error} />
      {history.controls(changes.data?.page.total, changes.isFetching)}
      <ul className="m-0 flex list-none flex-col p-0">
        {groups.map((g) => (
          <li key={g.change?.id ?? "senza"} className="flex flex-col gap-1 border-b border-hair py-2.5">
            <div className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5">
              {g.change ? (
                <>
                  <span className="font-mono text-[12.5px] font-semibold">{g.change.number}</span>
                  {g.change.aliases.length > 0 && (
                    <span className="font-mono text-[11.5px] text-muted">
                      {tr("governance.devsecops.already")} {g.change.aliases.join(", ")}
                    </span>
                  )}
                  {g.change.request_key ? (
                    <Link to="/e/$key" params={{ key: g.change.request_key }} className="no-underline">
                      {g.change.request_key !== g.change.number && (
                        <span className="font-mono text-[12px]">{g.change.request_key} </span>
                      )}
                      {g.change.request_title}
                    </Link>
                  ) : (
                    <span className="text-[12.5px] text-muted">
                      {g.change.title || tr("governance.devsecops.no_request_linked")}
                    </span>
                  )}
                  {g.change.request_state && <span className="text-[12px] text-muted">{g.change.request_state}</span>}
                </>
              ) : (
                <span className="text-[12.5px] font-semibold text-muted">
                  {tr("governance.devsecops.no_change_number")}
                </span>
              )}
            </div>
            <GroupReleases g={g} canSet={canSet} refKey={refKey} />
          </li>
        ))}
      </ul>
    </section>
  );
}

function GroupReleases({ g, canSet, refKey }: { g: ChangeGroup; canSet: boolean; refKey: string }) {
  const group = g.change?.id ?? "none";
  const history = useHistoryPage([refKey, group], 10);
  const more = useQuery({
    queryKey: ["dso-panel", refKey, "releases", group, history.params],
    queryFn: () => dsoApi.changeGroups(refKey, history.params, group),
    enabled: history.params.offset > 0,
  });
  const items = history.params.offset ? (more.data?.items[0]?.releases ?? []) : g.releases;
  return (
    <>
      <ErrorNote error={more.error} />
      {(g.total ?? 0) > 10 && history.controls(more.data?.page.total ?? g.total, more.isFetching)}
      <ul className="m-0 flex list-none flex-col gap-0.5 p-0 text-[12.5px]">
        {items.map((r) => (
          <li key={r.id} className="flex flex-wrap gap-x-2">
            <span className="font-medium">{r.service}</span>
            <Link
              to="/releases/$id"
              params={{ id: r.id }}
              className="font-mono tabular"
              title={tr("releases.open_release")}
            >
              {r.version}
            </Link>
            <span className={r.production ? "" : "text-muted"}>{environmentName(r.environment)}</span>
            <span className="text-muted tabular">{when(r.at)}</span>
            {r.approved_by && (
              <span className="text-muted">
                {tr("governance.devsecops.approved_by", { approved_by: r.approved_by })}
              </span>
            )}
            {/* Un rilascio senza change lo si collega qui, senza aprire la sua pagina (devsecops/release_void.go). */}
            {!g.change && canSet && <LinkChange releaseId={r.id} has={false} className="basis-full" />}
          </li>
        ))}
      </ul>
    </>
  );
}

/** Censisce un servizio non ancora sulla pipeline (la migrazione così ha un numero). */
function PlannedService({ panel }: { panel: Panel }) {
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [repo, setRepo] = useState("");
  const [app, setApp] = useState(panel.applications[0]?.key ?? "");
  const create = useMutation({
    mutationFn: () => dsoApi.createService(name.trim(), app, repo.trim() || undefined),
    onSuccess: () => {
      setName("");
      setRepo("");
      setOpen(false);
      qc.invalidateQueries({ queryKey: ["dso-panel"] });
    },
  });
  if (panel.applications.length === 0) return null;
  if (!open) {
    return (
      <button className="self-start text-[12.5px] text-accent underline" onClick={() => setOpen(true)}>
        {tr("governance.devsecops.register_a_service_not_yet")}
      </button>
    );
  }
  return (
    <form
      className="flex flex-wrap items-end gap-3"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <label className="flex min-w-0 flex-[1_1_200px] flex-col gap-1">
        <span className="label">{tr("governance.devsecops.servizio")}</span>
        <input
          className="field"
          required
          maxLength={200}
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder={tr("governance.devsecops.es_orders_reporting")}
        />
      </label>
      <label className="flex min-w-0 flex-[1_1_200px] flex-col gap-1">
        <span className="label">{tr("governance.devsecops.repository")}</span>
        <input
          className="field"
          maxLength={300}
          value={repo}
          onChange={(e) => setRepo(e.target.value)}
          placeholder={tr("governance.devsecops.notRequired")}
        />
      </label>
      {panel.applications.length > 1 && (
        <label className="flex min-w-0 flex-[1_1_200px] flex-col gap-1">
          <span className="label">{tr("governance.requirements.applicazione")}</span>
          <Select className="field" value={app} onChange={(e) => setApp(e.target.value)}>
            {panel.applications.map((a) => (
              <option key={a.id} value={a.key}>
                {a.name}
              </option>
            ))}
          </Select>
        </label>
      )}
      <button className="btn btn-primary" disabled={create.isPending}>
        {tr("governance.devsecops.register")}
      </button>
      <button type="button" className="btn" onClick={() => setOpen(false)}>
        {tr("governance.compliance.annulla")}
      </button>
      <div className="basis-full">
        <ErrorNote error={create.error} />
      </div>
    </form>
  );
}

// ---------------------------------------------------------------------
// /settings/devsecops

export function DevsecopsConfigPage() {
  const cfg = useQuery({ queryKey: ["dso-config"], queryFn: dsoApi.config });
  const c = cfg.data;
  return (
    <>
      <PageHeader path={crumbs("configuration", "devsecops")} title={tr("governance.devsecops.devsecops")} />
      <div className="flex max-w-5xl flex-col gap-9 px-4 pb-10 md:px-7">
        <p className="m-0 max-w-3xl text-muted">
          <Trans
            k="governance.devsecops.pipelines_send_services_controls_releases"
            slots={{ profile: <Link to="/profile">{tr("governance.devsecops.profilo")}</Link> }}
          />
        </p>
        <ErrorNote error={cfg.error} />
        {c && (
          <>
            <SettingsForm key={c.settings.updated_at ?? "default"} c={c} />
            <EnvironmentsConfig c={c} />
            <ServicesConfig c={c} />
            <ChangesConfig c={c} />
            <Suspense fallback={null}>
              <ReleaseSettingsSection />
            </Suspense>
          </>
        )}
      </div>
    </>
  );
}

function SettingsForm({ c }: { c: Config }) {
  const qc = useQueryClient();
  const [days, setDays] = useState(String(c.settings.stale_days));
  const [field, setField] = useState(c.settings.change_field);
  const [rts, setRts] = useState<RuntimeEOL[]>(c.settings.runtimes);
  const save = useMutation({
    mutationFn: () =>
      dsoApi.saveSettings({
        production_envs: c.settings.production_envs, // si cambiano nella sezione «Ambienti di produzione»
        stale_days: Number(days),
        change_field: field,
        runtimes: rts.filter((r) => r.name || r.version || r.end_of_support),
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["dso-config"] });
      qc.invalidateQueries({ queryKey: ["dso-panel"] });
      qc.invalidateQueries({ queryKey: ["dso-overview"] });
    },
  });
  const set = (i: number, patch: Partial<RuntimeEOL>) =>
    setRts((l) => l.map((r, j) => (j === i ? { ...r, ...patch } : r)));
  const ro = !c.can_edit;
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <SectionTitle>{tr("governance.devsecops.impostazioni")}</SectionTitle>
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <label className="flex flex-col gap-1">
          <span className="label">{tr("governance.devsecops.not_released_after_days")}</span>
          <input
            className="field font-mono"
            type="number"
            min={1}
            max={3650}
            disabled={ro}
            value={days}
            onChange={(e) => setDays(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("governance.devsecops.request_field_with_the")}</span>
          <Select className="field" disabled={ro} value={field} onChange={(e) => setField(e.target.value)}>
            <option value="">{tr("governance.devsecops.only_the_key_dem_12")}</option>
            {c.request_fields.map((f) => (
              <option key={f.key} value={f.key}>
                {f.name}
              </option>
            ))}
          </Select>
          <span className="text-[12px] text-muted">{tr("governance.devsecops.il_numero_di_change_si")}</span>
        </label>
      </div>
      <div className="flex flex-col gap-1.5">
        <span className="label">{tr("governance.devsecops.runtime_end_of_support")}</span>
        <span className="text-[12px] text-muted">{tr("governance.devsecops.compared_with_components")}</span>
        <div className="flex max-w-xl flex-col gap-1.5">
          {rts.map((r, i) => (
            <div key={i} className="grid grid-cols-[minmax(0,1fr)_80px_150px_auto] items-center gap-2">
              <input
                aria-label={tr("governance.devsecops.runtime")}
                className="field py-1 font-mono"
                disabled={ro}
                value={r.name}
                onChange={(e) => set(i, { name: e.target.value })}
              />
              <input
                aria-label={tr("governance.compliance.versione")}
                className="field py-1 font-mono"
                disabled={ro}
                value={r.version}
                onChange={(e) => set(i, { version: e.target.value })}
              />
              <input
                aria-label={tr("governance.devsecops.end_of_support_2")}
                type="date"
                className="field py-1"
                disabled={ro}
                value={r.end_of_support}
                onChange={(e) => set(i, { end_of_support: e.target.value })}
              />
              {!ro && (
                <button
                  type="button"
                  className="text-[12px] text-muted underline hover:text-danger"
                  onClick={() => setRts((l) => l.filter((_, j) => j !== i))}
                >
                  {tr("governance.compliance.drop_2")}
                </button>
              )}
            </div>
          ))}
        </div>
        {!ro && (
          <button
            type="button"
            className="self-start text-[12.5px] text-accent underline"
            onClick={() => setRts((l) => [...l, { name: "", version: "", end_of_support: "" }])}
          >
            {tr("governance.devsecops.add_a_runtime")}
          </button>
        )}
      </div>
      {!ro && (
        <span className="flex items-center gap-3">
          <button className="btn btn-primary" disabled={save.isPending}>
            {tr("governance.compliancesections.salva")}
          </button>
          {save.isSuccess && <span className="text-[12.5px] text-ok">{tr("governance.devsecops.salvato")}</span>}
          {c.settings.default && (
            <span className="text-[12.5px] text-muted">{tr("governance.devsecops.default_values")}</span>
          )}
        </span>
      )}
      <ErrorNote error={save.error} />
    </form>
  );
}

function EnvironmentsConfig({ c }: { c: Config }) {
  const qc = useQueryClient();
  // Gli ambienti già comparsi si configurano in «Ambienti e rami» (tipo, da ignorare, ordine,
  // altri nomi); sotto restano i nomi di produzione attesi per quelli che compariranno.
  const [name, setName] = useState("");
  const known = new Set(c.environments.flatMap((e) => [e.name, ...e.aliases]).map((n) => n.toLowerCase()));
  const expected = c.settings.production_envs.filter((n) => !known.has(n.toLowerCase()));
  const saveNames = useMutation({
    mutationFn: (names: string[]) =>
      dsoApi.saveSettings({
        production_envs: names,
        stale_days: c.settings.stale_days,
        change_field: c.settings.change_field,
        runtimes: c.settings.runtimes,
      }),
    onSuccess: () => {
      setName("");
      qc.invalidateQueries({ queryKey: ["dso-config"] });
      qc.invalidateQueries({ queryKey: ["dso-panel"] });
      qc.invalidateQueries({ queryKey: ["dso-overview"] });
    },
  });
  const addName = () => {
    const n = name.trim();
    if (n && ![...known, ...c.settings.production_envs.map((x) => x.toLowerCase())].includes(n.toLowerCase()))
      saveNames.mutate([...c.settings.production_envs, n]);
    else setName("");
  };
  return (
    <>
      <EnvironmentsAndBranches c={c} />
      {(expected.length > 0 || c.can_edit) && (
        <section className="flex flex-col gap-1.5" aria-label={tr("governance.devsecops.production_environments")}>
          <SectionTitle>{tr("governance.devsecops.production_environments")}</SectionTitle>
          <span className="label pt-1">{tr("governance.devsecops.expected_production_names")}</span>
          <span className="text-[12px] text-muted">{tr("governance.devsecops.environments_not_yet")}</span>
          <ul className="m-0 flex list-none flex-wrap gap-1.5 p-0">
            {expected.map((n) => (
              <li
                key={n}
                className="inline-flex items-center gap-1 border border-rule px-1.5 py-0.5 font-mono text-[12.5px]"
              >
                {n}
                {c.can_edit && (
                  <button
                    type="button"
                    className="text-muted hover:text-danger"
                    aria-label={tr("governance.devsecops.drop", { n })}
                    disabled={saveNames.isPending}
                    onClick={() => saveNames.mutate(c.settings.production_envs.filter((x) => x !== n))}
                  >
                    ×
                  </button>
                )}
              </li>
            ))}
            {expected.length === 0 && (
              <li className="text-[12.5px] text-muted">{tr("governance.devsecops.nessuno")}</li>
            )}
          </ul>
          {c.can_edit && (
            <form
              className="flex max-w-sm gap-2"
              onSubmit={(e) => {
                e.preventDefault();
                addName();
              }}
            >
              <input
                aria-label={tr("governance.devsecops.name_of_an_environment_of")}
                className="field py-1 font-mono"
                placeholder={tr("governance.devsecops.es_prod_eu")}
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
              <button className="btn" disabled={!name.trim() || saveNames.isPending}>
                {tr("governance.compliance.add")}
              </button>
            </form>
          )}
          <ErrorNote error={saveNames.error} />
        </section>
      )}
    </>
  );
}

function ServicesConfig({ c }: { c: Config }) {
  const qc = useQueryClient();
  const map = useMutation({
    mutationFn: ({ id, app }: { id: string; app: string }) => dsoApi.mapService(id, app),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["dso-config"] });
      qc.invalidateQueries({ queryKey: ["dso-panel"] });
    },
  });
  const archive = useMutation({
    mutationFn: ({ id, archived, note }: { id: string; archived: boolean; note?: string }) =>
      dsoApi.archiveService(id, archived, note),
    onSuccess: () => {
      qc.invalidateQueries(); // sparisce da molti elenchi: matrice, vulnerabilità, azioni, pipeline
    },
  });
  const slice = useHistorySearch("services", tr("oversight.serviceFilter"));
  const past = useHistorySearch("archived", tr("oversight.archivedFilter"));
  const [expanded, setExpanded] = useState(false);
  const active = useQuery({
    queryKey: ["dso-config", "services", slice.params],
    queryFn: () => dsoApi.configServices("services", slice.params),
  });
  const archived = useQuery({
    queryKey: ["dso-config", "archived", past.params],
    queryFn: () => dsoApi.configServices("archived", past.params),
    enabled: expanded && c.archived > 0,
  });
  const unmapped = c.unmapped;
  return (
    <section className="flex min-w-0 flex-col gap-2">
      <SectionTitle
        aside={<span className="text-[12px] text-muted">{tr("governance.devsecops.to_assign", { unmapped })}</span>}
      >
        {tr("governance.devsecops.services_and_applications")}
      </SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">
        {tr("governance.devsecops.pipeline_declares_application")}
      </p>
      <ErrorNote error={active.error} />
      {active.data?.page.total === 0 && !slice.params.search && (
        <p className="m-0 text-muted">{tr("governance.devsecops.no_service_received")}</p>
      )}
      {slice.controls(active.data?.page.total, active.isFetching)}
      <ul className="m-0 flex list-none flex-col p-0">
        {active.data?.items.map((s) => (
          <li
            key={s.id}
            className="grid grid-cols-1 items-center gap-x-4 gap-y-1 border-b border-hair py-2 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_280px_auto]"
          >
            <span className="min-w-0">
              <span className="font-medium">{s.name}</span>
              {s.repository && (
                <span className="block break-words font-mono text-[11.5px] text-muted">{s.repository}</span>
              )}
            </span>
            <span className="text-[12.5px] text-muted">
              {s.declared_application ? (
                <>
                  {tr("governance.devsecops.declared")}{" "}
                  <span className="font-mono text-fg">{s.declared_application}</span>
                </>
              ) : (
                tr("governance.devsecops.none_declared")
              )}
              {s.mapping_source === "manual" && tr("governance.devsecops.associated_manually")}
              {!s.first_seen_at && tr("governance.devsecops.non_ancora_sulla_pipeline_3")}
            </span>
            <Select
              aria-label={tr("governance.devsecops.application_of", { name: s.name })}
              className={`field py-1 ${s.application_id ? "" : "border-danger"}`}
              disabled={!c.can_edit || map.isPending}
              value={s.application_id ?? ""}
              onChange={(e) => map.mutate({ id: s.id, app: e.target.value })}
            >
              <option value="">{tr("governance.devsecops.no_application")}</option>
              {c.applications.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                  {a.code ? ` (${a.code})` : ""}
                </option>
              ))}
            </Select>
            {c.can_edit ? (
              <ArchiveService
                s={s}
                pending={archive.isPending}
                onArchive={(note) => archive.mutate({ id: s.id, archived: true, note })}
              />
            ) : (
              <span />
            )}
          </li>
        ))}
      </ul>
      {c.archived > 0 && (
        <details className="border-t border-rule pt-2" onToggle={(e) => setExpanded(e.currentTarget.open)}>
          <summary className="cursor-pointer font-medium">{tr("governance.servizi.gruppo", { n: c.archived })}</summary>
          <p className="m-0 mt-1 max-w-3xl text-[12.5px] text-muted">{tr("governance.servizi.group_help")}</p>
          <ErrorNote error={archived.error} />
          {past.controls(archived.data?.page.total, archived.isFetching)}
          <ul className="m-0 flex list-none flex-col p-0">
            {archived.data?.items.map((s) => (
              <li
                key={s.id}
                className="grid grid-cols-1 items-center gap-x-4 gap-y-1 border-b border-hair py-2 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto]"
              >
                <span className="min-w-0">
                  <span className="font-medium">{s.name}</span>
                  {s.repository && (
                    <span className="block break-words font-mono text-[11.5px] text-muted">{s.repository}</span>
                  )}
                </span>
                <span className="text-[12.5px] text-muted">
                  {s.archived_at && (
                    <span className="block">{tr("governance.servizi.archived_on", { date: date(s.archived_at) })}</span>
                  )}
                  {s.archived_note && (
                    <span className="block">{tr("governance.servizi.written_note", { note: s.archived_note })}</span>
                  )}
                  <span className="block">
                    {s.last_seen_at
                      ? tr("governance.servizi.last_send", { date: date(s.last_seen_at) })
                      : tr("governance.servizi.no_dispatch")}
                    {s.last_seen_at && s.archived_at && s.last_seen_at > s.archived_at && (
                      <> {tr("governance.servizi.still_active")}</>
                    )}
                  </span>
                </span>
                {c.can_edit && (
                  <button
                    type="button"
                    className="btn py-1.5"
                    disabled={archive.isPending}
                    onClick={() => archive.mutate({ id: s.id, archived: false })}
                  >
                    {tr("governance.servizi.ripristina")}
                  </button>
                )}
              </li>
            ))}
          </ul>
        </details>
      )}
      <ErrorNote error={map.error ?? archive.error} />
    </section>
  );
}

// «Archivia» chiede una nota facoltativa e la conferma; spiega cosa comporta.
function ArchiveService({
  s,
  pending,
  onArchive,
}: {
  s: Config["services"][number];
  pending: boolean;
  onArchive: (note: string) => void;
}) {
  const [ask, setAsk] = useState(false);
  const [note, setNote] = useState("");
  if (!ask)
    return (
      <button type="button" className="btn py-1.5" onClick={() => setAsk(true)}>
        {tr("governance.servizi.archive")}
      </button>
    );
  return (
    <form
      className="col-span-full flex flex-col gap-1.5 border-l-2 border-accent bg-sel px-3 py-2 md:max-w-xl"
      onSubmit={(e) => {
        e.preventDefault();
        onArchive(note.trim());
        setAsk(false);
        setNote("");
      }}
    >
      <span className="text-[12.5px] text-muted">{tr("governance.servizi.archive_help")}</span>
      <input
        aria-label={tr("governance.servizi.note_of", { name: s.name })}
        className="field py-1"
        maxLength={500}
        placeholder={tr("governance.servizi.nota")}
        value={note}
        onChange={(e) => setNote(e.target.value)}
      />
      <span className="flex flex-wrap gap-2">
        <button className="btn btn-primary py-1.5" disabled={pending}>
          {tr("governance.servizi.archive_confirm")}
        </button>
        <button type="button" className="btn py-1.5" onClick={() => setAsk(false)}>
          {tr("common.cancel")}
        </button>
      </span>
    </form>
  );
}

function ChangesConfig({ c }: { c: Config }) {
  const history = useHistorySearch("changes", tr("oversight.changeFilter"));
  const changes = useQuery({
    queryKey: ["dso-config", "changes", history.params],
    queryFn: () => dsoApi.configChanges(history.params),
  });
  if (!history.params.offset && !history.params.search && changes.data?.page.total === 0) return null;
  return (
    <section className="flex min-w-0 flex-col gap-2">
      <SectionTitle>{tr("governance.devsecops.change_recent")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">
        {tr("governance.devsecops.a_provisional_number_replaced_by")}
      </p>
      <ErrorNote error={changes.error} />
      {history.controls(changes.data?.page.total, changes.isFetching)}
      <ul className="m-0 flex list-none flex-col p-0">
        {changes.data?.items.map((ch) => (
          <ChangeRow key={ch.id} ch={ch} canEdit={c.can_edit} />
        ))}
      </ul>
    </section>
  );
}

// La richiesta del change si sceglie per nome (rifiniture, come «Collega a una
// richiesta» del change, ChangeRequestLink.tsx): il valore è la chiave della richiesta collegata o l'id di
// quella scelta, il server accetta entrambi; «Nessuna richiesta» stacca.
function ChangeRow({ ch, canEdit }: { ch: Config["changes"][number]; canEdit: boolean }) {
  const qc = useQueryClient();
  const [req, setReq] = useState(ch.request_key ?? "");
  const hints = ch.request_key ? { [ch.request_key]: `${ch.request_key} ${ch.request_title ?? ""}`.trim() } : undefined;
  const [num, setNum] = useState(ch.number);
  const save = useMutation({
    mutationFn: () =>
      dsoApi.updateChange(ch.id, { request: req.trim(), ...(num.trim() !== ch.number ? { number: num.trim() } : {}) }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["dso-config"] });
      qc.invalidateQueries({ queryKey: ["dso-panel"] });
    },
  });
  const dirty = req.trim() !== (ch.request_key ?? "") || num.trim().toUpperCase() !== ch.number;
  return (
    <li className="flex flex-col gap-1 border-b border-hair py-2">
      <form
        className="grid grid-cols-1 items-center gap-2 lg:grid-cols-[180px_minmax(0,1fr)_160px_auto]"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <input
          aria-label={tr("governance.devsecops.numero_del_change")}
          className="field py-1 font-mono"
          disabled={!canEdit}
          value={num}
          onChange={(e) => setNum(e.target.value)}
        />
        <span className="min-w-0 text-[12.5px] text-muted">
          {ch.aliases.length > 0 && (
            <span className="font-mono">
              {tr("governance.devsecops.already")} {ch.aliases.join(", ")} ·{" "}
            </span>
          )}
          {ch.request_key ? (
            <>
              <Link to="/e/$key" params={{ key: ch.request_key }}>
                {ch.request_key}
              </Link>{" "}
              {ch.request_title}
              {ch.linked_by && (
                <span>
                  {" "}
                  ·{" "}
                  {ch.linked_by === "key"
                    ? tr("governance.devsecops.from_key")
                    : ch.linked_by === "field"
                      ? tr("governance.devsecops.dal_campo")
                      : tr("governance.devsecops.a_mano")}
                </span>
              )}
            </>
          ) : (
            ch.title || tr("governance.devsecops.no_request")
          )}
        </span>
        <EntitySelect
          kind="element"
          types={["business_request"]}
          memory="change-richiesta"
          aria-label={tr("governance.devsecops.richiesta")}
          className="field py-1"
          disabled={!canEdit}
          value={req}
          hints={hints}
          noneLabel={tr("releases.noChangeLinked.nessuna")}
          placeholder={tr("selectors.change.cerca")}
          onChange={(v: string) => setReq(v)}
        />
        {canEdit && (
          <button className="btn py-1" disabled={!dirty || save.isPending}>
            {tr("governance.compliancesections.salva")}
          </button>
        )}
      </form>
      <ErrorNote error={save.error} />
    </li>
  );
}
