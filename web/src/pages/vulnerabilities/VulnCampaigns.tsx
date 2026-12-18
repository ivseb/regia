import { useHistoryPage } from "../../components/HistoryPages";
// Campagne con ricette (DevSecOps, passo 5; internal/modules/devsecops/campaigns.go): la stessa CVE
// su più servizi, aperta da chi fa sicurezza dalla vista per CVE, con una scadenza, un responsabile e
// una ricetta (la strada consigliata). I bersagli e il loro avanzamento si calcolano da soli da
// vulnerabilità, correzioni e rilasci; chi usa una libreria interna «a monte» aspetta che la versione
// corretta sia rilasciata. Una correzione con una strada peggiore della ricetta si segnala qui.
import { useEffect, useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../select";
import { tr } from "../../i18n/core";
import { ErrorNote, ago } from "../../ui";
import { Dialog } from "../work-ui";
import { vulnApi, type CVEDetail } from "../../vulnApi";
import {
  campaignApi,
  type CampaignDetail,
  type CampaignInput,
  type CampaignItem,
  type CampaignTarget,
  type Recipe,
} from "../../vulnCampaignApi";
import { PreparaCorrezione } from "./Operations";
import { STRADE, giorniAllaScadenza, ordinaBersagli, percentuale, dataOraLocale } from "../../vulnCampaign";
import { SevBadge, day, dataOra } from "./parts";
import { VerdettoBadge } from "./Fixes";
import { Markdown } from "../../markdown";
import { ModificaCampagna, RicetteElenco } from "./ManageableCampaigns";

export const STATO_BERSAGLIO: Record<string, string> = {
  get late() {
    return tr("vulnerabilities.cmp.stato.late");
  },
  get todo() {
    return tr("vulnerabilities.cmp.stato.todo");
  },
  get waiting_upstream() {
    return tr("vulnerabilities.cmp.stato.waiting_upstream");
  },
  get in_progress() {
    return tr("vulnerabilities.cmp.stato.in_progress");
  },
  get ready() {
    return tr("vulnerabilities.cmp.stato.ready");
  },
  get released() {
    return tr("vulnerabilities.cmp.stato.released");
  },
  get not_affected() {
    return tr("vulnerabilities.cmp.stato.not_affected");
  },
  get exception() {
    return tr("vulnerabilities.cmp.stato.exception");
  },
};
const STATO_MARK: Record<string, string> = {
  late: "bg-danger",
  todo: "bg-flag",
  waiting_upstream: "bg-muted",
  in_progress: "bg-accent",
  ready: "bg-accent",
  released: "bg-ok",
  not_affected: "bg-hair",
  exception: "bg-hair",
};

/** Come si muove la libreria, a parole (le strade del correttore). */
export const STRADA: Record<string, string> = {
  get lockfile() {
    return tr("vulnerabilities.cmp.strada.lockfile");
  },
  get direct() {
    return tr("vulnerabilities.cmp.strada.direct");
  },
  get parent() {
    return tr("vulnerabilities.cmp.strada.parent");
  },
  get major() {
    return tr("vulnerabilities.cmp.strada.major");
  },
  get override() {
    return tr("vulnerabilities.cmp.strada.override");
  },
  get base_image() {
    return tr("vulnerabilities.cmp.strada.base_image");
  },
  get os_packages() {
    return tr("vulnerabilities.cmp.strada.os_packages");
  },
  get remove() {
    return tr("vulnerabilities.cmp.strada.remove");
  },
};

export type CampaignStage = "open" | "closed" | "all";
const STAGES: { key: CampaignStage; label: string }[] = [
  {
    key: "open",
    get label() {
      return tr("vulnerabilities.cmp.filtro.open");
    },
  },
  {
    key: "closed",
    get label() {
      return tr("vulnerabilities.cmp.filtro.closed");
    },
  },
  {
    key: "all",
    get label() {
      return tr("vulnerabilities.cmp.filtro.all");
    },
  },
];

function useRicarica() {
  const qc = useQueryClient();
  return () => {
    qc.invalidateQueries({ queryKey: ["vuln"] });
    qc.invalidateQueries({ queryKey: ["vuln-campaigns"] });
  };
}

/** Lo stato di un bersaglio: un quadratino e la parola; se è in ritardo, anche a che punto è. */
export function StatoBadge({ t }: { t: Pick<CampaignTarget, "state" | "phase"> }) {
  return (
    <span className="inline-flex flex-wrap items-center gap-x-1.5 whitespace-nowrap" data-stato={t.state}>
      <span aria-hidden="true" className={`inline-block size-2.5 ${STATO_MARK[t.state] ?? "bg-hair"}`} />
      <span className={`font-semibold ${t.state === "late" ? "text-danger" : ""}`}>
        {STATO_BERSAGLIO[t.state] ?? t.state}
      </span>
      {t.state === "late" && t.phase !== "late" && (
        <span className="text-muted">· {STATO_BERSAGLIO[t.phase] ?? t.phase}</span>
      )}
    </span>
  );
}

/** La barra dell'avanzamento: chiusi o esclusi sul totale. */
function Avanzamento({ c }: { c: CampaignItem }) {
  const p = percentuale(c.summary.done, c.summary.total);
  return (
    <span className="flex min-w-0 flex-col gap-1">
      <span
        className="h-1.5 w-full bg-hair"
        role="progressbar"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={p}
        aria-label={tr("vulnerabilities.cmp.avanzamento")}
      >
        <span className="block h-full bg-ok" style={{ width: `${p}%` }} />
      </span>
      <span className="text-[12px] tabular">
        {tr("vulnerabilities.cmp.chiusi_su", { done: c.summary.done, total: c.summary.total, p })}
      </span>
    </span>
  );
}

function OreResidue({ due }: { due: string }) {
  const ms = Date.parse(due) - Date.now();
  const total = Math.ceil(Math.abs(ms) / 60_000);
  return (
    <span className={ms < 0 ? "font-semibold text-danger" : "font-medium text-flag"}>
      {tr(ms < 0 ? "cveOps.overBy" : "cveOps.timeLeft", { hours: Math.floor(total / 60), minutes: total % 60 })}
    </span>
  );
}

function Scadenza({ c }: { c: CampaignItem }) {
  if (c.status === "closed")
    return <span className="text-muted">{tr("vulnerabilities.cmp.chiusa_il", { day: day(c.closed_at) })}</span>;
  const d = giorniAllaScadenza(c.due_at);
  if (d == null) return <span className="text-muted">—</span>;
  return (
    <span className="tabular">
      {Math.abs(Date.parse(c.due_at) - Date.now()) <= 48 * 3_600_000 ? (
        <OreResidue due={c.due_at} />
      ) : d < 0 ? (
        <span className="font-semibold text-danger">{tr("vulnerabilities.cmp.scaduta_da", { count: -d })}</span>
      ) : (
        <span className={d <= 1 ? "font-semibold text-flag" : ""}>
          {d === 0
            ? tr("governance.vulnerabilities.scade_oggi")
            : tr("governance.vulnerabilities.tra_giorni", { count: d })}
        </span>
      )}
      <span className="block text-[11.5px] text-muted">
        {tr("vulnerabilities.cmp.entro", { day: dataOra(c.due_at) })}
      </span>
    </span>
  );
}

/** I numeri che contano di una campagna, in una riga. */
function Conteggi({ c }: { c: CampaignItem }) {
  const parts = ["late", "todo", "waiting_upstream", "in_progress", "ready"]
    .filter((s) => (c.summary.counts[s] ?? 0) > 0)
    .map((s) => `${c.summary.counts[s]} ${STATO_BERSAGLIO[s].toLowerCase()}`);
  return (
    <span className="block text-[12px] text-muted">
      {parts.join(" · ")}
      {c.summary.worse > 0 && (
        <span className="font-semibold text-flag">
          {parts.length > 0 ? " · " : ""}
          {tr("vulnerabilities.cmp.peggiori", { count: c.summary.worse })}
        </span>
      )}
    </span>
  );
}

function CampaignLine({
  c,
  open,
  onOpen,
  onDone,
}: {
  c: CampaignItem;
  open: boolean;
  onOpen: () => void;
  onDone: (m: string) => void;
}) {
  return (
    <li className="border-b border-hair" data-testid="riga-campagna">
      <div className="grid grid-cols-1 gap-x-4 gap-y-1 px-1 py-2.5 md:grid-cols-[minmax(0,1.5fr)_minmax(0,1fr)_minmax(0,1fr)_150px]">
        <div className="min-w-0">
          <button
            type="button"
            aria-expanded={open}
            onClick={onOpen}
            className="flex cursor-pointer flex-wrap items-baseline gap-x-2 border-0 bg-transparent p-0 text-left text-fg"
          >
            <span className="font-mono text-[13px] font-semibold text-accent">{c.code}</span>
            <span className="font-semibold">{c.title}</span>
          </button>
          <span className="flex flex-wrap items-baseline gap-x-2 text-[12.5px] text-muted">
            {c.cve && <span className="font-mono">{c.cve}</span>}
            {c.severity && <SevBadge sev={c.severity} />}
            {c.package && <span>{c.package}</span>}
          </span>
        </div>
        <div className="min-w-0 text-[12.5px]">
          <Avanzamento c={c} />
          <Conteggi c={c} />
        </div>
        <div className="min-w-0 text-[12.5px]">
          <span className="text-muted">{tr("vulnerabilities.cmp.responsabile")}</span> {c.owner ?? "—"}
          {c.recipe && (
            <span className="block text-muted">
              {tr("vulnerabilities.cmp.ricetta_breve", {
                code: c.recipe.code,
                strada: STRADA[c.recipe.strategy] ?? c.recipe.strategy,
              })}
            </span>
          )}
        </div>
        <div className="text-[12.5px] md:text-right">
          <Scadenza c={c} />
        </div>
      </div>
      {open && <CampaignPanel id={c.id} onDone={onDone} />}
    </li>
  );
}

/** La ricetta a parole: cosa portare a quale versione, e come. */
function RicettaTesto({ r }: { r: Recipe }) {
  return (
    <div className="flex flex-col gap-1 text-[13px]" data-testid="ricetta">
      <span>
        {r.safe_version
          ? tr("vulnerabilities.cmp.ricetta.porta", { pkg: r.package, version: r.safe_version })
          : tr("vulnerabilities.cmp.ricetta.correggi", { pkg: r.package })}{" "}
        {r.parent
          ? tr("vulnerabilities.cmp.ricetta.come_padre", { strada: STRADA[r.strategy] ?? r.strategy, parent: r.parent })
          : tr("vulnerabilities.cmp.ricetta.come", { strada: STRADA[r.strategy] ?? r.strategy })}
      </span>
      {r.notes && (
        <div className="text-muted">
          <Markdown text={r.notes} />
        </div>
      )}
    </div>
  );
}

function Bersaglio({ t, due }: { t: CampaignTarget; due: string }) {
  return (
    <tr className="border-b border-hair align-top" data-testid="bersaglio" data-servizio={t.service}>
      <td className="py-2 pr-3">
        <span className="font-medium">{t.service}</span>
        {t.upstream && (
          <span className="ml-1.5 text-[11.5px] font-semibold uppercase text-accent">
            {tr("vulnerabilities.cmp.a_monte")}
          </span>
        )}
        <span className="block text-muted">
          {t.application_key ? (
            <Link to="/e/$key" params={{ key: t.application_key }} search={{ scheda: "produzione" }}>
              {t.application}
            </Link>
          ) : (
            tr("governance.vulnerabilities.senza_applicazione")
          )}
          {t.team && (
            <>
              {" · "}
              {t.team}
            </>
          )}
        </span>
      </td>
      <td className="px-2 py-2">
        <StatoBadge t={t} />
        {t.due_at && (
          <span className="block text-[12.5px] text-muted">{tr("cveOps.sla", { day: dataOra(t.due_at) })}</span>
        )}
        {t.due_at && Date.parse(t.due_at) < Date.parse(due) && (
          <span className="block text-[12.5px] font-medium text-flag">{tr("cveOps.conflict")}</span>
        )}
        {t.uses_upstream && t.phase === "waiting_upstream" && (
          <span className="block text-muted">{tr("vulnerabilities.cmp.usa_il_monte")}</span>
        )}
      </td>
      <td className="px-2 py-2">
        {t.fix ? (
          <>
            <span className="flex flex-wrap items-baseline gap-x-2">
              <Link
                to="/devsecops/vulnerabilities"
                search={{ vista: "correzioni", fx: t.fix.code }}
                className="font-mono font-semibold"
              >
                {t.fix.code}
              </Link>
              <VerdettoBadge v={t.fix.verdict} />
              {t.fix.pending && <span className="font-semibold text-flag">{tr("vulnerabilities.cmp.da_firmare")}</span>}
            </span>
            {t.fix.worse && (
              <span className="mt-0.5 block border-l-2 border-flag pl-2 text-[12px]" data-testid="strada-peggiore">
                {tr("vulnerabilities.cmp.strada_peggiore", { strada: STRADA[t.fix.strategy] ?? t.fix.strategy })}
              </span>
            )}
          </>
        ) : t.can_act && t.finding_id && (t.phase === "todo" || t.state === "todo") ? (
          // Operazioni (passo 4): la preparazione si avvia bersaglio per bersaglio; il server la
          // rende idempotente e applica limiti, perimetro e approvazione del workflow.
          <PreparaCorrezione origin={t.application_origin} finding={t.finding_id} compact />
        ) : (
          <span className="text-muted">—</span>
        )}
      </td>
      <td className="py-2 pl-2 text-right tabular">
        {t.open > 0 ? (
          tr("vulnerabilities.cmp.aperte", { count: t.open })
        ) : (
          <span className="text-muted">{tr("vulnerabilities.cmp.nessuna_aperta")}</span>
        )}
      </td>
    </tr>
  );
}

/** Il dettaglio di una campagna: ricetta, monte, bersagli con il loro stato, chiusura. */
function CampaignPanel({ id, onDone }: { id: string; onDone: (m: string) => void }) {
  const q = useQuery({ queryKey: ["vuln-campaigns", "detail", id], queryFn: () => campaignApi.campaign(id) });
  const [closing, setClosing] = useState(false);
  const [editing, setEditing] = useState(false);
  const d = q.data;
  const targets = d ? ordinaBersagli(d.targets) : [];
  const th = "border-b-2 border-rule px-2 font-semibold first:pl-0";
  return (
    <div
      className="flex flex-col gap-5 border-t border-hair bg-sel/40 px-3 py-3 md:px-4"
      data-testid="dettaglio-campagna"
    >
      <ErrorNote error={q.error} />
      {!d && !q.error && <p className="m-0 text-muted">{tr("governance.vulnerabilities.carico")}</p>}
      {d && (
        <>
          <div className="flex flex-wrap gap-x-6 gap-y-1 text-[13px]">
            <span>
              <span className="label text-muted">{tr("vulnerabilities.cmp.responsabile")}</span> {d.owner ?? "—"}
            </span>
            <span>
              <span className="label text-muted">{tr("vulnerabilities.cmp.scadenza")}</span> {dataOra(d.due_at)}
            </span>
            {d.initial_due_at && d.initial_due_at !== d.due_at && (
              <span>{tr("cveOps.initial", { day: dataOra(d.initial_due_at) })}</span>
            )}
            {d.reference_rule && d.reference_due_at && (
              <span className="basis-full text-[13px] text-muted">
                {tr(`cveOps.rule.${d.reference_rule}`, {
                  at: dataOra(d.reference_at),
                  day: dataOra(d.reference_due_at),
                })}
                {Date.parse(d.due_at) > Date.parse(d.reference_due_at) && (
                  <b className="ml-1 text-flag">{tr("cveOps.later")}</b>
                )}
              </span>
            )}
            <span>
              <span className="label text-muted">{tr("vulnerabilities.cmp.aperta")}</span>{" "}
              {tr("vulnerabilities.cmp.aperta_da", { who: d.created_by ?? "—", when: ago(d.created_at) })}
            </span>
            {d.cve && (
              <Link to="/devsecops/vulnerabilities" search={{ vista: "cve", cve: d.cve }} className="font-mono">
                {d.cve}
              </Link>
            )}
          </div>
          {d.status === "closed" && (
            <p className="m-0 border-l-2 border-ok pl-3 text-[12.5px]">
              {tr("vulnerabilities.cmp.chiusa_da", { who: d.closed_by ?? "—", day: day(d.closed_at) })}
              {d.close_note && <span className="block text-muted">{d.close_note}</span>}
            </p>
          )}
          <div className="grid grid-cols-1 gap-x-8 gap-y-4 lg:grid-cols-2">
            <section className="flex min-w-0 flex-col gap-1.5" aria-label={tr("vulnerabilities.cmp.ricetta.titolo")}>
              <span className="label text-muted">{tr("vulnerabilities.cmp.ricetta.titolo")}</span>
              {d.recipe ? (
                <RicettaTesto r={d.recipe} />
              ) : (
                <p className="m-0 text-[12.5px] text-muted">{tr("vulnerabilities.cmp.ricetta.nessuna")}</p>
              )}
            </section>
            {d.upstream && (
              <section
                className="flex min-w-0 flex-col gap-1.5"
                aria-label={tr("vulnerabilities.cmp.monte.titolo")}
                data-testid="monte"
              >
                <span className="label text-muted">{tr("vulnerabilities.cmp.monte.titolo")}</span>
                <p className="m-0 text-[13px]">
                  {tr("vulnerabilities.cmp.monte.spiega", {
                    service: d.upstream.service,
                    count: d.upstream.dependents,
                  })}{" "}
                  {d.upstream.released ? (
                    <span className="font-semibold text-ok">
                      {tr("vulnerabilities.cmp.monte.rilasciato", {
                        version: d.upstream.version || "—",
                        day: day(d.upstream.released_at),
                      })}
                    </span>
                  ) : (
                    <span className="font-semibold text-flag">
                      {d.upstream.version
                        ? tr("vulnerabilities.cmp.monte.aspetta_versione", { version: d.upstream.version })
                        : tr("vulnerabilities.cmp.monte.aspetta")}
                    </span>
                  )}
                </p>
              </section>
            )}
          </div>

          <section className="flex min-w-0 flex-col gap-1" aria-label={tr("vulnerabilities.cmp.bersagli")}>
            <span className="label text-muted">{tr("vulnerabilities.cmp.bersagli")}</span>
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-[12.5px]">
                <thead>
                  <tr className="label h-8 text-left text-muted">
                    <th scope="col" className={th}>
                      {tr("governance.devsecops.servizio")}
                    </th>
                    <th scope="col" className={th}>
                      {tr("vulnerabilities.cmp.col_stato")}
                    </th>
                    <th scope="col" className={th}>
                      {tr("vulnerabilities.cmp.col_correzione")}
                    </th>
                    <th scope="col" className={`${th} text-right`}>
                      {tr("vulnerabilities.cmp.col_vulnerabilita")}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {targets.map((t) => (
                    <Bersaglio key={t.service_id} t={t} due={d.due_at} />
                  ))}
                </tbody>
              </table>
            </div>
            {targets.length === 0 && <p className="m-0 text-muted">{tr("vulnerabilities.cmp.nessun_bersaglio")}</p>}
          </section>

          {d.can_manage && d.status === "open" && (
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                className="btn touch-44 ml-auto"
                onClick={() => setEditing(true)}
                data-testid="modifica-campagna-apri"
              >
                {tr("manageable.modifica")}
              </button>
              <button type="button" className="btn touch-44" onClick={() => setClosing(true)}>
                {tr("vulnerabilities.cmp.chiudi.azione")}
              </button>
            </div>
          )}

          <details className="border-t border-hair pt-2" data-testid="dettagli-tecnici">
            <summary className="cursor-pointer text-[12.5px] font-semibold text-muted">
              {tr("vulnerabilities.fx.tecnici.titolo")}
            </summary>
            <dl className="mt-3 grid grid-cols-[170px_minmax(0,1fr)] gap-x-2 gap-y-1 text-[12.5px]">
              <dt className="text-muted">{tr("vulnerabilities.cmp.tecnici.filtro")}</dt>
              <dd className="m-0 font-mono">{[d.cve, d.package].filter(Boolean).join(" · ")}</dd>
              {d.recipe && (
                <>
                  <dt className="text-muted">{tr("vulnerabilities.cmp.tecnici.ricetta")}</dt>
                  <dd className="m-0 font-mono">
                    {d.recipe.code} · {d.recipe.strategy}
                    {d.recipe.parent ? ` · ${d.recipe.parent}` : ""}
                    {d.recipe.safe_version ? ` · ≥ ${d.recipe.safe_version}` : ""}
                  </dd>
                </>
              )}
              {d.upstream && (
                <>
                  <dt className="text-muted">{tr("vulnerabilities.cmp.tecnici.monte")}</dt>
                  <dd className="m-0 font-mono">
                    {d.upstream.package}
                    {d.upstream.version ? `@${d.upstream.version}` : ""}
                  </dd>
                </>
              )}
              <dt className="text-muted">{tr("vulnerabilities.cmp.tecnici.calcolo")}</dt>
              <dd className="m-0">{tr("vulnerabilities.cmp.tecnici.calcolo_spiega")}</dd>
            </dl>
          </details>
          {editing && (
            <ModificaCampagna
              d={d}
              onClose={() => setEditing(false)}
              onDone={(m) => {
                setEditing(false);
                onDone(m);
              }}
            />
          )}
          {closing && (
            <CloseDialog
              d={d}
              onClose={() => setClosing(false)}
              onDone={(m) => {
                setClosing(false);
                onDone(m);
              }}
            />
          )}
        </>
      )}
    </div>
  );
}

function CloseDialog({ d, onClose, onDone }: { d: CampaignDetail; onClose: () => void; onDone: (m: string) => void }) {
  const ricarica = useRicarica();
  const [note, setNote] = useState("");
  const open = d.summary.total - d.summary.done;
  const m = useMutation({
    mutationFn: () => campaignApi.close(d.id, note.trim()),
    onSuccess: (r) => {
      ricarica();
      onDone(tr("vulnerabilities.cmp.chiudi.fatto", { code: r.code }));
    },
  });
  const missing = open > 0 && !note.trim();
  return (
    <Dialog title={tr("vulnerabilities.cmp.chiudi.titolo", { code: d.code })} onClose={onClose}>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!missing) m.mutate();
        }}
      >
        <p className="m-0 text-[12.5px]">
          {open > 0
            ? tr("vulnerabilities.cmp.chiudi.aperti", { count: open })
            : tr("vulnerabilities.cmp.chiudi.completa")}
        </p>
        <label className="flex flex-col gap-1">
          <span className="label">
            {open > 0 ? tr("vulnerabilities.cmp.chiudi.perche") : tr("vulnerabilities.cmp.chiudi.nota")}
          </span>
          <textarea
            className="field min-h-20"
            required={open > 0}
            value={note}
            onChange={(e) => setNote(e.target.value)}
          />
        </label>
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary" disabled={m.isPending || missing}>
            {tr("vulnerabilities.cmp.chiudi.conferma")}
          </button>
          <button type="button" className="btn" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}

