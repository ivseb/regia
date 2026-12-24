// Scheda «Gate di rilascio» dell'applicazione e della richiesta: lo stato per ambiente adesso, i motivi, lo storico
// delle decisioni e gli override. La pipeline chiama POST /api/v1/devsecops/gate prima del deploy; qui si vede cosa ha
// risposto.
import { useHistoryPage } from "../../components/HistoryPages";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import {
  gateApi,
  type DecisionView,
  type GateCell,
  type GateOutcome,
  type GateReason,
  type GateResult,
  type TestInput,
} from "../../api/gateApi";
import { ErrorNote, SectionTitle, date, Loading } from "../../components/ui";
import { tr } from "../../i18n/core";
import { Trans } from "../../i18n/Trans";
import { fmtDateTime } from "../../i18n/format";
import { environmentName, needsProductionLabel } from "../../components/environments";
import { Recorded } from "./ReleaseGate";
import { RESULT_MARK, TEXT_TONE, ReasonList } from "./GateReasons";
import { groupReleases, ReleaseHistory, DecisionRow } from "./GateDecisionRow";
import { OverrideForm, Overrides } from "./GateOverride";

/**
 * Una frase sola per l'esito: il verdetto in apertura e il resto che dice perché. Niente più «via libera · in avviso ·
 * Tutte le regole sono soddisfatte · Mostra i motivi (1)»: quattro messaggi che non stavano insieme.
 */
export function gateSentence(o: GateOutcome): { lead: string; rest: string } {
  // Le regole si nominano (i messaggi lunghi stanno nei motivi): «4 regole non soddisfatte: Requisiti di progetto, Vulnerabilità…».
  const names = (rs: GateReason[]) => {
    const l = [...new Set(rs.map((r) => r.label))];
    return l.slice(0, 3).join(", ") + (l.length > 3 ? "…" : "");
  };
  const open = o.reasons.filter((r) => r.status !== "pass" && !r.overridden);
  const first = names(open.length ? open : o.reasons.filter((r) => r.status !== "pass"));
  const n = open.length;
  if (o.overridden) {
    const over = o.reasons.filter((r) => r.overridden);
    return {
      lead: tr("gate.panel.lead.override"),
      rest: over.length ? tr("gate.panel.resto.override", { count: over.length, first: names(over) }) : "",
    };
  }
  if (o.mode === "none" || o.mode === "off") return { lead: tr("gate.panel.lead.pass"), rest: o.summary };
  if (o.result === "pass") {
    return { lead: tr("gate.panel.lead.pass"), rest: tr("gate.panel.resto.allOk") };
  }
  if (o.result === "warn") {
    // Il gate dell'ambiente avvisa e non blocca (esito grezzo «bloccato»), oppure le regole hanno solo un avviso.
    const warningOnly = o.raw_result === "fail";
    return {
      lead: tr("gate.panel.lead.warn"),
      rest: tr(warningOnly ? "gate.panel.resto.warningOnly" : "gate.panel.resto.avvisi", { count: n, first }),
    };
  }
  return { lead: tr("gate.panel.lead.fail"), rest: tr("gate.panel.resto.unmet", { count: n, first }) };
}

