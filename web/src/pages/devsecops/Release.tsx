import { ArtifactEvidence } from "./ArtifactEvidence";
import { ItemProof, ScopeSummary } from "../../components/Scope";
// Pagina di un rilascio (/releases/$id): gli elementi che contiene, cioè i commit dello stesso
// servizio fra il rilascio precedente nello stesso ambiente e questo, e le note di rilascio
// generate, raggruppate in novità, correzioni e altro. Le note si copiano o si scaricano in
// Markdown; con l'AI accesa (funzione Bozze) «Riscrivi per il business» propone un testo da
// rileggere, mai salvato.
// Verifica per compiti (tema «Rilasci»): la pagina mostra anche il rilascio pianificato dal release
// manager (stesso indirizzo, id del piano), da dove arriva il rilascio (chi l'ha portato in
// produzione, il link all'esecuzione e al change esterno, cosa è solo dichiarato dalla pipeline) e
// permette al release manager di aggiungere e togliere elementi a mano, con il motivo.
import { environmentName, needsProductionLabel } from "../../components/environments";
import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { GateDelRilascio, useReleaseGate } from "./ReleaseGate";
import { detailChecks, gateCoverage } from "./releaseGateChecks";
import {
  grantorNames,
  releasesApi,
  type ReleaseDetail,
  type ReleaseItem,
  type VersionScan,
} from "../../api/releasesApi";
import { tr } from "../../i18n/core";
import { changeLabel, NOTE_GROUPS, notesFileName, releaseName, releaseNotesMarkdown } from "./releaseNotes";
import { aiApi } from "../../api/aiApi";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle, date } from "../../components/ui";
import { EntitySelect } from "../../components/select";
import { Markdown } from "../../components/markdown";
import { PageMarkdown } from "../../components/kbMarkdown";
import { useT } from "../../i18n/react";
import { ReleaseWindow } from "./ReleaseWindow";
import { crumbs } from "../../lib/crumbs";
import { fmtDateTime } from "../../i18n/format";
import { ChangeRequestLink } from "../change/ChangeRequestLink";
import { CancelEntry, LinkChange, EntryCancelled } from "./FixRelease";
import { ReleaseChangesSection } from "./ReleaseChanges";
import { RelatedDiagrams } from "../ea/Proposal";
import { useMe } from "../../shell";
import { moduleOn, pathOn } from "../../modules";
import { ManualNote, NextStepBox } from "./PlannedRelease";

const GROUPS = NOTE_GROUPS;