/** La vista «Campagne»: elenco con l'avanzamento e il dettaglio della campagna aperta. */
export function VulnCampaigns({ openCmp, onOpen }: { openCmp: string; onOpen: (code: string) => void }) {
  const [stage, setStage] = useState<CampaignStage>("open");
  const [msg, setMsg] = useState("");
  const history = useHistoryPage(stage);
  const list = useQuery({
    queryKey: ["vuln-campaigns", "list", stage, history.params],
    queryFn: () => campaignApi.campaigns(stage, "", history.params),
  });
  const items = list.data?.items ?? [];
  const isOpen = (c: CampaignItem) => openCmp !== "" && (openCmp.toUpperCase() === c.code || openCmp === c.id);
  const title = tr("vulnerabilities.cmp.elenco");
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={title}>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("vulnerabilities.cmp.spiega")}</p>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <div role="group" aria-label={tr("vulnerabilities.cmp.filtro.titolo")} className="flex flex-wrap gap-1">
          {STAGES.map((t) => (
            <button
              key={t.key}
              type="button"
              aria-pressed={stage === t.key}
              onClick={() => setStage(t.key)}
              className={`cursor-pointer border px-2.5 py-1 text-[12.5px] font-semibold ${stage === t.key ? "border-accent bg-sel text-accent" : "border-hair bg-transparent text-fg"}`}
            >
              {t.label}
            </button>
          ))}
        </div>
        <span className="ml-auto text-[12.5px] text-muted tabular" aria-live="polite">
          {list.data ? tr("vulnerabilities.cmp.n_campagne", { count: list.data.page.total }) : ""}
        </span>
      </div>
      <ErrorNote error={list.error} />
      <RicetteElenco onDone={setMsg} />
      {msg && (
        <p role="status" className="m-0 border-l-2 border-accent bg-sel px-3 py-2 text-[13px]">
          {msg}{" "}
          <button type="button" className="ml-2 text-[12px] text-muted underline" onClick={() => setMsg("")}>
            {tr("governance.vulnerabilities.chiudi")}
          </button>
        </p>
      )}
      {history.controls(list.data?.page.total, list.isFetching)}
      {list.data && items.length === 0 && (
        <p className="m-0 py-6 text-muted">
          {stage === "open" ? tr("vulnerabilities.cmp.nessuna_aperta_elenco") : tr("vulnerabilities.cmp.nessuna")}
        </p>
      )}
      {openCmp && list.data && !items.some(isOpen) && (
        <div className="border border-hair">
          <div className="flex items-baseline justify-between gap-3 px-3 py-2 md:px-4">
            <span className="font-mono text-[13px] font-semibold text-accent">{openCmp}</span>
            <button type="button" className="text-[12px] text-muted underline" onClick={() => onOpen("")}>
              {tr("governance.vulnerabilities.chiudi")}
            </button>
          </div>
          <CampaignPanel id={openCmp} onDone={setMsg} />
        </div>
      )}
      <ul className="m-0 flex list-none flex-col border-t-2 border-rule p-0">
        {items.map((c) => (
          <CampaignLine
            key={c.id}
            c={c}
            open={isOpen(c)}
            onOpen={() => onOpen(isOpen(c) ? "" : c.code)}
            onDone={setMsg}
          />
        ))}
      </ul>
    </section>
  );
}

