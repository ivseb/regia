import { useHistoryPage } from "../../components/HistoryPages";
// Operazioni fuori produzione (DevSecOps, passo 4; internal/modules/devsecops/ops/ops.go e opsview.go):
// Regia avvia nel CI solo le azioni del catalogo approvate dalla sicurezza («Rilancia l'analisi»,
// «Prepara la correzione»), mai in produzione. Qui il pulsante che le avvia (nel dettaglio della
// vulnerabilità, nella vista per CVE e sul servizio) e la cronologia con i filtri.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { featureOn } from "../../modules";
import { useMe } from "../../shell";
import { Select } from "../../components/select";
import { tr } from "../../i18n/core";
import { ErrorNote, ago } from "../../components/ui";
import { Dialog } from "../../components/work-ui";
import {
  OP_KINDS,
  dettagli,
  doveSbloccare,
  statusGroup,
  pulsante,
  typeStatus,
  type OpAvailability,
  type OpGroup,
  type OpKind,
} from "./vulnOps";
import { opsApi, type OpItem, type OpsFilters } from "../../api/vulnOpsApi";
import { day } from "./parts";
import { environmentName } from "../../components/environments";

const PAGE = 25;

export const OP_KIND_NAME: Record<OpKind, string> = {
  get rescan() {
    return tr("vulnerabilities.op.tipo.rescan");
  },
  get prepare_fix() {
    return tr("vulnerabilities.op.tipo.prepare_fix");
  },
  get renovate() {
    return tr("vulnerabilities.op.tipo.renovate");
  },
  get rerun() {
    return tr("panels.az.rerun");
  },
  get rebuild_image() {
    return tr("panels.az.rebuild_image");
  },
  get close_update() {
    return tr("panels.az.close_update");
  },
  get merge_update() {
    return tr("panels.az.merge_update");
  },
  get prepare_release() {
    return tr("panels.az.prepare_release");
  },
  get remove_environment() {
    return tr("panels.az.remove_environment");
  },
};

const STATUS_NAME: Record<string, string> = {
  get checking() {
    return tr("vulnerabilities.op.stato.checking");
  },
  get running() {
    return tr("vulnerabilities.op.stato.running");
  },
  get succeeded() {
    return tr("vulnerabilities.op.stato.succeeded");
  },
  get failed() {
    return tr("vulnerabilities.op.stato.failed");
  },
  get blocked() {
    return tr("vulnerabilities.op.stato.blocked");
  },
  get rejected() {
    return tr("vulnerabilities.op.stato.rejected");
  },
};

const REASON_NAME: Record<string, string> = {
  get production() {
    return tr("vulnerabilities.op.motivo.production");
  },
  get rate_service() {
    return tr("vulnerabilities.op.motivo.rate_service");
  },
  get rate_tenant() {
    return tr("vulnerabilities.op.motivo.rate_tenant");
  },
  get sha_changed() {
    return tr("vulnerabilities.op.motivo.sha_changed");
  },
  get engine_error() {
    return tr("vulnerabilities.op.motivo.engine_error");
  },
  get ci() {
    return tr("vulnerabilities.op.motivo.ci");
  },
};

const VIA_NAME: Record<string, string> = {
  get team() {
    return tr("vulnerabilities.op.via.team");
  },
  get security() {
    return tr("vulnerabilities.op.via.security");
  },
  get supplier() {
    return tr("vulnerabilities.op.via.supplier");
  },
  get release() {
    return tr("panels.az.via.release");
  },
};

/** Perché il pulsante è spento, a parole. */
export const SPENTO: Partial<Record<OpAvailability, string>> = {
  get none() {
    return tr("remedies.op.spento.none");
  },
  get read_only() {
    return tr("vulnerabilities.op.spento.read_only");
  },
  get unapproved() {
    return tr("vulnerabilities.op.spento.unapproved");
  },
  get blocked() {
    return tr("vulnerabilities.op.spento.blocked");
  },
  get forbidden() {
    return tr("vulnerabilities.op.spento.forbidden");
  },
};

/** Il collegamento al posto dove si sblocca un pulsante spento (vuoto se non c'è un posto). */
export function UnlockWith({ reason }: { reason: OpAvailability }) {
  switch (doveSbloccare(reason)) {
    case "prepare":
      return (
        <Link
          to="/devsecops/vulnerabilities/prepare"
          className="text-[12px] text-accent underline"
          data-testid="sblocca-prepara"
        >
          {tr("remedies.op.unlock.prepara")}
        </Link>
      );
    case "actions":
      return (
        <Link
          to="/settings/vulnerabilities"
          search={{ tab: "actions" }}
          className="text-[12px] text-accent underline"
          data-testid="sblocca-azioni"
        >
          {tr("remedies.op.unlock.azioni")}
        </Link>
      );
    default:
      return null;
  }
}

