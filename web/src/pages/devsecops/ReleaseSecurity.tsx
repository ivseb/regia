// La sicurezza della versione rilasciata, al rilascio e oggi, e gli ambienti in cui è arrivata.
import { ArtifactEvidence } from "./ArtifactEvidence";
import { environmentName, needsProductionLabel } from "../../components/environments";
import { Link } from "@tanstack/react-router";
import { type ReleaseDetail, type VersionScan } from "../../api/releasesApi";
import { tr } from "../../i18n/core";
import { SectionTitle, date } from "../../components/ui";

/** I numeri di un'analisi: critiche, alte, sfruttate e correggibili, o «mai analizzata». */
function ScanColumn({
  label,
  scan,
  empty,
  testId,
}: {
  label: string;
  scan: VersionScan;
  empty: string;
  testId: string;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1" data-testid={testId}>
      <span className="label">{label}</span>
      {!scan.analyzed ? (
        <span className="text-[13px] text-flag">{empty}</span>
      ) : (
        <>
          <span className="flex flex-wrap gap-x-3 gap-y-0.5 text-[13.5px] tabular">
            <span className={scan.critical ? "font-semibold text-danger" : "text-muted"}>
              {tr("release.sicurezza.critiche", { count: scan.critical })}
            </span>
            <span className={scan.high ? "font-semibold" : "text-muted"}>
              {tr("release.sicurezza.high_pl", { count: scan.high })}
            </span>
            <span className={scan.kev ? "font-semibold text-danger" : "text-muted"}>
              {tr("release.sicurezza.kev", { count: scan.kev })}
            </span>
            <span className="text-muted">{tr("release.sicurezza.fixable", { count: scan.fixable })}</span>
          </span>
          {scan.scanned_at && (
            <span className="text-[12px] text-muted">
              {tr("release.sicurezza.analysis_of_the", {
                data: date(scan.scanned_at),
                scanner: scan.scanners.join(", "),
              })}
            </span>
          )}
        </>
      )}
    </div>
  );
}

/** «Sicurezza di questa versione»: le CVE al rilascio e oggi, la SBOM e i controlli. */
export function VersionSecurity({ d }: { d: ReleaseDetail }) {
  const s = d.security;
  const proofs = (
    <ArtifactEvidence
      anchor
      key={d.release.id}
      service={d.release.service_id}
      version={d.release.version}
      commit={d.release.commit}
      digest={d.release.digest}
    />
  );
  if (!s) return proofs;
  const before = s.at_release.critical + s.at_release.high;
  const now = s.today.critical + s.today.high;
  const delta = s.at_release.analyzed && s.today.analyzed ? now - before : 0;
  const checks = ["ok", "warn", "exception", "failed", "none"].includes(s.checks_status) ? s.checks_status : "none";
  return (
    <section
      className="flex min-w-0 flex-col gap-3"
      aria-label={tr("release.sicurezza.titolo")}
      data-testid="sicurezza-versione"
    >
      <SectionTitle
        aside={
          <Link
            to="/devsecops/vulnerabilities"
            search={{ view: "list", q: s.service }}
            className="text-[12.5px]"
            data-testid="sicurezza-versione-link"
          >
            {tr("release.sicurezza.see_vulnerability", { servizio: s.service })}
          </Link>
        }
      >
        {tr("release.sicurezza.titolo")}
      </SectionTitle>
      <div className="grid grid-cols-1 gap-x-8 gap-y-3 sm:grid-cols-2">
        <ScanColumn
          label={`${tr("release.sicurezza.at_release")} · ${date(d.release.at)}`}
          scan={s.at_release}
          empty={s.today.analyzed ? tr("release.sicurezza.none_first") : tr("release.sicurezza.never_analyzed")}
          testId="sicurezza-al-rilascio"
        />
        <ScanColumn
          label={tr("release.sicurezza.oggi")}
          scan={s.today}
          empty={tr("release.sicurezza.never_analyzed")}
          testId="sicurezza-oggi"
        />
      </div>
      {delta !== 0 && (
        <p className={`m-0 text-[13px] ${delta > 0 ? "font-semibold text-danger" : "text-ok"}`}>
          {delta > 0
            ? tr("release.sicurezza.new_since_then", { count: delta })
            : tr("release.sicurezza.less_since", { count: -delta })}
        </p>
      )}
      <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
        <li className={s.sbom ? "" : "text-muted"}>
          {s.sbom
            ? tr("release.sicurezza.sbom", {
                formato: s.sbom.format.toUpperCase(),
                count: s.sbom.components,
                data: date(s.sbom.received_at),
              })
            : tr("release.sicurezza.no_sbom")}
        </li>
        <li
          className={
            checks === "failed" || checks === "exception"
              ? "font-semibold text-danger"
              : checks === "none"
                ? "text-muted"
                : ""
          }
        >
          {tr(`release.sicurezza.controlli.${checks}` as "release.sicurezza.controlli.ok")}
        </li>
        {s.declared && (
          <li className="text-muted">
            {tr("release.sicurezza.declaredItems", { critiche: s.declared.critical, alte: s.declared.high })}
          </li>
        )}
      </ul>
      <p className="m-0 text-[12px] text-muted">{tr("release.sicurezza.only_to_decide")}</p>
      {proofs}
    </section>
  );
}