// ---------------------------------------------------------------------
// Dalla vista per CVE: le campagne della CVE e «Apri una campagna»

/** Le campagne di una CVE, nel suo dettaglio, e il pulsante per aprirne una (chi fa sicurezza). */
export function CampagneDellaCVE({ d }: { d: CVEDetail }) {
  const history = useHistoryPage(d.cve);
  const q = useQuery({
    queryKey: ["vuln-campaigns", "cve", d.cve, history.params],
    queryFn: () => campaignApi.campaigns("all", d.cve, history.params),
  });
  const [opening, setOpening] = useState(false);
  const navigate = useNavigate();
  const items = q.data?.items ?? [];
  const toCampaign = (code: string) =>
    navigate({ to: "/devsecops/vulnerabilities", search: { vista: "campagne", cmp: code } });
  if (!q.data) return null;
  if (!history.params.offset && items.length === 0 && !q.data.can_manage) return null;
  return (
    <section
      className="flex min-w-0 flex-col gap-1.5"
      aria-label={tr("vulnerabilities.cmp.titolo")}
      data-testid="campagne-cve"
    >
      <span className="label text-muted">{tr("vulnerabilities.cmp.titolo")}</span>
      {history.controls(q.data.page.total, q.isFetching)}
      {items.map((c) => (
        <span key={c.id} className="flex flex-wrap items-baseline gap-x-2 text-[12.5px]">
          <Link
            to="/devsecops/vulnerabilities"
            search={{ vista: "campagne", cmp: c.code }}
            className="font-mono font-semibold"
          >
            {c.code}
          </Link>
          <span>{c.title}</span>
          <span className="text-muted">
            ·{" "}
            {c.status === "closed"
              ? tr("vulnerabilities.cmp.filtro.closed").toLowerCase()
              : tr("vulnerabilities.cmp.chiusi_su", {
                  done: c.summary.done,
                  total: c.summary.total,
                  p: percentuale(c.summary.done, c.summary.total),
                })}
          </span>
        </span>
      ))}
      {q.data.can_manage && d.open > 0 && (
        <button type="button" className="btn self-start" onClick={() => setOpening(true)}>
          {tr("vulnerabilities.cmp.apri.azione")}
        </button>
      )}
      {opening && (
        <OpenDialog
          d={d}
          onClose={() => setOpening(false)}
          onDone={(code) => {
            setOpening(false);
            toCampaign(code);
          }}
        />
      )}
    </section>
  );
}