function download(name: string, text: string) {
  const url = URL.createObjectURL(new Blob([text], { type: "text/markdown;charset=utf-8" }));
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

function fileName(d: ReleaseDetail, suffix = ""): string {
  return notesFileName(d.release.service, d.release.version, suffix);
}

function CopyButton({ text, testId }: { text: string; testId?: string }) {
  const t = useT();
  const [done, setDone] = useState(false);
  return (
    <button
      type="button"
      className="btn"
      data-testid={testId}
      onClick={() => {
        void navigator.clipboard?.writeText(text).then(() => {
          setDone(true);
          window.setTimeout(() => setDone(false), 2000);
        });
      }}
    >
      {done ? t("releases.copiato") : t("releases.copy")}
    </button>
  );
}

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

function ChangeLine({ d }: { d: ReleaseDetail }) {
  const t = useT();
  const r = d.release;
  const me = useMe();
  if (!r.change || !pathOn(me.data, "/change/calendar")) return null;
  return (
    <>
      <p className="m-0 text-[13px]">
        {/* Quando il numero della change è la chiave della richiesta (change legata per chiave),
            si mostra una volta sola, come link alla richiesta. */}
        {((d.can_link_request && !r.change.element_key) || r.change.request_key !== r.change.number) && (
          <span className="font-mono">{r.change.number}</span>
        )}
        {r.change.request_key && !d.can_link_request && (
          <>
            {r.change.request_key !== r.change.number && " · "}
            <Link to="/e/$key" params={{ key: r.change.request_key }}>
              {r.change.request_key} {r.change.request_title}
            </Link>
          </>
        )}
        {r.change.element_key && (
          <>
            {(!d.can_link_request || r.change.request_key !== r.change.number) && " · "}
            <Link to="/e/$key" params={{ key: r.change.element_key }} data-testid="link-change-elemento">
              {t("releases.pianificato.passo.open_change", { numero: r.change.element_key })}
            </Link>
          </>
        )}
        {" · "}
        <Link to="/change/$number/certification" params={{ number: r.change.number }} data-testid="link-certificazione">
          {t("releases.certificazione")}
        </Link>
      </p>
      {/* Chi lavora sulla richiesta (o il release manager) collega qui il change del rilascio. */}
      {moduleOn(me.data, "demand") && d.can_link_request && (
        <ChangeRequestLink
          number={r.change.number}
          request={r.change.request_key ? { key: r.change.request_key, title: r.change.request_title ?? "" } : null}
          canLink
          className="text-[13px]"
        />
      )}
      {/* Il change sbagliato si cambia anche a rilascio uscito (release_void.go). */}
      {d.can_set_change && <LinkChange releaseId={d.release.id} has current={r.change.number} />}
    </>
  );
}

/** «Quando esce»: la finestra con data e ora, dal change o dal piano; senza, dice come scriverla. */
function ScheduledWindowLine({ d }: { d: ReleaseDetail }) {
  const t = useT();
  const open = d.plan?.status === "planned";
  const change = d.release.change;
  if (!d.scheduled_window && !open) return null;
  return (
    <p className="m-0 text-[14px]" data-testid="finestra-quando">
      <span className="label mr-2">{t("releases.finestra.etichetta")}</span>
      {d.scheduled_window ? (
        <ReleaseWindow f={d.scheduled_window} change={change?.number} className="tabular" />
      ) : (
        <span className="text-muted">
          {change?.element_key ? (
            <>
              {t("releases.finestra.no_change_request", { change: changeLabel(change) })}{" "}
              <Link to="/e/$key" params={{ key: change.element_key }} data-testid="compila-finestra-change">
                {t("releases.finestra.fill_in_change")}
              </Link>
            </>
          ) : d.can_manage ? (
            t("releases.finestra.no_change")
          ) : (
            t("releases.finestra.nessuna")
          )}
        </span>
      )}
    </p>
  );
}

/** Il rilascio pianificato che la pipeline non ha ancora dichiarato (o annullato). */
function PlanBody({ d, id }: { d: ReleaseDetail; id: string }) {
  const t = useT();
  const qc = useQueryClient();
  const p = d.plan!;
  const [cancelling, setCancelling] = useState(false);
  const [reason, setReason] = useState("");
  const cancel = useMutation({
    mutationFn: () => releasesApi.cancelPlan(p.id, reason.trim()),
    onSuccess: (res) => {
      qc.setQueryData(["release", id], res);
      void qc.invalidateQueries({ queryKey: ["scope"] });
      void qc.invalidateQueries({ queryKey: ["releases"] });
      setCancelling(false);
    },
  });
  const where = p.application ?? p.space ?? "";
  return (
    <section className="flex flex-col gap-1.5" aria-label={t("releases.dettagli")} data-testid="rilascio-pianificato">
      <p className="m-0 flex flex-wrap items-baseline gap-x-3 gap-y-1 text-[14px]">
        <span className={p.status === "cancelled" ? "text-muted line-through" : "font-semibold text-accent"}>
          {p.status === "cancelled" ? t("releases.manage.stato.cancelled") : t("releases.manage.stato.planned")}
        </span>
        <span className={p.production ? "font-semibold" : "text-muted"}>{environmentName(p.environment)}</span>
        <span className="tabular">
          {p.planned_for ? t("releases.manage.previsto", { data: date(p.planned_for) }) : t("releases.manage.no_date")}
        </span>
        {where && <span className="text-muted">{where}</span>}
      </p>
      <ScheduledWindowLine d={d} />
      <p className="m-0 text-[13px] text-muted">
        {p.created_by
          ? t("releases.manage.planned_by", { nome: p.created_by, quando: fmtDateTime(p.created_at) })
          : t("releases.manage.planned_on", { quando: fmtDateTime(p.created_at) })}
      </p>
      {p.asset && (
        <p className="m-0 text-[13.5px]">
          <Link to="/releases" search={{ release: p.change?.id }}>
            {t("panels.rel.part_of", { asset: p.asset.title })}
          </Link>
        </p>
      )}
      <ChangeLine d={d} />
      {/* Senza change lo dice già il «Prossimo passo»; qui solo se il riquadro non c'è. */}
      {!d.release.change && !d.next && (
        <p className="m-0 text-[13px] text-flag">{t("releases.pianificato.no_change")}</p>
      )}
      {p.status === "planned" && (
        <p className="m-0 max-w-3xl text-[13px] text-muted">
          {t("releases.manage.hook", { versione: p.version, ambiente: environmentName(p.environment) })}
        </p>
      )}
      {p.status === "cancelled" && (
        <p className="m-0 text-[13px]">
          {t("releases.manage.cancelled_by", {
            nome: p.cancelled_by ?? "—",
            quando: p.cancelled_at ? fmtDateTime(p.cancelled_at) : "",
            motivo: p.cancel_reason ?? "",
          })}
        </p>
      )}
      {p.status === "planned" && d.can_manage && !cancelling && (
        <button
          type="button"
          className="self-start text-[12.5px] text-muted underline"
          onClick={() => setCancelling(true)}
        >
          {t("releases.manage.annulla")}
        </button>
      )}
      {cancelling && (
        <form
          className="flex max-w-2xl flex-wrap items-end gap-2"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            cancel.mutate();
          }}
        >
          <label className="flex min-w-[260px] flex-1 flex-col gap-1">
            <span className="label">{t("releases.manage.cancel_reason")}</span>
            <input
              className="field"
              required
              maxLength={1000}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
          </label>
          <button className="btn" disabled={!reason.trim() || cancel.isPending}>
            {t("releases.manage.cancel_confirm")}
          </button>
          <button type="button" className="btn" onClick={() => setCancelling(false)}>
            {t("selectors.annulla")}
          </button>
          <div className="basis-full">
            <ErrorNote error={cancel.error} />
          </div>
        </form>
      )}
    </section>
  );
}