const GROUP_MARK: Record<OpGroup, string> = {
  active: "bg-accent",
  succeeded: "bg-ok",
  failed: "bg-danger",
  stopped: "bg-flag",
};

type Filter = "" | OpGroup;
const FILTRI: { key: Filter; label: string }[] = [
  {
    key: "",
    get label() {
      return tr("vulnerabilities.op.filtro.all");
    },
  },
  {
    key: "active",
    get label() {
      return tr("vulnerabilities.op.filtro.active");
    },
  },
  {
    key: "succeeded",
    get label() {
      return tr("vulnerabilities.op.filtro.succeeded");
    },
  },
  {
    key: "failed",
    get label() {
      return tr("vulnerabilities.op.filtro.failed");
    },
  },
  {
    key: "stopped",
    get label() {
      return tr("vulnerabilities.op.filtro.stopped");
    },
  },
];

function useRicarica() {
  const qc = useQueryClient();
  return () => {
    qc.invalidateQueries({ queryKey: ["vuln-ops"] });
    qc.invalidateQueries({ queryKey: ["ops-availability"] });
  };
}

/** Lo stato: un quadratino colorato e la parola; sotto, il motivo se c'è. */
export function OperationStatus({ op }: { op: OpItem }) {
  const g = statusGroup(op.status);
  return (
    <span className="inline-flex flex-col" data-stato={op.status}>
      <span className="inline-flex items-center gap-1.5 whitespace-nowrap font-semibold">
        <span aria-hidden="true" className={`inline-block size-2.5 ${GROUP_MARK[g]}`} />
        {STATUS_NAME[op.status] ?? op.status}
        {op.stale && <span className="font-normal text-muted">{tr("vulnerabilities.op.no_news")}</span>}
      </span>
      {op.reason && <span className="text-[12px] text-muted">{REASON_NAME[op.reason] ?? op.reason}</span>}
    </span>
  );
}

const TECH_KEYS = ["action", "engine", "environment", "sha", "run_id", "expected_ref", "detail"];

/** I dettagli tecnici, ripiegati: motore, SHA del file, esecuzione, ramo atteso, messaggio. */
export function TechnicalDetails({ op }: { op: OpItem }) {
  const rows = dettagli(op, TECH_KEYS);
  const label: Record<string, string> = {
    get action() {
      return tr("vulnerabilities.op.tech.action");
    },
    get engine() {
      return tr("vulnerabilities.op.tech.engine");
    },
    get environment() {
      return tr("vulnerabilities.op.tech.environment");
    },
    get sha() {
      return tr("vulnerabilities.op.tech.sha");
    },
    get run_id() {
      return tr("vulnerabilities.op.tech.run_id");
    },
    get expected_ref() {
      return tr("vulnerabilities.op.tech.expected_ref");
    },
    get detail() {
      return tr("vulnerabilities.op.tech.detail");
    },
  };
  return (
    <details className="text-[12.5px]">
      <summary className="cursor-pointer text-muted">{tr("vulnerabilities.op.tech.titolo")}</summary>
      <dl className="m-0 mt-1.5 grid grid-cols-[max-content_minmax(0,1fr)] gap-x-3 gap-y-1">
        {rows.map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="label text-muted">{label[k] ?? k}</dt>
            <dd className={`m-0 break-all ${k === "sha" || k === "run_id" || k === "expected_ref" ? "font-mono" : ""}`}>
              {v}
            </dd>
          </div>
        ))}
      </dl>
    </details>
  );
}

/** Il collegamento all'esecuzione nel CI e alla correzione nata dall'operazione. */
function Collegamenti({ op }: { op: OpItem }) {
  if (!op.run_url && !op.fix_code) return null;
  return (
    <span className="flex flex-wrap gap-x-3 text-[12.5px]">
      {op.run_url && (
        <a href={op.run_url} target="_blank" rel="noreferrer">
          {tr("vulnerabilities.op.open_execution")}
        </a>
      )}
      {op.fix_code && (
        <Link
          to="/devsecops/vulnerabilities"
          search={{ view: "fixes", fx: op.fix_code }}
          className="font-mono font-semibold"
        >
          {op.fix_code}
        </Link>
      )}
    </span>
  );
}

type Target = { kind: OpKind; service?: string; finding?: string };