function OpenDialog({ d, onClose, onDone }: { d: CVEDetail; onClose: () => void; onDone: (code: string) => void }) {
  const ricarica = useRicarica();
  const pkgs = d.packages;
  const services = d.services;
  const [pkg, setPkg] = useState(pkgs[0] ?? "");
  const [title, setTitle] = useState(() =>
    pkgs[0] ? tr("vulnerabilities.cmp.apri.titolo_predefinito", { cve: d.cve, pkg: pkgs[0] }) : d.cve,
  );
  const reference = d.campaign_references?.[pkg];
  const [manualDue, setManualDue] = useState<string>();
  const due = manualDue ?? (reference ? dataOraLocale(reference.due_at) : "");
  const [owner, setOwner] = useState("");
  const [recipeId, setRecipeId] = useState("new");
  const [safe, setSafe] = useState(d.fixed_in ?? "");
  const [strategy, setStrategy] = useState("direct");
  const [parent, setParent] = useState("");
  const [notes, setNotes] = useState("");
  const [up, setUp] = useState(false);
  const [upService, setUpService] = useState("");
  const [upPackage, setUpPackage] = useState("");
  const [upVersion, setUpVersion] = useState("");
  const cfg = useQuery({ queryKey: ["vuln-config"], queryFn: vulnApi.config, staleTime: 60_000 });
  const recipes = useQuery({ queryKey: ["vuln-campaigns", "recipes", pkg], queryFn: () => campaignApi.recipes(pkg) });
  // La ricetta già usata per il pacchetto si propone da sola, finché non se ne sceglie una.
  const [recipeTouched, setRecipeTouched] = useState(false);
  useEffect(() => {
    if (recipeTouched) return;
    const first = recipes.data?.items[0];
    setRecipeId(first ? first.id : "new");
  }, [recipes.data, recipeTouched]);
  const needsParent = recipeId === "new" && (strategy === "parent" || strategy === "override");
  const m = useMutation({
    mutationFn: () => {
      const b: CampaignInput = { title: title.trim(), cve: d.cve, package: pkg, owner: owner || undefined };
      if (manualDue) b.due_at = new Date(manualDue).toISOString();
      if (recipeId === "new")
        b.recipe = {
          package: pkg || d.cve,
          safe_version: safe.trim(),
          strategy,
          parent: parent.trim(),
          notes: notes.trim(),
        };
      else if (recipeId) b.recipe_id = recipeId;
      if (up && upService.trim()) {
        b.upstream_service = upService.trim();
        b.upstream_package = upPackage.trim();
        b.upstream_version = upVersion.trim();
      }
      return campaignApi.open(b);
    },
    onSuccess: (r) => {
      ricarica();
      onDone(r.code);
    },
  });
  const missing = !title.trim() || (needsParent && !parent.trim()) || (up && !upService.trim());
  return (
    <Dialog title={tr("vulnerabilities.cmp.apri.titolo", { cve: d.cve })} onClose={onClose} wide>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!missing) m.mutate();
        }}
        data-testid="apri-campagna"
      >
        <p className="m-0 text-[12.5px] text-muted">{tr("cveOps.fullScope")}</p>
        <label className="flex flex-col gap-1">
          <span className="label">{tr("vulnerabilities.cmp.apri.nome")}</span>
          <input className="field" required value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} />
        </label>
        <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
          {pkgs.length > 0 && (
            <label className="flex flex-col gap-1">
              <span className="label">{tr("vulnerabilities.cve.col_pacchetto")}</span>
              <Select
                className="field"
                value={pkg}
                onChange={(e) => {
                  setPkg(e.target.value);
                  setManualDue(undefined);
                }}
              >
                {pkgs.map((p) => (
                  <option key={p} value={p}>
                    {p}
                  </option>
                ))}
                <option value="">{tr("vulnerabilities.cmp.apri.tutti_i_pacchetti")}</option>
              </Select>
            </label>
          )}
          <label className="flex flex-col gap-1">
            <span className="label">{tr("vulnerabilities.cmp.scadenza")}</span>
            <input
              className="field min-w-0"
              type="datetime-local"
              value={due}
              onChange={(e) => setManualDue(e.target.value || undefined)}
            />
            {reference && (
              <span className="text-[12px] text-muted">
                {tr(`cveOps.rule.${reference.rule}`, { at: dataOra(reference.at), day: dataOra(reference.due_at) })}
              </span>
            )}
            {reference && <OreResidue due={reference.due_at} />}
            {reference && manualDue && Date.parse(manualDue) > Date.parse(reference.due_at) && (
              <span className="text-flag">{tr("cveOps.later")}</span>
            )}
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{tr("vulnerabilities.cmp.responsabile")}</span>
            <Select className="field" value={owner} onChange={(e) => setOwner(e.target.value)}>
              <option value="">{tr("vulnerabilities.cmp.apri.io")}</option>
              {(cfg.data?.members ?? []).map((x) => (
                <option key={x.id} value={x.id}>
                  {x.name}
                </option>
              ))}
            </Select>
          </label>
        </div>

        <fieldset className="m-0 flex flex-col gap-2 border border-hair p-3">
          <legend className="label px-1">{tr("vulnerabilities.cmp.ricetta.titolo")}</legend>
          <p className="m-0 text-[12px] text-muted">{tr("vulnerabilities.cmp.apri.ricetta_spiega")}</p>
          <label className="flex flex-col gap-1">
            <span className="sr-only">{tr("vulnerabilities.cmp.ricetta.titolo")}</span>
            <Select
              className="field"
              value={recipeId}
              onChange={(e) => {
                setRecipeId(e.target.value);
                setRecipeTouched(true);
              }}
            >
              {(recipes.data?.items ?? []).map((r) => (
                <option key={r.id} value={r.id}>
                  {r.code} · {r.package}
                  {r.safe_version ? ` ≥ ${r.safe_version}` : ""} · {STRADA[r.strategy] ?? r.strategy}
                </option>
              ))}
              <option value="new">{tr("vulnerabilities.cmp.apri.ricetta_nuova")}</option>
              <option value="">{tr("vulnerabilities.cmp.apri.senza_ricetta")}</option>
            </Select>
          </label>
          {recipeId === "new" && (
            <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
              <label className="flex flex-col gap-1">
                <span className="label">{tr("vulnerabilities.cmp.ricetta.versione")}</span>
                <input
                  className="field font-mono"
                  value={safe}
                  onChange={(e) => setSafe(e.target.value)}
                  maxLength={120}
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="label">{tr("vulnerabilities.cmp.ricetta.strada")}</span>
                <Select className="field" value={strategy} onChange={(e) => setStrategy(e.target.value)}>
                  {STRADE.map((s) => (
                    <option key={s} value={s}>
                      {STRADA[s] ?? s}
                    </option>
                  ))}
                </Select>
              </label>
              <label className="flex flex-col gap-1">
                <span className="label">{tr("vulnerabilities.cmp.ricetta.padre")}</span>
                <input
                  className="field font-mono"
                  value={parent}
                  onChange={(e) => setParent(e.target.value)}
                  required={needsParent}
                  maxLength={300}
                />
                <span className="text-[12px] text-muted">{tr("vulnerabilities.cmp.ricetta.padre_hint")}</span>
              </label>
              <label className="flex flex-col gap-1 md:col-span-3">
                <span className="label">{tr("vulnerabilities.cmp.ricetta.note")}</span>
                <textarea
                  className="field min-h-16"
                  value={notes}
                  onChange={(e) => setNotes(e.target.value)}
                  maxLength={4000}
                />
              </label>
            </div>
          )}
        </fieldset>

        <fieldset className="m-0 flex flex-col gap-2 border border-hair p-3">
          <legend className="label px-1">{tr("vulnerabilities.cmp.monte.titolo")}</legend>
          <label className="flex items-start gap-2 text-[13px]">
            <input type="checkbox" className="mt-1 size-4" checked={up} onChange={(e) => setUp(e.target.checked)} />
            <span>
              {tr("vulnerabilities.cmp.apri.monte")}
              <span className="block text-[12px] text-muted">{tr("vulnerabilities.cmp.apri.monte_hint")}</span>
            </span>
          </label>
          {up && (
            <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
              <label className="flex flex-col gap-1">
                <span className="label">{tr("vulnerabilities.cmp.apri.monte_servizio")}</span>
                <input
                  className="field"
                  list="campagna-servizi"
                  required
                  value={upService}
                  onChange={(e) => setUpService(e.target.value)}
                />
                <datalist id="campagna-servizi">
                  {services.map((s) => (
                    <option key={s} value={s} />
                  ))}
                </datalist>
              </label>
              <label className="flex flex-col gap-1">
                <span className="label">{tr("vulnerabilities.cmp.apri.monte_pacchetto")}</span>
                <input
                  className="field font-mono"
                  value={upPackage}
                  onChange={(e) => setUpPackage(e.target.value)}
                  placeholder={upService}
                />
              </label>
              <label className="flex flex-col gap-1">
                <span className="label">{tr("vulnerabilities.cmp.apri.monte_versione")}</span>
                <input className="field font-mono" value={upVersion} onChange={(e) => setUpVersion(e.target.value)} />
              </label>
            </div>
          )}
        </fieldset>
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary" disabled={m.isPending || missing}>
            {tr("vulnerabilities.cmp.apri.conferma")}
          </button>
          <button type="button" className="btn" onClick={onClose}>
            {tr("governance.compliance.annulla")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}