/**
 * Da dove arriva il rilascio (difetto 5 della verifica): chi l'ha portato in produzione e con quale
 * esecuzione, il change nello strumento esterno, e cosa è solo dichiarato dalla pipeline.
 */
function Provenance({ d }: { d: ReleaseDetail }) {
  const t = useT();
  const r = d.release;
  const declared = r.requested_by || r.approved_by;
  return (
    <section
      className="flex max-w-3xl flex-col gap-1 border-l-2 border-rule pl-3 text-[13px]"
      aria-label={t("releases.manage.source.titolo")}
      data-testid="provenienza-rilascio"
    >
      <p className="m-0 font-semibold">{t("releases.manage.source.titolo")}</p>
      {r.manual ? (
        <>
          <p className="m-0">
            {t("releases.pianificato.source_manual", {
              ambiente: environmentName(r.environment),
              data: fmtDateTime(r.at),
            })}
          </p>
          <ManualNote m={r.manual} className="m-0 block font-semibold text-flag" />
        </>
      ) : (
        <p className="m-0">
          {r.environment
            ? t("releases.manage.source.pipeline", { ambiente: environmentName(r.environment), data: date(r.at) })
            : t("environments.pubblicata.source", { data: date(r.at) })}
          {r.received_by ? ` ${t("releases.manage.source.sent_by", { nome: r.received_by })}` : ""}
        </p>
      )}
      {(r.release_url || r.pull_request || d.change_url) && (
        <p className="m-0 flex flex-wrap gap-x-4 gap-y-1">
          {r.release_url && (
            <a href={r.release_url} target="_blank" rel="noopener noreferrer">
              {t("releases.manage.source.esecuzione")}
            </a>
          )}
          {r.pull_request && (
            <a href={r.pull_request} target="_blank" rel="noopener noreferrer">
              {t("releases.manage.source.pull_request")}
            </a>
          )}
          {d.change_url && r.change && (
            <a href={d.change_url} target="_blank" rel="noopener noreferrer" data-testid="change-esterno">
              {t("releases.manage.source.change_external", { numero: r.change.number })}
            </a>
          )}
        </p>
      )}
      {declared && (
        <p className="m-0 text-muted">
          {t("releases.manage.source.stated", {
            richiesto: r.requested_by ?? "—",
            approvato: r.approved_by ?? "—",
            quando: r.approved_at ? date(r.approved_at) : "—",
          })}
        </p>
      )}
      {!r.change && (
        <p className="m-0 text-muted">
          {t(r.manual ? "releases.pianificato.no_change_manually" : "releases.manage.source.no_change")}
        </p>
      )}
      {!r.change && d.can_set_change && <LinkChange releaseId={r.id} has={false} />}
      {d.plan && (
        <p className="m-0 text-muted">
          {t("releases.manage.source.da_piano", {
            nome: d.plan.created_by ?? "—",
            quando: d.plan.attached_at ? fmtDateTime(d.plan.attached_at) : "",
          })}
        </p>
      )}
    </section>
  );
}

