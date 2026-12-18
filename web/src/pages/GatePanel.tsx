import { useHistoryPage } from "../components/HistoryPages";
// Gate di rilascio (piano, passo 21, fase 4; replica/devsecops.md §3.5):
// - GatePanel: scheda «Gate di rilascio» dell'applicazione e della richiesta, con lo stato per
//   ambiente adesso, i motivi, lo storico delle decisioni e gli override;
// - DecisioniGate (pages/DecisioniGate.tsx) usa DecisionRow, ReleaseHistory e groupReleases di qui.
// La pipeline chiama POST /api/v1/devsecops/gate prima del deploy; qui si vede cosa ha risposto.
import { useState } from "react";
import { Link, useRouter } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  gateApi,
  type DecisionView,
  type GateCell,
  type GateOutcome,
  type GateReason,
  type GateResult,
  type OverrideView,
  type ProvaInput,
} from "../gateApi";
import { ErrorNote, SectionTitle, ago, date, Loading } from "../ui";
import { ProblemActions } from "./ProblemActions";
import { ChangeRequestLink } from "./ChangeRequestLink";
import { useT } from "../i18n/react";
import { tr } from "../i18n/core";
import { Trans } from "../i18n/Trans";
import { loc } from "../i18n/format";
import { Markdown } from "../markdown";
import { nomeAmbiente, serveEtichettaProduzione } from "../ambienti";
import { Registrata } from "./GateRilascio";

// ---------------------------------------------------------------------
// Pezzi comuni

const RESULT_TEXT: Record<GateResult, string> = {
  get pass() {
    return tr("governance.gatepanel.via_libera");
  },
  get warn() {
    return tr("governance.gatepanel.con_avvisi");
  },
  get fail() {
    return tr("governance.gatepanel.bloccato");
  },
};
const RESULT_MARK: Record<GateResult, string> = { pass: "✓", warn: "!", fail: "✕" };
const RESULT_TONE: Record<GateResult, string> = {
  pass: "border-ok text-ok",
  warn: "border-flag text-flag",
  fail: "border-danger text-danger",
};
const TEXT_TONE: Record<GateResult, string> = { pass: "text-ok", warn: "text-flag", fail: "text-danger" };

export function ResultBadge({ result, overridden }: { result: GateResult; overridden?: boolean }) {
  return (
    <span
      className={`inline-flex items-center gap-1 self-start border px-1.5 text-[11.5px] font-semibold whitespace-nowrap ${RESULT_TONE[result]}`}
    >
      <span aria-hidden="true">{RESULT_MARK[result]}</span>
      {overridden ? tr("governance.gatepanel.superato_con_override") : RESULT_TEXT[result]}
    </span>
  );
}

/**
 * Una frase sola per l'esito (R5): il verdetto in apertura e il resto che dice perché. Niente più «via libera · in avviso ·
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
      lead: tr("gate.pannello.lead.override"),
      rest: over.length ? tr("gate.pannello.resto.override", { count: over.length, first: names(over) }) : "",
    };
  }
  if (o.mode === "none" || o.mode === "off") return { lead: tr("gate.pannello.lead.pass"), rest: o.summary };
  if (o.result === "pass") {
    return { lead: tr("gate.pannello.lead.pass"), rest: tr("gate.pannello.resto.tutteOk") };
  }
  if (o.result === "warn") {
    // Il gate dell'ambiente avvisa e non blocca (esito grezzo «bloccato»), oppure le regole hanno solo un avviso.
    const soloAvviso = o.raw_result === "fail";
    return {
      lead: tr("gate.pannello.lead.warn"),
      rest: tr(soloAvviso ? "gate.pannello.resto.soloAvviso" : "gate.pannello.resto.avvisi", { count: n, first }),
    };
  }
  return { lead: tr("gate.pannello.lead.fail"), rest: tr("gate.pannello.resto.nonSoddisfatte", { count: n, first }) };
}

function itLink(url: string | undefined): string | undefined {
  // I link del gate sono assoluti se il tenant ha un indirizzo pubblico: dentro l'app si usa il percorso.
  if (!url) return undefined;
  try {
    const u = new URL(url, window.location.origin);
    return u.pathname + u.search;
  } catch {
    return url;
  }
}

/**
 * Dove si chiede la deroga per un motivo di blocco: i requisiti si derogano nella scheda
 * «Requisiti» della richiesta, le vulnerabilità con un'eccezione nella loro pagina. Gli altri
 * motivi (finestra, change, controlli) non hanno una deroga: restano l'override.
 */