/**
 * «Prepara la correzione» di una vulnerabilità: per il software di terze parti non c'è nulla da
 * preparare nel nostro codice, si corregge aggiornando il prodotto, e al posto del pulsante c'è una riga.
 */
export function PrepareFix({
  origin,
  finding,
  compact,
}: {
  origin?: string | null;
  finding: string;
  compact?: boolean;
}) {
  if (!featureOn(useMe().data, "operations")) return null;
  if (origin === "third_party") {
    return (
      <span className={`text-[12.5px] text-muted ${compact ? "mt-1 block" : ""}`} data-testid="correzione-terze-parti">
        {tr("vulnerabilities.op.terze_parti")}
      </span>
    );
  }
  return <StartOperation kind="prepare_fix" finding={finding} compact={compact} />;
}

/**
 * Il pulsante che avvia un'azione consentita. «compact» (righe di tabelle): lo stato viene dal
 * catalogo, una sola chiamata per pagina, e il controllo per il servizio lo fa il server alla
 * richiesta. Altrimenti (dettaglio) chiede al server lo stato per quel servizio e mostra
 * l'ultima operazione.
 */
export function StartOperation({ kind, service, finding, compact }: Target & { compact?: boolean }) {
  const cat = useQuery({
    queryKey: ["ops-catalog"],
    queryFn: opsApi.catalog,
    enabled: !!compact,
    staleTime: 60_000,
    retry: false,
  });
  const av = useQuery({
    queryKey: ["ops-availability", kind, service ?? "", finding ?? ""],
    queryFn: () => opsApi.availability({ kind, service, finding }),
    enabled: !compact,
    retry: false,
  });
  const [open, setOpen] = useState(false);
  const [msg, setMsg] = useState("");
  const state = compact ? (cat.data ? typeStatus(cat.data.items, kind) : undefined) : av.data?.state;
  const p = pulsante(state, { withoutActionOff: kind === "prepare_fix" });
  const last = av.data?.last;
  // La stessa richiesta è già in corso: non se ne avvia una seconda, si va a vedere quella.
  const inProgress = !compact ? av.data?.running : undefined;
  const withoutNews = !compact && !inProgress && last?.stale ? last : undefined;
  if (!p.show && !last) return null;
  return (
    <span className={`flex flex-col gap-1 ${compact ? "mt-1" : ""}`} data-testid={`operazione-${kind}`}>
      {p.show && (
        <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <button
            type="button"
            className={`btn ${compact ? "px-2 py-0.5 text-[12px]" : ""}`}
            disabled={!p.enabled || !!inProgress}
            onClick={() => setOpen(true)}
            aria-describedby={!p.enabled ? `spento-${kind}-${service ?? finding ?? ""}` : undefined}
          >
            {OP_KIND_NAME[kind]}
          </button>
          {inProgress && (
            <span className="text-[12px] text-muted" data-testid="gia-chiesta">
              {tr("vulnerabilities.op.already_asked", { code: inProgress.code })}
            </span>
          )}
          {withoutNews && (
            <span className="text-[12px] text-muted" data-testid="ripetibile">
              {tr("vulnerabilities.op.ripetibile", { code: withoutNews.code })}
            </span>
          )}
          {!p.enabled && (
            <span
              id={`spento-${kind}-${service ?? finding ?? ""}`}
              className="flex min-w-0 flex-wrap items-baseline gap-x-2 text-[12px] text-muted"
              data-testid={`spento-${kind}`}
            >
              {SPENTO[p.reason]}
              <UnlockWith reason={p.reason} />
            </span>
          )}
        </span>
      )}
      {!compact && last && (
        <span className="flex flex-wrap items-baseline gap-x-2 text-[12.5px]">
          <Link
            to="/devsecops/vulnerabilities"
            search={{ view: "operations", op: last.code }}
            className="font-mono font-semibold"
          >
            {last.code}
          </Link>
          <OperationStatus op={last} />
          <span className="text-muted">{ago(last.updated_at)}</span>
        </span>
      )}
      {msg && (
        <span role="status" className="text-[12.5px]">
          {msg}
        </span>
      )}
      {open && (
        <Conferma
          t={{ kind, service, finding }}
          onClose={() => setOpen(false)}
          onDone={(m) => {
            setOpen(false);
            setMsg(m);
          }}
        />
      )}
    </span>
  );
}