export function GatePanel({ refKey }: { refKey: string }) {
  const releases = useHistoryPage(refKey, 15);
  const overrides = useHistoryPage(refKey, 15);
  const panel = useQuery({
    queryKey: ["gate-panel", refKey, releases.params, overrides.params],
    queryFn: () => gateApi.panel(refKey, releases.params.offset, overrides.params.offset),
  });
  const p = panel.data;
  if (panel.isPending) return <Loading className="m-0 text-muted" />;
  if (!p) return <ErrorNote error={panel.error} />;
  const isRequest = p.subject.type === "business_request";
  const isChange = p.subject.type === "change";
  const apps = [...new Set(p.cells.map((c) => c.application.key))];
  return (
    <div className="flex min-w-0 flex-col gap-7">
      <p className="m-0 max-w-3xl text-muted">
        {isChange ? (
          <Trans
            k="gate.panel.introChange"
            slots={{ now: <span className="font-semibold text-fg">{tr("gate.panel.now")}</span> }}
          />
        ) : (
          <Trans
            k="governance.gatepanel.before_deploy_the_pipeline_asks"
            params={{ scope: isRequest ? tr("governance.gatepanel.for_applications_of_this") : "" }}
            slots={{ now: <span className="font-semibold text-fg">{tr("governance.gatepanel.now")}</span> }}
          />
        )}
      </p>
      {!p.configured && (
        <div className="flex flex-col gap-2 border-l-2 border-rule pl-3">
          <p className="m-0">{tr("governance.gatepanel.no_gate_rule_and")}</p>
          {p.can_configure && (
            <Link to="/settings/gate" className="self-start">
              {tr("governance.gatepanel.configure_gate_rules")}
            </Link>
          )}
        </div>
      )}
      {p.partial && (
        <p className="m-0 font-semibold" data-testid="gate-parziale">
          {tr("releases.gate.parziale")}
        </p>
      )}
      {p.configured && !p.partial && p.cells.length === 0 && (
        <p className="m-0 text-muted">
          {isChange
            ? tr("gate.panel.nessunaVersione")
            : isRequest
              ? tr("governance.gatepanel.request_has_no_impacts")
              : tr("governance.gatepanel.no_environment_to_assess")}
        </p>
      )}
      {apps.map((k) => (
        <ApplicationStatus
          key={k}
          cells={p.cells.filter((c) => c.application.key === k)}
          showApp={isRequest || isChange}
        />
      ))}
      <Decisions items={p.decisions} refKey={refKey} showApp={isRequest || isChange} />
      {releases.controls(p.page?.total, panel.isFetching)}
      <Overrides items={p.overrides} refKey={refKey} canRevoke={p.can_configure} />
      {overrides.controls(p.override_page?.total, panel.isFetching)}
      <div className="flex flex-wrap gap-x-5 gap-y-1">
        <Link to="/devsecops/gate" className="text-[12.5px]">
          {tr("gate.decisioni.tutte")}
        </Link>
        {p.can_configure && p.configured && (
          <Link to="/settings/gate" className="text-[12.5px]">
            {tr("governance.gatepanel.release_gate_configuration")}
          </Link>
        )}
      </div>
    </div>
  );
}

function ApplicationStatus({ cells, showApp }: { cells: GateCell[]; showApp: boolean }) {
  const app = cells[0].application;
  return (
    <section
      className="flex min-w-0 flex-col gap-2"
      aria-label={tr("governance.gatepanel.gate_status_of", { key: app.key })}
    >
      <SectionTitle
        aside={
          showApp ? (
            <Link to="/e/$key" params={{ key: app.key }} search={{ tab: "gate" }} className="text-[12px]">
              {app.key} · {app.title}
            </Link>
          ) : undefined
        }
      >
        {tr("governance.gatepanel.now_2")}
        {showApp ? "" : tr("governance.gatepanel.per_environment")}
      </SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {cells.map((c) => (
          <li key={`${c.environment}|${c.version ?? ""}`} className="border-b border-hair py-3">
            <Cell cell={c} />
          </li>
        ))}
      </ul>
    </section>
  );
}

/** Da dove viene la versione che si valuta: «rilascio pianificato per il 12/12/2026», «in esercizio»… */
function sourceText(cell: GateCell): string {
  switch (cell.source) {
    case "planned":
      return cell.planned_for
        ? tr("gate.panel.fonte.plannedOn", { date: date(cell.planned_for) })
        : tr("gate.panel.fonte.planned");
    case "deployed":
      return tr("gate.panel.fonte.deployed");
    case "last_decision":
      return tr("gate.panel.fonte.last_decision");
    case "change":
      return tr("gate.panel.fonte.change");
    default:
      return "";
  }
}

/** Il verdetto in una frase: il simbolo e la parola colorati, poi il perché. */
function Verdict({ o }: { o: GateOutcome }) {
  const { lead, rest } = gateSentence(o);
  const shown: GateResult = o.overridden ? "pass" : o.result;
  return (
    <p className="m-0 min-w-0 text-[13.5px]" data-testid="gate-frase">
      <span aria-hidden="true" className={`mr-1 font-semibold ${TEXT_TONE[shown]}`}>
        {RESULT_MARK[shown]}
      </span>
      <span className={`font-semibold ${TEXT_TONE[shown]}`}>{lead}</span>
      {rest && (
        <>
          {" "}
          <span className={shown === "pass" ? "text-muted" : ""}>{rest}</span>
        </>
      )}
    </p>
  );
}