/** «Bloccato dal gate: perché» e chi ha accettato di andare avanti: in alto, subito dopo il prossimo passo. */
function GateBox({ d }: { d: ReleaseDetail }) {
  const items = detailChecks(d);
  const index = useReleaseGate(items);
  return <GateDelRilascio coverage={gateCoverage(items, index)} summary />;
}

function ReleaseBody({ d, id }: { d: ReleaseDetail; id: string }) {
  const t = useT();
  const r = d.release;
  const w = d.window;
  if (d.plan && d.plan.status !== "released") {
    return (
      <>
        <ScopeSummary d={d} />
        <Items d={d} id={id} />
        <NextStepBox d={d} id={id} />
        <PlanBody d={d} id={id} />
        <GateBox d={d} />
        <Notes d={d} />
      </>
    );
  }
  return (
    <>
      <ScopeSummary d={d} />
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
      <GateBox d={d} />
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
      <Provenance d={d} />
      <CancelEntry d={d} id={id} />
      <VersionSecurity d={d} />
      <Arrived d={d} />
      <ReleaseChangesSection d={d} />
      <Items d={d} id={id} />
      <Notes d={d} />
    </>
  );
}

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
function VersionSecurity({ d }: { d: ReleaseDetail }) {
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
function Arrived({ d }: { d: ReleaseDetail }) {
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

function Items({ d, id }: { d: ReleaseDetail; id: string }) {
  const t = useT();
  const [adding, setAdding] = useState(false);
  const open = d.plan?.status !== "cancelled";
  return (
    <section
      className="flex min-w-0 flex-col gap-3"
      aria-label={t("releases.elementi")}
      data-testid="elementi-rilascio"
    >
      <SectionTitle
        aside={
          <span className="flex flex-wrap items-center gap-3">
            <span className="font-mono text-[12px] text-muted tabular">
              {t("releases.count", { count: d.items.length, commit: d.commits })}
            </span>
            {d.can_manage && open && !adding && (
              <button
                type="button"
                className="btn py-1 text-[12.5px]"
                onClick={() => setAdding(true)}
                data-testid="aggiungi-elementi"
              >
                {t("releases.manage.elementi.add")}
              </button>
            )}
          </span>
        }
      >
        {t("releases.elementi")}
      </SectionTitle>
      {adding && <AddItem d={d} id={id} onClose={() => setAdding(false)} />}
      {!d.can_manage && open && (
        <p className="m-0 max-w-2xl text-[12.5px] text-muted">
          {t("releases.manage.elementi.no_role", {
            nomi: grantorNames(d.grantors, t("releases.manage.ruolo.amministratore")),
          })}
        </p>
      )}
      {d.items.length === 0 && (
        <p className="m-0 max-w-2xl text-muted">
          {t(d.plan?.status === "planned" ? "releases.scope.empty" : "releases.no_element")}
        </p>
      )}
      {GROUPS.map((g) => {
        const items = d.items.filter((i) => i.group === g);
        if (items.length === 0) return null;
        return (
          <div key={g} className="flex flex-col gap-1">
            <h3 className="label m-0">{t(`releases.gruppo.${g}`)}</h3>
            <ul className="m-0 flex list-none flex-col p-0">
              {items.map((i) => (
                <ItemRow key={i.id} d={d} i={i} id={id} canManage={!!d.can_manage} />
              ))}
            </ul>
          </div>
        );
      })}
      {d.hidden > 0 && <p className="m-0 text-[12.5px] text-muted">{t("releases.hidden", { n: d.hidden })}</p>}
    </section>
  );
}

/** «Aggiungi elementi»: selettore per nome e motivo; resta aperto per aggiungerne altri. */
function AddItem({ d, id, onClose }: { d: ReleaseDetail; id: string; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [element, setElement] = useState("");
  const [reason, setReason] = useState("");
  const [done, setDone] = useState("");
  const optional = d.plan?.status === "planned" && !d.plan.frozen_at;
  const add = useMutation({
    mutationFn: () =>
      releasesApi.addItem(
        d.plan && d.plan.status === "planned" ? d.plan.id : d.release.id,
        element,
        reason.trim() || (optional ? t("releases.scope.plan") : ""),
      ),
    onSuccess: (res) => {
      qc.setQueryData(["release", id], res);
      void qc.invalidateQueries({ queryKey: ["scope"] });
      void qc.invalidateQueries({ queryKey: ["releases"] });
      void qc.invalidateQueries({ queryKey: ["certification"] });
      const added = res.items.find((i) => i.id === element);
      setDone(added ? `${added.key} ${added.title}` : "");
      setElement("");
    },
  });
  return (
    <form
      className="flex max-w-3xl flex-col gap-2 border border-hair p-3"
      data-testid="form-aggiungi-elemento"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        add.mutate();
      }}
    >
      <p className="m-0 text-[12.5px] text-muted">
        {t(optional ? "releases.scope.empty" : "releases.manage.elementi.aiuto")}
      </p>
      <div className="flex flex-wrap items-end gap-2">
        <label className="flex min-w-[260px] flex-[2_1_260px] flex-col gap-1">
          <span className="label">{t("releases.manage.elementi.elemento")}</span>
          <EntitySelect
            kind="element"
            memory="rilascio-elemento"
            value={element}
            onChange={setElement}
            placeholder={t("releases.manage.elementi.cerca")}
          />
        </label>
        <label className="flex min-w-[220px] flex-[2_1_220px] flex-col gap-1">
          <span className="label">{t("releases.manage.elementi.motivo")}</span>
          <input
            className="field"
            maxLength={1000}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder={t(optional ? "releases.scope.optional" : "releases.manage.elementi.reason_example")}
          />
        </label>
        <button
          className="btn btn-primary"
          disabled={!element || (!optional && !reason.trim()) || add.isPending}
          data-testid="conferma-aggiungi"
        >
          {t("releases.manage.elementi.conferma")}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {t("releases.manage.elementi.close")}
        </button>
      </div>
      {done && !add.isPending && (
        <p role="status" className="m-0 text-[12.5px] text-ok">
          {t("releases.manage.elementi.added_m", { elemento: done })}
        </p>
      )}
      <ErrorNote error={add.error} />
    </form>
  );
}

function ItemRow({ i, id, canManage, d }: { d: ReleaseDetail; i: ReleaseItem; id: string; canManage: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const [removing, setRemoving] = useState(false);
  const [reason, setReason] = useState("");
  const remove = useMutation({
    mutationFn: () => releasesApi.removeItem(i.manual!.id, reason.trim()),
    onSuccess: (res) => {
      qc.setQueryData(["release", id], res);
      void qc.invalidateQueries({ queryKey: ["scope"] });
      void qc.invalidateQueries({ queryKey: ["releases"] });
      void qc.invalidateQueries({ queryKey: ["certification"] });
    },
  });
  return (
    <li
      className="grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-2 sm:grid-cols-[90px_minmax(0,1fr)_auto]"
      data-testid="voce-rilascio"
    >
      <Link to="/e/$key" params={{ key: i.key }} className="font-mono text-[12.5px]">
        {i.key}
      </Link>
      <span className="col-span-2 min-w-0 break-words text-[13.5px] sm:col-span-1 sm:row-start-1 sm:col-start-2">
        {i.title}
        {i.continues && <span className="ml-2 text-[12px] text-muted">{t("releases.continua")}</span>}
        {i.manual && (
          <span className="block text-[12px] text-muted" data-testid="aggiunto-a-mano">
            {t("releases.manage.elementi.a_mano", {
              nome: i.manual.by ?? "—",
              data: date(i.manual.at),
              motivo: i.manual.reason,
            })}
            {canManage && !removing && (
              <>
                {" "}
                <button
                  type="button"
                  className="text-accent underline"
                  onClick={() => setRemoving(true)}
                  data-testid="togli-elemento"
                >
                  {t("releases.manage.elementi.drop")}
                </button>
              </>
            )}
          </span>
        )}
        {removing && (
          <form
            className="mt-1 flex flex-wrap items-end gap-2"
            onSubmit={(e: FormEvent) => {
              e.preventDefault();
              remove.mutate();
            }}
          >
            <label className="flex min-w-[220px] flex-1 flex-col gap-1">
              <span className="label">{t("releases.manage.elementi.drop_reason")}</span>
              <input
                className="field"
                required
                maxLength={1000}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </label>
            <button className="btn" disabled={!reason.trim() || remove.isPending}>
              {t("releases.manage.elementi.drop_confirm")}
            </button>
            <button type="button" className="btn" onClick={() => setRemoving(false)}>
              {t("selectors.annulla")}
            </button>
            <span className="basis-full">
              <ErrorNote error={remove.error} />
            </span>
          </form>
        )}
      </span>
      <span className="text-right text-[12px] text-muted sm:row-start-1 sm:col-start-3">
        {i.type_name}
        {i.state ? ` · ${i.state}` : ""}
      </span>
      <ItemProof i={i} d={d} />
    </li>
  );
}

function Notes({ d }: { d: ReleaseDetail }) {
  const t = useT();
  const md = releaseNotesMarkdown(
    d,
    (k, p) =>
      t(k as Parameters<typeof t>[0], p?.ambiente ? { ...p, ambiente: environmentName(String(p.ambiente)) } : p),
    date,
  );
  const status = useQuery({ queryKey: ["ai-status"], queryFn: aiApi.status, staleTime: 60_000, retry: false });
  const st = status.data;
  const canRewrite = !!st?.enabled && !!st.features?.drafts && st.budget.state !== "blocked" && d.items.length > 0;
  const [hint, setHint] = useState("");
  // Le note si leggono formattate; il Markdown (quello che si copia e si scarica) a richiesta.
  const [source, setSource] = useState(false);
  const rewrite = useMutation({ mutationFn: () => releasesApi.businessNotes(d.release.id, hint) });
  return (
    <section className="flex min-w-0 flex-col gap-3" aria-label={t("releases.note.titolo")} data-testid="note-rilascio">
      <SectionTitle
        aside={
          <span className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn"
              aria-pressed={source}
              onClick={() => setSource((v) => !v)}
              data-testid="note-sorgente"
            >
              {t(source ? "releases.note.formatted" : "releases.note.source")}
            </button>
            <CopyButton text={md} testId="copia-note" />
            <button type="button" className="btn" onClick={() => download(fileName(d), md)}>
              {t("releases.download")}
            </button>
          </span>
        }
      >
        {t("releases.note.titolo")}
      </SectionTitle>
      {source ? (
        <pre
          className="m-0 max-h-[420px] overflow-auto whitespace-pre-wrap break-words border border-hair bg-side p-3 font-mono text-[12.5px]"
          data-testid="note-markdown"
        >
          {md}
        </pre>
      ) : (
        <div className="max-h-[420px] overflow-auto border border-hair p-3 text-[13.5px]" data-testid="note-markdown">
          <PageMarkdown text={md} compact />
        </div>
      )}
      {canRewrite && (
        <div className="flex flex-col gap-2" data-testid="note-business">
          <div className="flex flex-wrap items-end gap-2">
            <label className="flex min-w-[220px] flex-1 flex-col gap-1 text-[12.5px]">
              <span className="text-muted">{t("releases.business.directions")}</span>
              <input
                className="field min-w-0"
                value={hint}
                maxLength={500}
                onChange={(e) => setHint(e.target.value)}
                placeholder={t("releases.business.esempio")}
              />
            </label>
            <button type="button" className="btn" disabled={rewrite.isPending} onClick={() => rewrite.mutate()}>
              {rewrite.isPending ? t("releases.business.in_progress") : t("releases.business.rewrite")}
            </button>
          </div>
          <ErrorNote error={rewrite.error} />
          {rewrite.data && (
            <div className="flex flex-col gap-2 border border-hair p-3" data-testid="proposta-business">
              <p className="label m-0">{t("releases.business.proposta")}</p>
              <div className="text-[13.5px]">
                <Markdown text={rewrite.data.text} />
              </div>
              <div className="flex flex-wrap gap-2">
                <CopyButton text={rewrite.data.text} />
                <button
                  type="button"
                  className="btn"
                  onClick={() => download(fileName(d, "-business"), rewrite.data.text + "\n")}
                >
                  {t("releases.download")}
                </button>
                <button type="button" className="btn" onClick={() => rewrite.reset()}>
                  {t("releases.business.discard")}
                </button>
              </div>
            </div>
          )}
        </div>
      )}
    </section>
  );
}