function derogaTarget(
  kind: string,
  requestKey?: string,
  message = "",
): { to: string; search?: Record<string, string>; label: string } | null {
  // R8: accanto a «Chiedi override» (passa una volta, per questo rilascio) il nome dice su cosa vale la deroga.
  // I requisiti di un progetto non stanno sulla richiesta da cui nasce: si va al primo requisito che manca, lì si chiede la deroga (K15).
  const req = /\bREQ-\d+\b/.exec(message)?.[0];
  if (kind === "requirements" && req && !(requestKey && message.includes(`${requestKey}, impatto`)))
    return {
      to: `/e/${req}`,
      search: { scheda: "dettagli" },
      label: tr("governance.gatepanel.chiedi_deroga_requisito"),
    };
  if (kind === "requirements" && requestKey)
    return {
      to: `/e/${requestKey}`,
      search: { scheda: "requisiti" },
      label: tr("governance.gatepanel.chiedi_deroga_requisito"),
    };
  if (kind === "vulnerabilities")
    return {
      to: "/devsecops/vulnerabilita",
      search: { vista: "elenco" },
      label: tr("governance.gatepanel.chiedi_deroga_vulnerabilita"),
    };
  return null;
}

/**
 * L'azione che sistema il motivo «Change autorizzato» (verifica per compiti, tema «Rilasci»): con il
 * change ma senza richiesta, «Collega a una richiesta» qui; senza change, «Pianifica il rilascio»
 * con il change (il gate lo userà alla prossima domanda); e il rilascio, se la pipeline l'ha già.
 */
function ChangeFix({ d }: { d: DecisionView }) {
  const t = useT();
  return (
    <span className="mt-1 flex flex-col gap-1" data-testid="sistema-change">
      {d.change && !d.request && d.can_link_change && (
        <ChangeRequestLink
          number={d.change}
          request={null}
          canLink
          emptyText={t("ondata.rilasci.gate.change_senza_richiesta", { numero: d.change })}
          className="text-[12.5px]"
        />
      )}
      {!d.change && d.can_plan && d.version && (
        <Link
          to="/rilasci"
          search={{
            pianifica: true,
            applicazione: d.application.id,
            versione: d.version,
            ambiente: nomeAmbiente(d.environment),
          }}
          className="btn min-h-[44px] self-start justify-center py-1 text-[12.5px] no-underline md:min-h-0"
        >
          {t("ondata.rilasci.gate.pianifica")}
        </Link>
      )}
      {d.release_id && (
        <Link to="/rilasci/$id" params={{ id: d.release_id }} className="self-start text-[12.5px]">
          {t("ondata.rilasci.gate.apri_rilascio")}
        </Link>
      )}
    </span>
  );
}