function Conferma({ t, onClose, onDone }: { t: Target; onClose: () => void; onDone: (msg: string) => void }) {
  const ricarica = useRicarica();
  const av = useQuery({
    queryKey: ["ops-availability", t.kind, t.service ?? "", t.finding ?? ""],
    queryFn: () => opsApi.availability(t),
    retry: false,
  });
  const m = useMutation({
    mutationFn: () => opsApi.request(t),
    onSuccess: (r) => {
      ricarica();
      onDone(
        r.deduplicated
          ? tr("vulnerabilities.op.esito.already", { code: r.code })
          : tr("vulnerabilities.op.esito.started", { code: r.code }),
      );
    },
    onError: () => ricarica(),
  });
  const a = av.data;
  const p = pulsante(a?.state);
  return (
    <Dialog title={OP_KIND_NAME[t.kind]} onClose={onClose}>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          m.mutate();
        }}
      >
        <ErrorNote error={av.error} />
        {a && (
          <p className="m-0 text-[13px]">
            {tr(
              t.kind === "prepare_fix"
                ? "vulnerabilities.op.conferma.prepare_fix"
                : "vulnerabilities.op.conferma.rescan",
              { service: a.service, action: a.action },
            )}
          </p>
        )}
        <p className="m-0 text-[12.5px] text-muted">{tr("vulnerabilities.op.conferma.out_of_production")}</p>
        {a?.running && (
          <p className="m-0 text-[12.5px]" data-testid="conferma-in-corso">
            {tr("vulnerabilities.op.conferma.in_progress", { code: a.running.code })}{" "}
            <Link
              to="/devsecops/vulnerabilities"
              search={{ view: "operations", op: a.running.code }}
              className="text-accent underline"
            >
              {tr("vulnerabilities.op.conferma.vedi")}
            </Link>
          </p>
        )}
        {a && !a.running && a.last?.stale && (
          <p className="m-0 text-[12.5px]" data-testid="conferma-ripetibile">
            {tr("vulnerabilities.op.conferma.ripetibile", { code: a.last.code })}{" "}
            <Link
              to="/devsecops/vulnerabilities"
              search={{ view: "operations", op: a.last.code }}
              className="text-accent underline"
            >
              {tr("vulnerabilities.op.conferma.vedi")}
            </Link>
          </p>
        )}
        {p.show && !p.enabled && (
          <p className="m-0 flex flex-wrap items-baseline gap-x-2 text-[12.5px] font-semibold text-flag">
            {SPENTO[p.reason]}
            <UnlockWith reason={p.reason} />
          </p>
        )}
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary" disabled={m.isPending || !p.show || !p.enabled || !!a?.running}>
            {tr("vulnerabilities.op.conferma.start")}
          </button>
          <button type="button" className="btn" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

function OpLine({ op, open, onOpen }: { op: OpItem; open: boolean; onOpen: () => void }) {
  return (
    <li className="border-b border-hair" data-testid="riga-operazione">
      <div className="grid grid-cols-1 gap-x-4 gap-y-1 px-1 py-2.5 md:grid-cols-[minmax(0,1.1fr)_minmax(0,1.2fr)_minmax(0,1fr)_170px]">
        <div className="min-w-0">
          <button
            type="button"
            aria-expanded={open}
            onClick={onOpen}
            className="flex cursor-pointer flex-wrap items-baseline gap-x-2 border-0 bg-transparent p-0 text-left text-fg"
          >
            <span className="font-mono text-[13px] font-semibold text-accent">{op.code}</span>
            <span className="font-medium">{OP_KIND_NAME[op.kind] ?? op.kind}</span>
          </button>
          {op.cve && (
            <span className="block text-[12.5px] text-muted">
              <span className="font-mono">{op.cve}</span>
              {op.package ? ` · ${op.package}` : ""}
            </span>
          )}
        </div>
        <div className="min-w-0 text-[12.5px]">
          {op.application_key ? (
            <Link
              to="/e/$key"
              params={{ key: op.application_key }}
              search={{ tab: "production" }}
              className="font-medium"
            >
              {op.application}
            </Link>
          ) : (
            <span className="text-muted">{tr("governance.vulnerabilities.no_application")}</span>
          )}
          <span className="block text-muted">
            {op.service}
            {op.environment ? ` · ${environmentName(op.environment)}` : ""}
          </span>
        </div>
        <div className="min-w-0 text-[12.5px]">
          <OperationStatus op={op} />
        </div>
        <div className="text-[12.5px] md:text-right">
          <span>{op.requested_by ?? "—"}</span>
          <span className="block text-muted">
            {VIA_NAME[op.via] ?? op.via} · {ago(op.created_at)}
          </span>
        </div>
      </div>
      {open && (
        <div className="flex flex-col gap-2 border-t border-hair bg-sel/40 px-3 py-3 md:px-4">
          <span className="text-[12.5px]">
            {tr("vulnerabilities.op.requested_on", { day: day(op.created_at) })}
            {op.finished_at && (
              <>
                {" · "}
                {tr("vulnerabilities.op.closed_on", { day: day(op.finished_at) })}
              </>
            )}
          </span>
          <Collegamenti op={op} />
          <TechnicalDetails op={op} />
        </div>
      )}
    </li>
  );
}

