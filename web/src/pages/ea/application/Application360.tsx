// La vista unica dell'applicazione: ciò che richiede azione in cima e un riquadro per area che porta al dettaglio.
// Una richiesta sola (summaryApi.ts): i numeri vengono dalle funzioni delle pagine che li mostrano.
import { Suspense, lazy, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import type { ElementDetail } from "../../../api";
import { tabApi, type App360, type App360Node, type SummaryAction } from "../../../api/summaryApi";
import { environmentName } from "../../../components/environments";
import { Criticality, ErrorNote, Loading, ago } from "../../../components/ui";
import { lookup, tr } from "../../../i18n/core";
import { useT } from "../../../i18n/react";
import { Actions, Block, BriefKey, RiskList, Stat, ToTab, keyCls, type SummaryTab } from "../../demand/summaryParts";
import { dataText } from "../ApplicationData";

// Il blocco «Continuità» dell'applicazione, con il suo modulo.
const ContinuityBlock = lazy(() =>
  import("../../continuity/ContinuityBlock").then((m) => ({ default: m.ContinuityBlock })),
);
// Fornitore delegato a cui è affidata l'applicazione (fornitori/AssignedTo.tsx).
const AssignedTo = lazy(() => import("../../suppliers/AssignedTo").then((m) => ({ default: m.AssignedTo })));

export function Application360({ detail, onTab }: { detail: ElementDetail; onTab: (t: SummaryTab) => void }) {
  const key = detail.element.key || detail.element.id;
  const q = useQuery({ queryKey: ["element", key, "360"], queryFn: () => tabApi.application(key) });
  if (q.isPending) return <Loading className="text-muted" />;
  if (!q.data) return <ErrorNote error={q.error} />;
  return <Application360Body detail={detail} s={q.data} onTab={onTab} />;
}

function Application360Body({
  detail,
  s,
  onTab,
}: {
  detail: ElementDetail;
  s: App360;
  onTab: (t: SummaryTab) => void;
}) {
  const t = useT();
  const app = detail.application;
  const name = detail.element.title;
  // Dove porta ogni azione: una scheda della stessa pagina o la pagina che la risolve.
  const open = (a: SummaryAction): ReactNode => {
    switch (a.kind) {
      case "vuln_overdue":
      case "vuln_critical":
      case "vuln_kev":
        return (
          <Link to="/devsecops/vulnerabilities" search={{ view: "list", q: name }} className="btn no-underline">
            {t("summary.open")}
          </Link>
        );
      case "pipeline_gap":
        return (
          <Link to="/settings/devsecops/policy" search={{ tab: "adherence" }} className="btn no-underline">
            {t("summary.open")}
          </Link>
        );
      case "incident_open":
        return s.incidents[0] && !s.incidents[0].no_access ? (
          <Link to="/e/$key" params={{ key: s.incidents[0].key }} className="btn no-underline">
            {t("summary.open")}
          </Link>
        ) : (
          <span />
        );
      case "risk_over": {
        const r = s.risks.find((x) => x.over_appetite);
        return r && !r.no_access ? (
          <Link to="/e/$key" params={{ key: r.key }} className="btn no-underline">
            {t("summary.open")}
          </Link>
        ) : (
          <span />
        );
      }
      case "controls_invalid":
      case "compliance_gap":
        return (
          <Link
            to="/compliance"
            search={{ tab: "applications", perimeter: `application:${s.key}` }}
            className="btn no-underline"
          >
            {t("summary.open")}
          </Link>
        );
      default:
        return <ToTab tab={a.tab} onTab={onTab} />;
    }
  };
  const v = s.vulns;
  const vulnAttn = !!v && (v.overdue > 0 || v.critical_open > 0);
  const gateAttn = !!s.gate && (s.gate.failing > 0 || s.gate.overrides_pending > 0);
  const pipeAttn =
    !!s.pipeline && s.pipeline.configured && (s.pipeline.status === "partial" || s.pipeline.status === "out_of_policy");
  const compAttn = !!s.compliance && (s.compliance.controls_invalid > 0 || s.compliance.gaps > 0);
  const relAttn = !!s.releases && (s.releases.services === 0 || s.releases.stale > 0);
  const blocks: { attn: boolean; node: ReactNode }[] = [];
  const add = (attn: boolean, node: ReactNode) => blocks.push({ attn, node });

  // Il software di terze parti ha la sua scheda («Software di terze parti»): questi numeri la duplicano.
  if (v && detail.application?.origin !== "third_party") {
    add(
      vulnAttn,
      <Block
        key="vulns"
        title={t("summary.app.vulns")}
        attention={vulnAttn}
        aside={
          <Link to="/devsecops/vulnerabilities" search={{ view: "list", q: name }} className="text-[12.5px]">
            {t("summary.app.vulnAll")}
          </Link>
        }
      >
        <dl className="m-0 grid grid-cols-2 gap-x-4 gap-y-3 sm:grid-cols-4">
          <Stat label={t("summary.app.vulnOpen")} value={v.open} />
          <Stat label={t("summary.app.vulnOverdue")} value={v.overdue} tone={v.overdue > 0 ? "danger" : undefined} />
          <Stat label={t("summary.app.vulnSoon")} value={v.soon} tone={v.soon > 0 ? "flag" : undefined} />
          <Stat
            label={t("summary.app.vulnCritical")}
            value={v.critical_open}
            tone={v.critical_open > 0 ? "danger" : undefined}
          />
        </dl>
        {v.critical_open > 0 && (
          <p className="m-0 text-[12.5px] text-muted">{t("summary.app.vulnProd", { count: v.critical_prod })}</p>
        )}
        {v.items.length === 0 ? (
          <p className="m-0 text-muted">{t("summary.app.vulnNone")}</p>
        ) : (
          <ul className="m-0 flex list-none flex-col p-0">
            {v.items.map((i) => (
              <li key={i.id} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
                <Link
                  to="/devsecops/vulnerabilities"
                  search={{ view: "list", q: i.cve }}
                  className={`${keyCls} no-underline`}
                >
                  {i.cve}
                </Link>
                <span className="min-w-0 flex-[1_1_10rem] break-words">{i.package ?? ""}</span>
                <span className="text-[12.5px] text-muted">
                  {lookup(`summary.app.sev.${i.severity}`) ?? i.severity}
                  {i.overdue ? (
                    <>
                      {" "}
                      · <span className="font-semibold text-danger">{t("summary.app.vulnLate")}</span>
                    </>
                  ) : i.days_left != null ? (
                    <> · {t("summary.app.vulnDays", { count: i.days_left })}</>
                  ) : null}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Block>,
    );
  }

  if (s.releases) {
    const r = s.releases;
    add(
      relAttn,
      <Block
        key="releases"
        title={t("summary.app.releases")}
        attention={relAttn}
        aside={
          <button type="button" className="text-[12.5px] text-accent underline" onClick={() => onTab("production")}>
            {t("summary.app.releasesAll")}
          </button>
        }
      >
        {r.latest.length === 0 ? (
          <p className="m-0 text-muted">{t("summary.app.releasesNone")}</p>
        ) : (
          <ul className="m-0 flex list-none flex-col p-0">
            {r.latest.map((x, i) => (
              <li key={`${x.service}-${x.version}-${i}`} className="flex flex-col border-b border-hair py-1.5">
                <span className="break-words">
                  {t("summary.app.releaseLine", {
                    service: x.service,
                    version: x.version,
                    env: environmentName(x.environment),
                  })}
                </span>
                <span className="text-[12.5px] text-muted">
                  {ago(x.at)}
                  {x.request_key && <> · {t("summary.app.releaseRequest", { key: x.request_key })}</>}
                </span>
              </li>
            ))}
          </ul>
        )}
        <p className="m-0 text-[12.5px] text-muted">
          {t("summary.app.releaseServices", { count: r.services })}
          {r.stale > 0 && (
            <>
              {" "}
              · <span className="text-flag">{t("summary.app.releaseStale", { count: r.stale })}</span>
            </>
          )}
          {r.unscanned > 0 && <> · {t("summary.app.releaseUnscanned", { count: r.unscanned })}</>}
        </p>
      </Block>,
    );
  }

  if (s.gate) {
    const g = s.gate;
    add(
      gateAttn,
      <Block
        key="gate"
        title={t("summary.app.gate")}
        attention={gateAttn}
        aside={
          <button type="button" className="text-[12.5px] text-accent underline" onClick={() => onTab("gate")}>
            {t("summary.app.gateAll")}
          </button>
        }
      >
        {g.cells.length === 0 ? (
          <p className="m-0 text-muted">{t("summary.app.gateNone")}</p>
        ) : (
          <ul className="m-0 flex list-none flex-col p-0">
            {g.cells.map((c) => (
              <li key={c.environment} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
                <span className={`min-w-0 flex-1 ${c.result === "fail" ? "font-semibold text-danger" : ""}`}>
                  {t("summary.app.gateCell", {
                    env: environmentName(c.environment),
                    result: c.result
                      ? (lookup(`summary.app.gateResult.${c.result}`) ?? c.result)
                      : t("summary.app.gateNoDecision"),
                  })}
                </span>
                {c.version && <span className="font-mono text-[11.5px] text-muted">{c.version}</span>}
              </li>
            ))}
          </ul>
        )}
        {g.overrides_pending > 0 && (
          <p className="m-0 text-[12.5px] text-flag">
            {t("summary.app.gateOverrides", { count: g.overrides_pending })}
          </p>
        )}
      </Block>,
    );
  }

  if (s.pipeline) {
    const p = s.pipeline;
    add(
      pipeAttn,
      <Block
        key="pipeline"
        title={t("summary.app.pipeline")}
        attention={pipeAttn}
        aside={
          <Link to="/settings/devsecops/policy" search={{ tab: "adherence" }} className="text-[12.5px]">
            {t("summary.app.pipelineAll")}
          </Link>
        }
      >
        {!p.configured ? (
          <p className="m-0 text-muted">{t("summary.app.pipelineNone")}</p>
        ) : (
          <>
            <p className="m-0">
              <span className={`font-semibold ${p.status === "adherent" ? "text-ok" : "text-flag"}`}>
                {lookup(`summary.app.pipelineStatus.${p.status}`) ?? p.status}
              </span>
              <span className="text-muted"> · {t("summary.app.pipelineClass", { class: p.class })}</span>
            </p>
            {p.missing.length > 0 ? (
              <p className="m-0 text-[12.5px] text-muted">
                {t("summary.app.pipelineMissing", { list: p.missing.join(", ") })}
              </p>
            ) : p.status === "adherent" ? (
              <p className="m-0 text-[12.5px] text-muted">{t("summary.app.pipelineOk")}</p>
            ) : (
              <p className="m-0 text-[12.5px] text-muted">{t("summary.app.pipelineNoRun")}</p>
            )}
          </>
        )}
      </Block>,
    );
  }

  if (s.has_compliance) {
    const c = s.compliance;
    add(
      compAttn,
      <Block
        key="compliance"
        title={t("summary.app.compliance")}
        attention={compAttn}
        aside={
          <Link
            to="/compliance"
            search={{ tab: "applications", perimeter: `application:${s.key}` }}
            className="text-[12.5px]"
          >
            {t("summary.app.complianceAll")}
          </Link>
        }
      >
        {!c || c.applicable === 0 ? (
          <p className="m-0 text-muted">{t("summary.app.complianceNone")}</p>
        ) : (
          <>
            <p className="m-0 font-semibold">
              {t("summary.app.complianceLine", { percent: c.percent, covered: c.covered, applicable: c.applicable })}
            </p>
            <ul className="m-0 flex list-none flex-col p-0">
              {c.controls.map((x) => (
                <li key={x.key} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
                  <Link to="/e/$key" params={{ key: x.key }} className={`${keyCls} no-underline`}>
                    {x.key}
                  </Link>
                  <span className="min-w-0 flex-[1_1_10rem] break-words">{x.title}</span>
                  <span className={`text-[12.5px] ${x.valid ? "text-muted" : "font-semibold text-flag"}`}>
                    {x.valid ? t("summary.app.controlValid") : t("summary.app.controlInvalid")}
                  </span>
                </li>
              ))}
            </ul>
          </>
        )}
      </Block>,
    );
  }

  if (s.has_risks) {
    const over = s.risks.some((r) => r.over_appetite);
    add(
      over,
      <Block key="risks" title={t("summary.app.risks")} attention={over}>
        <RiskList items={s.risks} empty={t("summary.app.risksNone")} />
      </Block>,
    );
  }

  if (s.has_incidents) {
    add(
      s.incidents_open > 0,
      <Block key="incidents" title={t("summary.app.incidents")} attention={s.incidents_open > 0}>
        {s.incidents.length === 0 ? (
          <p className="m-0 text-muted">{t("summary.app.incidentsNone")}</p>
        ) : (
          <ul className="m-0 flex list-none flex-col p-0">
            {s.incidents.map((i) => (
              <li key={i.key} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
                <BriefKey k={i.key} noAccess={i.no_access} />
                <span className="min-w-0 flex-[1_1_10rem] break-words">{i.title}</span>
                <span className="text-[12.5px] text-muted">
                  {i.state}
                  {i.major && (
                    <>
                      {" "}
                      · <span className="font-semibold text-danger">{t("summary.app.incidentMajor")}</span>
                    </>
                  )}{" "}
                  · {ago(i.detected_at)}
                  {i.no_access && <> · {t("reads.link.noAccess")}</>}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Block>,
    );
  }

  add(
    false,
    <Block
      key="requests"
      title={t("summary.app.requests")}
      aside={
        s.requests_open > 5 ? (
          <span className="font-mono text-[11.5px] text-muted tabular">{s.requests_open}</span>
        ) : undefined
      }
    >
      {s.requests.length === 0 ? (
        <p className="m-0 text-muted">{t("summary.app.requestsNone")}</p>
      ) : (
        <ul className="m-0 flex list-none flex-col p-0">
          {s.requests.map((r) => (
            <li key={r.key} className="flex flex-col border-b border-hair py-1.5">
              <span className="flex flex-wrap items-baseline gap-x-2">
                <Link to="/e/$key" params={{ key: r.request_key }} className={`${keyCls} no-underline`}>
                  {r.request_key}
                </Link>
                <span className="min-w-0 flex-[1_1_10rem] break-words">{r.request_title}</span>
              </span>
              <span className="text-[12.5px] text-muted">
                <Link to="/e/$key" params={{ key: r.key }} className="text-muted">
                  {r.key}
                </Link>{" "}
                · {t("summary.app.requestLine", { request: r.state, stage: r.request_state })}
              </span>
            </li>
          ))}
        </ul>
      )}
    </Block>,
  );

  if (s.deps) add(false, <DepsBlock key="deps" name={name} deps={s.deps} />);

  if (s.has_documents) {
    add(
      false,
      <Block key="docs" title={t("summary.app.documents")}>
        {s.documents.length === 0 ? (
          <p className="m-0 text-muted">{t("summary.app.documentsNone")}</p>
        ) : (
          <ul className="m-0 flex list-none flex-col p-0">
            {s.documents.map((d) => (
              <li key={d.key} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
                <Link to="/documents/$key" params={{ key: d.key }} className={`${keyCls} no-underline`}>
                  {d.key}
                </Link>
                <span className="min-w-0 flex-[1_1_10rem] break-words">{d.title}</span>
                <span className="text-[12.5px] text-muted">
                  {d.space}
                  {d.controlled && <> · {t("summary.app.documentControlled")}</>}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Block>,
    );
  }

  // Ciò che richiede azione sta in cima, anche tra i riquadri.
  const ordered = [...blocks.filter((b) => b.attn), ...blocks.filter((b) => !b.attn)];
  return (
    <div className="flex min-w-0 flex-col gap-6" aria-label={t("summary.app.label")}>
      <Block title={t("summary.app.attention")} attention={s.actions.length > 0}>
        <Actions
          items={s.actions}
          empty={t("summary.app.attentionNone")}
          label={t("summary.app.attention")}
          open={open}
        />
      </Block>
      <Block title={t("summary.app.owners")}>
        <dl className="m-0 grid grid-cols-[minmax(96px,34%)_minmax(0,1fr)]">
          {app && (
            <>
              <dt className="border-b border-hair py-1.5 text-muted">{t("summary.app.criticality")}</dt>
              <dd className="m-0 border-b border-hair py-1.5">
                <Criticality value={app.criticality} critical={app.supports_critical_function} />
              </dd>
              {app.rto_minutes != null || app.rpo_minutes != null ? (
                <>
                  <dt className="border-b border-hair py-1.5 text-muted">RTO / RPO</dt>
                  <dd className="m-0 border-b border-hair py-1.5">
                    {t("summary.app.rtoRpo", { rto: app.rto_minutes ?? "—", rpo: app.rpo_minutes ?? "—" })}
                  </dd>
                </>
              ) : null}
              {app.data_classification && (
                <>
                  <dt className="border-b border-hair py-1.5 text-muted">{t("summary.app.data")}</dt>
                  <dd className="m-0 border-b border-hair py-1.5">{dataText(app)}</dd>
                </>
              )}
            </>
          )}
          {s.team && (
            <>
              <dt className="border-b border-hair py-1.5 text-muted">{t("summary.app.teamLabel")}</dt>
              <dd className="m-0 border-b border-hair py-1.5">
                {s.team}
                {s.team_lead && (
                  <span className="text-muted"> · {t("summary.app.teamLead", { name: s.team_lead })}</span>
                )}
              </dd>
            </>
          )}
          {s.owners.map((o, i) => (
            <div key={`${o.role}-${i}`} className="contents">
              <dt className="border-b border-hair py-1.5 text-muted">{o.role}</dt>
              <dd className="m-0 border-b border-hair py-1.5">{o.name}</dd>
            </div>
          ))}
        </dl>
        {!s.team && s.owners.length === 0 && <p className="m-0 text-muted">{t("summary.app.ownersNone")}</p>}
        <Suspense fallback={null}>
          <AssignedTo appKey={s.key} />
        </Suspense>
      </Block>
      {/* «Continuità» nella sintesi, dove si arriva: le
          capability servite con la loro BIA, «Apri» e «Avvia la BIA». Con il modulo spento non c'è. */}
      <Suspense fallback={null}>
        <ContinuityBlock kind="application" refKey={s.key} />
      </Suspense>
      <div className="grid min-w-0 grid-cols-[repeat(auto-fit,minmax(min(100%,20rem),1fr))] gap-6">
        {ordered.map((b) => b.node)}
      </div>
    </div>
  );
}

/** Mappa piccola: chi questa applicazione usa a sinistra, chi la usa a destra; i nomi sono sempre visibili. */
function DepsBlock({ name, deps }: { name: string; deps: NonNullable<App360["deps"]> }) {
  const t = useT();
  const list = (items: App360Node[]) => {
    const shown = items.slice(0, 5);
    return (
      <ul className="m-0 flex list-none flex-col gap-1 p-0">
        {shown.map((n) => (
          <li key={n.key} className="flex min-w-0 flex-col border border-hair px-2 py-1">
            <Link to="/e/$key" params={{ key: n.key }} className="min-w-0 break-words no-underline">
              <span className={keyCls}>{n.code ?? n.key}</span> <span className="text-fg">{n.name}</span>
            </Link>
            <span className="text-[12px] text-muted">
              {n.via}
              {n.criticality && (
                <>
                  {" "}
                  · <Criticality value={n.criticality} wrap />
                </>
              )}
            </span>
          </li>
        ))}
        {items.length > shown.length && (
          <li className="text-[12.5px] text-muted">{t("summary.more", { count: items.length - shown.length })}</li>
        )}
      </ul>
    );
  };
  const empty = deps.dependencies.length === 0 && deps.dependents.length === 0;
  return (
    <Block
      title={t("summary.app.deps")}
      aside={
        <Link to="/architecture/map" className="text-[12.5px]">
          {t("summary.app.depsOpen")}
        </Link>
      }
    >
      {empty ? (
        <p className="m-0 text-muted">{t("summary.app.depsNone")}</p>
      ) : (
        <div
          role="group"
          aria-label={t("summary.app.depsMap", { name })}
          className="@container/dipendenze grid auto-cols-fr gap-3"
        >
          <div className="flex min-w-0 flex-col gap-1 @min-[31rem]/dipendenze:row-start-1 @min-[31rem]/dipendenze:self-center">
            <span className="label">{t("summary.app.depsUses")}</span>
            {deps.dependencies.length > 0 ? (
              list(deps.dependencies)
            ) : (
              <span className="text-muted">{tr("summary.none")}</span>
            )}
          </div>
          <div className="min-w-0 border-2 border-fg px-3 py-2 text-center font-semibold break-words @min-[31rem]/dipendenze:row-start-1 @min-[31rem]/dipendenze:self-center">
            {name}
          </div>
          <div className="flex min-w-0 flex-col gap-1 @min-[31rem]/dipendenze:row-start-1 @min-[31rem]/dipendenze:self-center">
            <span className="label">{t("summary.app.depsUsedBy")}</span>
            {deps.dependents.length > 0 ? (
              list(deps.dependents)
            ) : (
              <span className="text-muted">{tr("summary.none")}</span>
            )}
          </div>
        </div>
      )}
    </Block>
  );
}