/** «Dove è arrivata»: per ogni ambiente il primo deploy riuscito della versione. */
export function Arrived({ d }: { d: ReleaseDetail }) {
  const list = d.arrived;
  if (!list) return null;
  return (
    <section
      className="flex min-w-0 flex-col gap-2"
      aria-label={tr("release.sicurezza.arrived.titolo")}
      data-testid="dove-arrivata"
    >
      <SectionTitle>{tr("release.sicurezza.arrived.titolo")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">
        {tr("release.sicurezza.arrived.aiuto", { versione: d.release.version, servizio: d.release.service })}
      </p>
      {list.length === 0 && <p className="m-0 text-muted">{tr("release.sicurezza.arrived.nessuna")}</p>}
      <ol className="m-0 flex list-none flex-col p-0">
        {list.map((a) => (
          <li
            key={a.environment}
            className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1.5 text-[13.5px]"
            data-testid="ambiente-arrivato"
          >
            <span className={`min-w-[90px] ${a.production ? "font-semibold" : ""}`}>
              {environmentName(a.environment)}
              {needsProductionLabel(a.environment, a.production) && (
                <span className="ml-2 border border-fg px-1 text-[11px] font-semibold">
                  {tr("release.sicurezza.arrived.produzione")}
                </span>
              )}
            </span>
            <span className="tabular">{tr("release.sicurezza.arrived.dal", { data: date(a.at) })}</span>
            {a.current ? (
              <span className="text-ok">{tr("release.sicurezza.arrived.gira")}</span>
            ) : a.replaced_by ? (
              <span className="text-muted">
                {tr("release.sicurezza.arrived.replaced", {
                  versione: a.replaced_by,
                  data: a.replaced_at ? date(a.replaced_at) : "—",
                })}
              </span>
            ) : a.retired_at ? (
              <span className="text-muted">
                {tr("release.sicurezza.arrived.decommissioned", { data: date(a.retired_at) })}
              </span>
            ) : null}
            {a.change && <span className="font-mono text-[12.5px]">{a.change}</span>}
            {a.approved_by && (
              <span className="text-[12.5px]">
                {tr("environments.installazioni.approvata", { nome: a.approved_by })}
              </span>
            )}
            {a.release_id && a.release_id !== d.release.id && (
              <Link to="/releases/$id" params={{ id: a.release_id }} className="text-[12.5px]">
                {tr("release.sicurezza.arrived.rilascio")}
              </Link>
            )}
          </li>
        ))}
      </ol>
    </section>
  );
}