/** La vista «Operazioni»: cronologia di tutte le richieste, con i filtri per stato e tipo. */
export function Operations({
  base,
  openOp,
  onOpen,
}: {
  base: Pick<OpsFilters, "application" | "q">;
  openOp: string;
  onOpen: (op: string) => void;
}) {
  const [filtro, setFilter] = useState<Filter>("");
  const [kind, setKind] = useState("");
  const filters: OpsFilters = { ...base, status: filtro, kind };
  const history = useHistoryPage(filters, PAGE);
  const f = { ...filters, ...history.params };
  const list = useQuery({ queryKey: ["vuln-ops", f], queryFn: () => opsApi.list(f) });
  const items = list.data?.items ?? [];
  const counts = list.data?.counts;
  const isOpen = (x: OpItem) => openOp !== "" && (openOp.toUpperCase() === x.code || openOp === x.id);
  // Un link diretto può puntare oltre la prima pagina. Dopo una scelta
  // esplicita di pagina o filtro mostriamo solo le righe richieste.
  const unfiltered = !filtro && !kind && !base.q && !base.application && !history.params.offset;
  const outside = !!(unfiltered && openOp && list.data && !items.some(isOpen));
  const linked = useQuery({
    queryKey: ["vuln-ops", "linked", openOp],
    queryFn: () => opsApi.get(openOp),
    enabled: outside,
    retry: false,
  });
  const title = tr("vulnerabilities.op.elenco");
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={title} data-testid="operazioni">
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("vulnerabilities.op.spiega")}</p>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <div role="group" aria-label={tr("vulnerabilities.op.filtro.titolo")} className="flex flex-wrap gap-1">
          {FILTRI.map((t) => (
            <button
              key={t.key || "all"}
              type="button"
              aria-pressed={filtro === t.key}
              onClick={() => setFilter(t.key)}
              className={`cursor-pointer border px-2.5 py-1 text-[12.5px] font-semibold ${filtro === t.key ? "border-accent bg-sel text-accent" : "border-hair bg-transparent text-fg"}`}
            >
              {t.label}
              {counts && <span className="ml-1.5 font-normal text-muted tabular">{counts[t.key || "all"]}</span>}
            </button>
          ))}
        </div>
        <label className="flex items-center gap-2 text-[12.5px]">
          <span className="label text-muted">{tr("vulnerabilities.op.filtro.tipo")}</span>
          <Select className="field w-auto py-1" value={kind} onChange={(e) => setKind(e.target.value)}>
            <option value="">{tr("governance.risks.tutte")}</option>
            {OP_KINDS.map((k) => (
              <option key={k} value={k}>
                {OP_KIND_NAME[k]}
              </option>
            ))}
          </Select>
        </label>
        <span className="ml-auto text-[12.5px] text-muted tabular" aria-live="polite">
          {list.data ? tr("vulnerabilities.op.n_operations", { count: list.data.total }) : ""}
        </span>
      </div>
      <ErrorNote error={list.error} />
      {list.data && list.data.total > PAGE && history.controls(list.data.total, list.isFetching)}
      {outside && <ErrorNote error={linked.error} />}
      {outside && linked.data && (
        <ul className="m-0 list-none border border-hair p-0">
          <OpLine op={linked.data} open onOpen={() => onOpen("")} />
        </ul>
      )}
      {list.data && items.length === 0 && (
        <p className="m-0 py-6 text-muted" data-testid="operazioni-vuote">
          {tr(
            filtro || kind || base.q || base.application
              ? "vulnerabilities.op.nessuna"
              : "vulnerabilities.op.none_ever",
          )}
        </p>
      )}
      <ul className="m-0 flex list-none flex-col border-t-2 border-rule p-0">
        {items.map((x) => (
          <OpLine key={x.id} op={x} open={isOpen(x)} onOpen={() => onOpen(isOpen(x) ? "" : x.code)} />
        ))}
      </ul>
      {history.controls(list.data?.total, list.isFetching)}
    </section>
  );
}