export function ReasonList({
  reasons,
  onOverride,
  requestKey,
  decision,
}: {
  reasons: GateReason[];
  onOverride?: (r: GateReason) => void;
  requestKey?: string;
  decision?: DecisionView;
}) {
  const router = useRouter();
  return (
    <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
      {reasons.map((r, i) => {
        const to = itLink(r.url);
        const open = r.status !== "pass" && !r.overridden;
        const deroga = open ? derogaTarget(r.kind, requestKey, r.message) : null;
        return (
          <li key={r.rule + i} className="flex items-baseline gap-2 text-[13px]">
            <span aria-hidden="true" className={`w-3 shrink-0 text-center font-semibold ${TEXT_TONE[r.status]}`}>
              {RESULT_MARK[r.status]}
            </span>
            <span className="min-w-0">
              <span className="font-semibold">{r.label}</span>
              <span className="text-muted">
                {" "}
                ·{" "}
                {r.status === "pass"
                  ? tr("governance.pipelineadherence.ok")
                  : r.status === "warn"
                    ? tr("governance.gatepanel.avviso")
                    : tr("governance.gatepanel.non_soddisfatta")}
                {r.overridden ? tr("governance.gatepanel.superata_dall_override") : ""}
              </span>
              <br />
              <span className={r.status === "pass" ? "text-muted" : ""}>{r.message}</span>
              {to && r.status !== "pass" && (
                <>
                  {" "}
                  <a
                    href={to}
                    className="whitespace-nowrap"
                    onClick={(e) => {
                      if (e.metaKey || e.ctrlKey || e.shiftKey) return;
                      e.preventDefault();
                      router.history.push(to);
                    }}
                  >
                    {tr("governance.gatepanel.apri")}
                  </a>
                </>
              )}
              {open && (onOverride || deroga) && (
                <span className="mt-1 flex flex-wrap gap-2">
                  {onOverride && (
                    <button
                      type="button"
                      className="btn min-h-[44px] justify-center py-1 text-[12.5px] md:min-h-0"
                      onClick={() => onOverride(r)}
                    >
                      {tr("governance.gatepanel.chiedi_override")}
                    </button>
                  )}
                  {deroga && (
                    <Link
                      to={deroga.to}
                      search={deroga.search as never}
                      className="btn min-h-[44px] justify-center py-1 text-[12.5px] no-underline md:min-h-0"
                    >
                      {deroga.label}
                    </Link>
                  )}
                </span>
              )}
              {open && decision && r.kind === "change_approved" && <ChangeFix d={decision} />}
            </span>
          </li>
        );
      })}
    </ul>
  );
}