function Cell({ cell }: { cell: GateCell }) {
  const o = cell.outcome;
  const [open, setOpen] = useState(!!o && o.result !== "pass");
  const [probing, setProbing] = useState(!!cell.needs_input);
  const prova: TestInput = {
    application: cell.application.key,
    environment: cell.environment,
    version: cell.version || undefined,
    change: cell.change || undefined,
    request: cell.change ? undefined : o?.request?.key,
  };
  const src = sourceText(cell);
  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <span className="min-w-[88px] font-semibold">
          {cell.environment ? environmentName(cell.environment) : tr("releases.gate.noDestination")}
        </span>
        <span className="text-[12px] text-muted">
          {[
            cell.version ? tr("gate.panel.versione", { version: cell.version }) : "",
            src,
            cell.change ? tr("gate.panel.change", { number: cell.change }) : "",
            needsProductionLabel(cell.environment, cell.production)
              ? tr("governance.gatepanel.produzione").replace(/^ · /, "")
              : "",
          ]
            .filter(Boolean)
            .join(" · ")}
        </span>
      </div>
      {cell.needs_input && (
        <p className="m-0 max-w-3xl text-[13px]" data-testid="gate-serve-versione">
          {tr("gate.panel.nonSo", { env: environmentName(cell.environment) })}
        </p>
      )}
      {/* la versione gira già: non si valuta «adesso», vale la decisione registrata quando è stata installata. */}
      {cell.no_policy && (
        <p className="m-0 text-[13px]" data-testid="gate-senza-regola">
          {tr("releases.gate.noRule")}
        </p>
      )}
      {cell.installed && (
        <p className="m-0 max-w-3xl text-[13.5px]" data-testid="gate-frase" data-installata="true">
          {cell.recorded ? (
            <>
              <span className="font-semibold">{tr("releases.gate.installata.titolo")}</span>: <Recorded g={cell} />
            </>
          ) : (
            tr("gate.panel.installedWithout", { env: environmentName(cell.environment) })
          )}
        </p>
      )}
      {o && !cell.installed && (
        <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
          <Verdict o={o} />
          <button
            className="ml-auto text-[12px] text-accent underline"
            aria-expanded={open}
            onClick={() => setOpen(!open)}
          >
            {open ? tr("governance.gatepanel.hide_reasons") : tr("gate.panel.showReasons")}
          </button>
        </div>
      )}
      {o && !cell.installed && open && <ReasonList reasons={o.reasons} requestKey={o.request?.key} />}
      {o && !cell.installed && <OverrideAction cell={cell} outcome={o} prova={prova} />}
      {!cell.no_policy &&
        (probing ? (
          <Prova cell={cell} onClose={() => setProbing(false)} />
        ) : (
          <button
            type="button"
            className="self-start text-[12.5px] text-accent underline"
            onClick={() => setProbing(true)}
            data-testid="gate-prova-apri"
          >
            {tr("gate.prova.open")}
          </button>
        ))}
    </div>
  );
}

/**
 * «Chiedi override» sotto l'esito: lo stesso del blocco di una decisione, solo per chi può chiederlo; agli altri dice chi
 * può. Dalla simulazione il server registra la decisione di quella domanda (versione, change, istante) e chiede di superarla.
 */
function OverrideAction({ cell, outcome, prova }: { cell: GateCell; outcome: GateOutcome; prova: TestInput }) {
  const [asking, setAsking] = useState(false);
  if (outcome.raw_result !== "fail" || outcome.result !== "fail") return null;
  if (cell.override_pending)
    return (
      <p className="m-0 text-[12.5px] text-muted" data-testid="override-pendente">
        {tr("gate.prova.overridePending")}
      </p>
    );
  if (cell.can_override) {
    const first = outcome.reasons.find((r) => r.status === "fail");
    return (
      <div className="flex flex-col gap-2">
        {!asking && (
          <button
            type="button"
            className="btn min-h-[44px] self-start justify-center py-1 text-[12.5px] md:min-h-0"
            onClick={() => setAsking(true)}
            data-testid="gate-chiedi-override"
          >
            {tr("governance.gatepanel.request_override")}
          </button>
        )}
        {asking && (
          <OverrideForm
            prova={prova}
            cited={
              first
                ? tr("governance.gatepanel.released_anyway_despite", {
                    label: first.label,
                    message: first.message,
                  })
                : ""
            }
            maxHours={cell.override_max_hours}
            approvers={cell.override_approvers}
            onDone={() => setAsking(false)}
          />
        )}
      </div>
    );
  }
  if (cell.override_by) {
    return (
      <p className="m-0 text-[12.5px] text-muted" data-testid="override-chi">
        {cell.override_by.length > 0
          ? tr("governance.gatepanel.override_ask", { names: cell.override_by.join(", ") })
          : tr("governance.gatepanel.override_ask_whoever_can")}
      </p>
    );
  }
  return null;
}