function when(iso: string): string {
  return new Date(iso).toLocaleString(loc(), {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

// ---------------------------------------------------------------------
// Scheda dell'applicazione e della richiesta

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
            k="gate.pannello.introChange"
            slots={{ now: <span className="font-semibold text-fg">{tr("gate.pannello.adesso")}</span> }}
          />
        ) : (
          <Trans
            k="governance.gatepanel.prima_del_deploy_la_pipeline_chiede"
            params={{ scope: isRequest ? tr("governance.gatepanel.per_le_applicazioni_di_questa") : "" }}
            slots={{ now: <span className="font-semibold text-fg">{tr("governance.gatepanel.adesso")}</span> }}
          />
        )}
      </p>
      {!p.configured && (
        <div className="flex flex-col gap-2 border-l-2 border-rule pl-3">
          <p className="m-0">{tr("governance.gatepanel.nessuna_regola_del_gate_e")}</p>
          {p.can_configure && (
            <Link to="/configurazione/gate" className="self-start">
              {tr("governance.gatepanel.configura_le_regole_del_gate")}
            </Link>
          )}
        </div>
      )}
      {p.partial && (
        <p className="m-0 font-semibold" data-testid="gate-parziale">
          {tr("rilasci.gate.parziale")}
        </p>
      )}
      {p.configured && !p.partial && p.cells.length === 0 && (
        <p className="m-0 text-muted">
          {isChange
            ? tr("gate.pannello.nessunaVersione")
            : isRequest
              ? tr("governance.gatepanel.la_richiesta_non_ha_impatti")
              : tr("governance.gatepanel.nessun_ambiente_da_valutare")}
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
          <Link to="/configurazione/gate" className="text-[12.5px]">
            {tr("governance.gatepanel.configurazione_gate_di_rilascio")}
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
      aria-label={tr("governance.gatepanel.stato_del_gate_di", { key: app.key })}
    >
      <SectionTitle
        aside={
          showApp ? (
            <Link to="/e/$key" params={{ key: app.key }} search={{ scheda: "gate" }} className="text-[12px]">
              {app.key} · {app.title}
            </Link>
          ) : undefined
        }
      >
        {tr("governance.gatepanel.adesso_2")}
        {showApp ? "" : tr("governance.gatepanel.per_ambiente")}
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
        ? tr("gate.pannello.fonte.plannedOn", { date: date(cell.planned_for) })
        : tr("gate.pannello.fonte.planned");
    case "deployed":
      return tr("gate.pannello.fonte.deployed");
    case "last_decision":
      return tr("gate.pannello.fonte.last_decision");
    case "change":
      return tr("gate.pannello.fonte.change");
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
  const prova: ProvaInput = {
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
          {cell.environment ? nomeAmbiente(cell.environment) : tr("rilasci.gate.senzaDestinazione")}
        </span>
        <span className="text-[12px] text-muted">
          {[
            cell.version ? tr("gate.pannello.versione", { version: cell.version }) : "",
            src,
            cell.change ? tr("gate.pannello.change", { number: cell.change }) : "",
            serveEtichettaProduzione(cell.environment, cell.production)
              ? tr("governance.gatepanel.produzione").replace(/^ · /, "")
              : "",
          ]
            .filter(Boolean)
            .join(" · ")}
        </span>
      </div>
      {cell.needs_input && (
        <p className="m-0 max-w-3xl text-[13px]" data-testid="gate-serve-versione">
          {tr("gate.pannello.nonSo", { env: nomeAmbiente(cell.environment) })}
        </p>
      )}
      {/* L28: la versione gira già: non si valuta «adesso», vale la decisione registrata quando è stata installata. */}
      {cell.no_policy && (
        <p className="m-0 text-[13px]" data-testid="gate-senza-regola">
          {tr("rilasci.gate.senzaRegola")}
        </p>
      )}
      {cell.installed && (
        <p className="m-0 max-w-3xl text-[13.5px]" data-testid="gate-frase" data-installata="true">
          {cell.recorded ? (
            <>
              <span className="font-semibold">{tr("rilasci.gate.installata.titolo")}</span>: <Registrata g={cell} />
            </>
          ) : (
            tr("gate.pannello.installataSenza", { env: nomeAmbiente(cell.environment) })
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
            {open ? tr("governance.gatepanel.nascondi_i_motivi") : tr("gate.pannello.mostraMotivi")}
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
            {tr("gate.prova.apri")}
          </button>
        ))}
    </div>
  );
}

/**
 * «Chiedi override» sotto l'esito: lo stesso del blocco di una decisione, solo per chi può chiederlo; agli altri dice chi
 * può. Dalla simulazione il server registra la decisione di quella domanda (versione, change, istante) e chiede di superarla.
 */
function OverrideAction({ cell, outcome, prova }: { cell: GateCell; outcome: GateOutcome; prova: ProvaInput }) {
  const [asking, setAsking] = useState(false);
  if (outcome.raw_result !== "fail" || outcome.result !== "fail") return null;
  if (cell.override_pending)
    return (
      <p className="m-0 text-[12.5px] text-muted" data-testid="override-pendente">
        {tr("gate.prova.overridePendente")}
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
            {tr("governance.gatepanel.chiedi_override")}
          </button>
        )}
        {asking && (
          <OverrideForm
            prova={prova}
            cited={
              first
                ? tr("governance.gatepanel.si_rilascia_lo_stesso_nonostante", {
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
          ? tr("governance.gatepanel.override_chiedilo_a", { names: cell.override_by.join(", ") })
          : tr("governance.gatepanel.override_chiedilo_a_chi_puo")}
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
  const [asked, setAsked] = useState<ProvaInput | null>(null);
  const [empty, setEmpty] = useState(false);
  const m = useMutation({
    mutationFn: (p: ProvaInput) => gateApi.preview(p),
  });
  const build = (): ProvaInput | null => {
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
        {tr("gate.prova.titolo")} {cell.application.key} · {nomeAmbiente(cell.environment)}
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
            placeholder={tr("gate.prova.changeEsempio")}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("gate.prova.quando")}</span>
          <input className="field tabular" type="datetime-local" value={at} onChange={(e) => setAt(e.target.value)} />
        </label>
      </div>
      <p className="m-0 text-[12px] text-muted">{tr("gate.prova.quandoAiuto")}</p>
      <span className="flex gap-2">
        <button className="btn btn-primary" disabled={m.isPending}>
          {m.isPending ? tr("gate.prova.inCorso") : tr("gate.prova.vai")}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {tr("gate.prova.chiudi")}
        </button>
      </span>
      {empty && (
        <p className="m-0 text-[12.5px] text-danger" role="alert">
          {tr("gate.prova.versioneObbligatoria")}
        </p>
      )}
      <ErrorNote error={m.error} />
      {o && asked && !m.isPending && (
        <div className="flex flex-col gap-2" data-testid="gate-prova-esito">
          <p className="m-0 text-[12px] text-muted">
            {tr("gate.prova.risultato", {
              version: o.version || asked.change || "—",
              when: asked.at ? when(asked.at) : tr("gate.prova.adesso"),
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

/**
 * Un solo stato per rilascio: le decisioni sullo stesso rilascio (applicazione, ambiente,
 * versione) si raggruppano e vale l'ultima; le precedenti sono la cronologia, a parte.
 * Le decisioni senza versione non si raggruppano.
 */
export function groupReleases(items: DecisionView[]): { latest: DecisionView; older: DecisionView[] }[] {
  const sorted = [...items].sort((a, b) => b.at.localeCompare(a.at));
  const groups: { latest: DecisionView; older: DecisionView[] }[] = [];
  const byRelease = new Map<string, { latest: DecisionView; older: DecisionView[] }>();
  for (const d of sorted) {
    const k =
      !d.history && d.version
        ? JSON.stringify([d.application.key, d.service, d.environment, d.version, d.change, d.request?.key])
        : "";
    const g = k ? byRelease.get(k) : undefined;
    if (g) {
      g.older.push(d);
      continue;
    }
    const ng = { latest: d, older: [] as DecisionView[] };
    groups.push(ng);
    if (k) byRelease.set(k, ng);
  }
  // Di una versione già installata vale l'ultima risposta data prima di installarla: quelle chieste dopo restano nella storia.
  return groups.map((g) => {
    const all = [g.latest, ...g.older];
    const i = all.findIndex((d) => !d.after_install);
    return i > 0 ? { latest: all[i], older: all.filter((_, j) => j !== i) } : g;
  });
}

export function ReleaseHistory({
  latest,
  older,
  refKey,
  showApp,
}: {
  latest: DecisionView;
  older: DecisionView[];
  refKey?: string;
  showApp: boolean;
}) {
  const [open, setOpen] = useState(false);
  const history = useHistoryPage(latest.id);
  const count = latest.history?.older ?? older.length;
  const prior = useQuery({
    queryKey: ["gate-decisions", "history", latest.id, history.params],
    queryFn: () => gateApi.decisions({ leader: latest.id, ...history.params }),
    enabled: open && !!latest.history && count > 0,
  });
  if (!count) return null;
  return (
    <details className="mt-2 text-[12.5px]" onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary className="cursor-pointer text-muted">
        {tr("governance.gatepanel.cronologia_di_questo_rilascio", { length: count })}{" "}
        {count === 1
          ? tr("governance.gatepanel.decisione_precedente")
          : tr("governance.gatepanel.decisioni_precedenti")}
        )
      </summary>
      {open && (
        <>
          <ErrorNote error={prior.error} />
          {history.controls(prior.data?.page?.total, prior.isFetching)}
          <ul className="m-0 mt-1 flex list-none flex-col border-l-2 border-hair p-0 pl-3">
            {(prior.data?.items ?? older).map((o) => (
              <li key={o.id} className="py-2">
                <DecisionRow d={o} refKey={refKey} showApp={showApp} superseded />
              </li>
            ))}
          </ul>
        </>
      )}
    </details>
  );
}

function Decisions({ items, refKey, showApp }: { items: DecisionView[]; refKey: string; showApp: boolean }) {
  const groups = groupReleases(items);
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("governance.gatepanel.decisioni_registrate")}>
      <SectionTitle>{tr("governance.gatepanel.decisioni_della_pipeline")}</SectionTitle>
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

export function DecisionRow({
  d,
  refKey,
  showApp = true,
  superseded = false,
}: {
  d: DecisionView;
  refKey?: string;
  showApp?: boolean;
  superseded?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [asking, setAsking] = useState(false);
  const [seed, setSeed] = useState("");
  const firstBad = d.reasons.find((r) => r.status !== "pass");
  // L'override parte dal motivo del blocco: il modulo lo cita sopra la motivazione, che resta da scrivere.
  const onOverride = d.can_override
    ? (r: GateReason) => {
        setSeed(tr("governance.gatepanel.si_rilascia_lo_stesso_nonostante", { label: r.label, message: r.message }));
        setAsking(true);
      }
    : undefined;
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <ResultBadge result={d.result} overridden={d.overridden} />
        <span className="font-semibold">{nomeAmbiente(d.environment)}</span>
        {/* Nome e codice insieme (verifica per compiti): «Portale clienti · APP-MOB», non solo il codice. */}
        {showApp && (
          <Link to="/e/$key" params={{ key: d.application.key }} search={{ scheda: "gate" }} className="no-underline">
            {d.application.title}
            <span className="font-mono text-[12px] text-muted"> · {d.application.code || d.application.key}</span>
          </Link>
        )}
        {d.service && <span className="font-medium [overflow-wrap:anywhere]">{d.service}</span>}
        {d.change && <span className="text-muted">{d.change}</span>}
        {d.version && <span className="font-mono text-[12px]">{d.version}</span>}
        {d.artifact_digest && (
          <details className="max-w-full text-xs [overflow-wrap:anywhere]">
            <summary className="cursor-pointer font-mono">{d.artifact_digest.slice(0, 19)}…</summary>
            <code>{d.artifact_digest}</code>
          </details>
        )}
        {superseded && (
          <span className="text-[12px] text-muted" title={tr("governance.gatepanel.per_lo_stesso_rilascio_c")}>
            {tr("governance.gatepanel.superata")}
          </span>
        )}
        {d.request && (
          <Link to="/e/$key" params={{ key: d.request.key }} className="text-[12.5px] no-underline">
            {d.request.title}
            <span className="font-mono text-[12px] text-muted"> · {d.request.key}</span>
          </Link>
        )}
        <span className="text-[12px] text-muted" title={when(d.at)}>
          {d.actor} · {ago(d.at)}
        </span>
        <button
          className="ml-auto text-[12px] text-accent underline"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {open ? tr("governance.gatepanel.nascondi") : tr("governance.gatepanel.motivi")}
        </button>
      </div>
      {!open && firstBad && (
        <ReasonList reasons={[firstBad]} onOverride={onOverride} requestKey={d.request?.key} decision={d} />
      )}
      {open && <ReasonList reasons={d.reasons} onOverride={onOverride} requestKey={d.request?.key} decision={d} />}
      {d.override && (
        <p className="m-0 text-[12.5px] text-muted">
          {tr("governance.gatepanel.override", {
            p: OVERRIDE_TEXT[d.override.status],
            reason: d.override.reason,
            requested_by: d.override.requested_by,
          })}
        </p>
      )}
      {!d.can_override && d.override_by && firstBad && (
        <p className="m-0 text-[12.5px] text-muted" data-testid="override-chi">
          {d.override_by.length > 0
            ? tr("governance.gatepanel.override_chiedilo_a", { names: d.override_by.join(", ") })
            : tr("governance.gatepanel.override_chiedilo_a_chi_puo")}
        </p>
      )}
      {asking && (
        <OverrideForm
          decision={d.id}
          refKey={refKey}
          cited={seed}
          maxHours={d.override_max_hours}
          approvers={d.override_approvers}
          onDone={() => setAsking(false)}
        />
      )}
      {open && d.result !== "pass" && <ProblemActions kind="gate_decision" refKey={d.id} compact />}
    </div>
  );
}

const OVERRIDE_TEXT: Record<OverrideView["status"], string> = {
  get pending() {
    return tr("governance.gatepanel.in_attesa_di_approvazione");
  },
  get approved() {
    return tr("governance.gatepanel.approvato");
  },
  get rejected() {
    return tr("governance.gatepanel.respinto");
  },
  get revoked() {
    return tr("governance.gatepanel.ritirato");
  },
  get expired() {
    return tr("governance.risks.scaduto");
  },
};

/** Il modulo dell'override: parte da una decisione registrata (decision) o da una simulazione (prova). */
function OverrideForm({
  decision,
  prova,
  refKey,
  cited = "",
  maxHours,
  approvers,
  onDone,
}: {
  decision?: string;
  prova?: ProvaInput;
  refKey?: string;
  cited?: string;
  maxHours?: number;
  approvers?: string[];
  onDone: () => void;
}) {
  const qc = useQueryClient();
  const [reason, setReason] = useState("");
  const [hours, setHours] = useState("");
  const m = useMutation({
    mutationFn: () =>
      prova
        ? gateApi.requestOverrideProva(prova, reason, hours ? Number(hours) : undefined)
        : gateApi.requestOverride(decision ?? "", reason, hours ? Number(hours) : undefined),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["gate-panel"] });
      void qc.invalidateQueries({ queryKey: ["gate-decisions"] });
      if (refKey) void qc.invalidateQueries({ queryKey: ["element", refKey] });
      onDone();
    },
  });
  return (
    <form
      ref={(el) => el?.scrollIntoView({ block: "nearest" })}
      className="flex max-w-xl flex-col gap-2 border-l-2 border-rule pl-3"
      onSubmit={(e) => {
        e.preventDefault();
        m.mutate();
      }}
    >
      <p className="m-0 text-[12.5px] text-muted">
        {tr("governance.gatepanel.un_override_supera_i_motivi")}{" "}
        {approvers?.length
          ? tr("governance.gatepanel.override_lo_approva", { names: approvers.join(", ") })
          : tr("governance.gatepanel.override_lo_approva_config")}
      </p>
      {cited && <p className="m-0 text-[12.5px]">{cited}</p>}
      <label className="flex flex-col gap-1">
        <span className="label">{tr("governance.gatepanel.perche_si_rilascia_lo_stesso")}</span>
        <textarea
          className="field min-h-[72px]"
          required
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          placeholder={tr("governance.gatepanel.es_correzione_urgente_del_pagamento")}
        />
      </label>
      <label className="flex w-40 flex-col gap-1">
        <span className="label">{tr("governance.gatepanel.durata_ore")}</span>
        <input
          className="field font-mono"
          inputMode="numeric"
          value={hours}
          onChange={(e) => setHours(e.target.value.replace(/\D/g, ""))}
          placeholder={
            maxHours ? tr("governance.gatepanel.massimo_ore", { n: maxHours }) : tr("governance.gatepanel.massimo")
          }
        />
      </label>
      <span className="flex gap-2">
        <button className="btn btn-primary" disabled={m.isPending || reason.trim() === ""}>
          {tr("governance.requirements.chiedi_l_approvazione")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {tr("governance.compliance.annulla")}
        </button>
      </span>
      <ErrorNote error={m.error} />
    </form>
  );
}

function Overrides({ items, refKey, canRevoke }: { items: OverrideView[]; refKey: string; canRevoke: boolean }) {
  const qc = useQueryClient();
  const revoke = useMutation({
    mutationFn: (id: string) => gateApi.revokeOverride(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["gate-panel", refKey] }),
  });
  if (items.length === 0) return null;
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("governance.gatepanel.override_2")}>
      <SectionTitle>{tr("governance.gatepanel.override_2")}</SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((o) => (
          <li key={o.id} className="flex flex-col gap-1 border-b border-hair py-2.5">
            <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <span className="font-semibold">{nomeAmbiente(o.environment)}</span>
              <span
                className={
                  o.status === "approved"
                    ? "text-ok"
                    : o.status === "rejected" || o.status === "revoked"
                      ? "text-danger"
                      : "text-flag"
                }
              >
                {OVERRIDE_TEXT[o.status]}
              </span>
              {o.version && <span className="font-mono text-[12px]">{o.version}</span>}
              <span className="text-[12px] text-muted">
                {o.requested_by} · {ago(o.requested_at)}
                {o.expires_at && o.status === "approved"
                  ? tr("governance.gatepanel.fino_al", { when: when(o.expires_at) })
                  : ""}
              </span>
              {canRevoke && (o.status === "pending" || o.status === "approved") && (
                <button
                  className="ml-auto text-[12px] text-muted underline"
                  disabled={revoke.isPending}
                  onClick={() => revoke.mutate(o.id)}
                >
                  {tr("governance.gatepanel.ritira")}
                </button>
              )}
            </span>
            <div className="text-[13px]">
              <Markdown text={o.reason} />
            </div>
            {o.status === "pending" && (
              <Link
                to="/e/$key"
                params={{ key: o.application.key }}
                search={{ scheda: "approvazioni" }}
                className="self-start text-[12px]"
              >
                {tr("governance.gatepanel.vedi_l_approvazione")}
              </Link>
            )}
          </li>
        ))}
      </ul>
      <ErrorNote error={revoke.error} />
    </section>
  );
}

export type { GateOutcome };