/**
 * «Prova per»: versione, change, data e ora. Risponde alla domanda «passerà giovedì sera? e la 3.9.0?» senza
 * registrare niente; l'esito ha gli stessi motivi e, se blocca, lo stesso «Chiedi override».
 */
function Prova({ cell, onClose }: { cell: GateCell; onClose: () => void }) {
  const [version, setVersion] = useState(cell.version ?? "");
  const [change, setChange] = useState(cell.change ?? "");
  const [at, setAt] = useState("");
  const [asked, setAsked] = useState<TestInput | null>(null);
  const [empty, setEmpty] = useState(false);
  const m = useMutation({
    mutationFn: (p: TestInput) => gateApi.preview(p),
  });
  const build = (): TestInput | null => {
    const v = version.trim();
    const c = change.trim();
    if (!v && !c) return null;
    const when = at ? new Date(at) : null;
    return {
      application: cell.application.key,
      environment: cell.environment,
      version: v || undefined,
      change: c || undefined,
      at: when && !isNaN(when.getTime()) ? when.toISOString() : undefined,
    };
  };
  const o = m.data;
  return (
    <form
      className="flex max-w-3xl flex-col gap-3 border-l-2 border-rule pl-3"
      data-testid="gate-prova"
      onSubmit={(e) => {
        e.preventDefault();
        const p = build();
        setEmpty(!p);
        if (!p) return;
        setAsked(p);
        m.mutate(p);
      }}
    >
      <p className="m-0 text-[13px] font-semibold">
        {tr("gate.prova.titolo")} {cell.application.key} · {environmentName(cell.environment)}
      </p>
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex w-40 flex-col gap-1">
          <span className="label">{tr("gate.prova.versione")}</span>
          <input className="field font-mono" value={version} onChange={(e) => setVersion(e.target.value)} />
        </label>
        <label className="flex w-40 flex-col gap-1">
          <span className="label">{tr("gate.prova.change")}</span>
          <input
            className="field font-mono"
            value={change}
            onChange={(e) => setChange(e.target.value)}
            placeholder={tr("gate.prova.changeExample")}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("gate.prova.quando")}</span>
          <input className="field tabular" type="datetime-local" value={at} onChange={(e) => setAt(e.target.value)} />
        </label>
      </div>
      <p className="m-0 text-[12px] text-muted">{tr("gate.prova.whenHelp")}</p>
      <span className="flex gap-2">
        <button className="btn btn-primary" disabled={m.isPending}>
          {m.isPending ? tr("gate.prova.inProgress") : tr("gate.prova.vai")}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {tr("gate.prova.close")}
        </button>
      </span>
      {empty && (
        <p className="m-0 text-[12.5px] text-danger" role="alert">
          {tr("gate.prova.versionRequired")}
        </p>
      )}
      <ErrorNote error={m.error} />
      {o && asked && !m.isPending && (
        <div className="flex flex-col gap-2" data-testid="gate-prova-esito">
          <p className="m-0 text-[12px] text-muted">
            {tr("gate.prova.result", {
              version: o.version || asked.change || "—",
              when: asked.at ? fmtDateTime(asked.at) : tr("gate.prova.now"),
            })}
          </p>
          <Verdict o={o} />
          <ReasonList reasons={o.reasons} requestKey={o.request?.key} />
          <OverrideAction
            cell={cell}
            outcome={o}
            prova={{ ...asked, request: asked.change ? undefined : o.request?.key }}
          />
        </div>
      )}
    </form>
  );
}

function Decisions({ items, refKey, showApp }: { items: DecisionView[]; refKey: string; showApp: boolean }) {
  const groups = groupReleases(items);
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("governance.gatepanel.recorded_decisions")}>
      <SectionTitle>{tr("governance.gatepanel.pipeline_decisions")}</SectionTitle>
      {/* Più decisioni sullo stesso rilascio: vale l'ultima, le altre sono storia. */}
      {items.length === 0 && <p className="m-0 text-muted">{tr("governance.gatepanel.la_pipeline_non_ha_ancora")}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {groups.map(({ latest, older }) => (
          <li key={latest.id} className="border-b border-hair py-2.5">
            <DecisionRow d={latest} refKey={refKey} showApp={showApp} />
            <ReleaseHistory latest={latest} older={older} refKey={refKey} showApp={showApp} />
          </li>
        ))}
      </ul>
    </section>
  );
}
