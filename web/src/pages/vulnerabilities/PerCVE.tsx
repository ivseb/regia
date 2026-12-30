import { useHistoryPage } from "../../components/HistoryPages";
import { useHistorySearch } from "../../components/HistoryPages";
// Vista per CVE (DevSecOps; internal/modules/devsecops/remedy/vulncve.go). Nelle emergenze (una
// libreria usata ovunque, una CVE critica) si ragiona per CVE: quante applicazioni, quante scadute,
// il triage è fatto? Il dettaglio mostra ogni applicazione colpita, le dichiarazioni e il modulo di triage.
import { featureOn } from "../../modules";
import { useMe } from "../../shell";
import { HandoffPanel } from "./Handoff";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { tr } from "../../i18n/core";
import { Criticality, ErrorNote, ago } from "../../components/ui";
import {
  STAGE_NAME,
  vulnApi,
  type CVEDetail,
  type CVEFilters,
  type CVERow,
  type Filters,
  type Item,
  type Triage,
} from "../../api/vulnApi";
import { daysTo } from "./vulnTriage";
import { dataOra, Due, Segni, SevBadge, day, epssText } from "./parts";
import { StatementList, TriageForm } from "./Triage";
import { PrepareFix } from "./Operations";
import { CVECampaigns } from "./VulnCampaigns";
import { CVEFix } from "./Fixes";
import { OperationStatus } from "./Operations";

const PAGE = 25;

const TRIAGE_NAME: Record<Triage, string> = {
  get none() {
    return tr("vulnerabilities.triage_status.none");
  },
  get partial() {
    return tr("vulnerabilities.triage_status.partial");
  },
  get affected() {
    return tr("vulnerabilities.triage_status.affected");
  },
  get not_affected() {
    return tr("vulnerabilities.triage_status.not_affected");
  },
  get closed() {
    return tr("vulnerabilities.triage_status.closed");
  },
};

export type CVEStage = "" | "untriaged" | "all";
const STAGES: { key: CVEStage; label: string }[] = [
  {
    key: "",
    get label() {
      return tr("vulnerabilities.cve.open_filter");
    },
  },
  {
    key: "untriaged",
    get label() {
      return tr("vulnerabilities.cve.untriaged_filter");
    },
  },
  {
    key: "all",
    get label() {
      return tr("vulnerabilities.cve.all_filter");
    },
  },
];

/** La scadenza più vicina tra le vulnerabilità da correggere di una CVE. */
function DueCVE({ c, soon }: { c: CVERow; soon: number }) {
  if (c.open === 0) return <span className="text-muted">—</span>;
  const d = daysTo(c.due_at);
  if (d == null) return <span className="text-muted">{tr("governance.vulnerabilities.no_sla")}</span>;
  return (
    <span className="tabular">
      {d < 0 || c.overdue > 0 ? (
        <span className="font-semibold text-danger">{tr("vulnerabilities.cve.scadute", { count: c.overdue })}</span>
      ) : (
        <span className={d <= soon ? "font-semibold text-flag" : "text-muted"}>
          {d === 0
            ? tr("governance.vulnerabilities.expires_today")
            : tr("governance.vulnerabilities.in_days", { count: d })}
        </span>
      )}
      <span className="block text-[11.5px] text-muted">
        {tr("vulnerabilities.cve.la_prima", { day: dataOra(c.due_at) })}
      </span>
    </span>
  );
}

function CVELine({ c, soon, open, onOpen }: { c: CVERow; soon: number; open: boolean; onOpen: () => void }) {
  const readyF = c.ready ?? 0;
  const others = [
    readyF > 0 ? tr("vulnerabilities.cve.ready_plural", { count: readyF }) : "",
    c.not_affected > 0 ? tr("vulnerabilities.cve.not_our_concern", { count: c.not_affected }) : "",
    c.exception > 0 ? tr("vulnerabilities.cve.under_exception", { count: c.exception }) : "",
    c.closed > 0 ? tr("vulnerabilities.cve.chiuse", { count: c.closed }) : "",
  ].filter(Boolean);
  return (
    <li className="border-b border-hair" data-testid="riga-cve">
      <div className="grid grid-cols-1 gap-x-4 gap-y-1 px-1 py-2.5 md:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_minmax(0,1fr)_150px]">
        <div className="min-w-0">
          <button
            type="button"
            aria-expanded={open}
            onClick={onOpen}
            className="flex cursor-pointer flex-wrap items-baseline gap-x-2 border-0 bg-transparent p-0 text-left text-fg"
          >
            <span className="font-mono text-[13px] font-semibold text-accent">{c.cve}</span>
            <SevBadge sev={c.severity} />
          </button>
          <Segni kev={c.kev} epss={c.epss} />
          <span className="block min-w-0 text-[12.5px] text-muted">
            {c.packages.join(", ") || "—"}
            {c.fixed_in && (
              <>
                {" · "}
                {tr("governance.vulnerabilities.fix_with")} <span className="font-mono">{c.fixed_in}</span>
              </>
            )}
          </span>
        </div>
        <div className="min-w-0 text-[12.5px]">
          <span className="font-medium tabular">{tr("vulnerabilities.cve.to_fix", { count: c.open - readyF })}</span>
          {c.open > 0 && (
            <span className="block text-muted tabular">
              {tr("vulnerabilities.cve.in_applications", { count: c.applications })}
            </span>
          )}
          {others.length > 0 && <span className="block text-muted tabular">{others.join(" · ")}</span>}
        </div>
        <div className="min-w-0 text-[12.5px]">
          {!(readyF > 0 && readyF === c.open) && (
            <span
              className={`font-medium ${c.triage === "none" ? "text-flag" : c.triage === "closed" ? "text-muted" : ""}`}
            >
              {TRIAGE_NAME[c.triage]}
            </span>
          )}
          {c.statements > 0 && (
            <span className="block text-muted">{tr("vulnerabilities.cve.declarations", { count: c.statements })}</span>
          )}
        </div>
        <div className="text-[12.5px] md:text-right">
          <DueCVE c={c} soon={soon} />
        </div>
      </div>
      {open && <CVEPanel cve={c.cve} soon={soon} />}
    </li>
  );
}

/** Le richieste «Prepara la correzione» ancora vive (non finite, non respinte). */
const VIVE = ["checking", "running"];

/**
 * Sotto lo stadio di una riga: dove si va a vedere la correzione («in correzione» non portava da nessuna parte)
 * e, per le chiuse da sole, quale versione (e quale change) le ha chiuse.
 */
/** Per questa riga una correzione o una richiesta è già in corso: non se ne offre un'altra, c'è il collegamento. */
const alreadyInProgress = (it: Item, fixes: CVEDetail["fixes"], ops: CVEDetail["operations"]) =>
  fixes.some((f) => f.service_id === it.service_id && !["withdrawn", "abandoned", "failed"].includes(f.status)) ||
  ops.some((o) => o.service_id === it.service_id && VIVE.includes(o.status) && !o.stale);

function HowItCloses({ it, fixes, ops }: { it: Item; fixes: CVEDetail["fixes"]; ops: CVEDetail["operations"] }) {
  const aperta = ["open", "taken", "in_progress"].includes(it.stage);
  if (aperta) {
    const fx = fixes.find(
      (f) =>
        f.service_id === it.service_id && f.status !== "withdrawn" && f.status !== "abandoned" && f.status !== "failed",
    );
    const op = ops.find((o) => o.service_id === it.service_id && (VIVE.includes(o.status) || o.status === "succeeded"));
    if (fx) {
      return (
        <Link
          to="/devsecops/vulnerabilities"
          search={{ view: "fixes", fx: fx.code }}
          className="block text-[12.5px] text-accent underline"
          data-testid="vai-correzione"
        >
          {tr("vulnerabilities.cve.see_fix", { code: fx.code })}
        </Link>
      );
    }
    if (op) {
      return (
        <Link
          to="/devsecops/vulnerabilities"
          search={{ view: "operations", op: op.code }}
          className="block text-[12.5px] text-accent underline"
          data-testid="vai-richiesta"
        >
          {tr("vulnerabilities.cve.see_request", { code: op.code })}
        </Link>
      );
    }
    return null;
  }
  if (it.stage === "closed" && it.closed_reason === "auto") {
    return (
      <span className="block text-[12.5px] text-muted" data-testid="chiusa-da">
        {it.closed_version
          ? it.closed_change
            ? tr("vulnerabilities.cve.closed_by_version_change", {
                version: it.closed_version,
                change: it.closed_change,
              })
            : tr("vulnerabilities.cve.closed_by_version", { version: it.closed_version })
          : tr("vulnerabilities.cve.closed_by_itself")}
      </span>
    );
  }
  return null;
}

/**
 * «E come la chiudo?»: la CVE si chiude da sola quando la produzione non ha più la versione che la contiene;
 * qui le correzioni e le richieste che ci portano, con la linea del tempo e i collegamenti.
 */
function HowTheCVECloses({ d }: { d: CVEDetail }) {
  // Il pulsante «Prepara la correzione» c'è solo con le azioni accese e per il software scritto in casa.
  const operations = featureOn(useMe().data, "operations");
  const canPrepare = operations && d.items.some((it) => it.application_origin !== "third_party");
  const fixes = d.fixes.filter((f) => f.status !== "withdrawn" && f.status !== "abandoned");
  const withdrawnF = d.fixes.length - fixes.length;
  const ops = d.operations.filter((o) => VIVE.includes(o.status) || o.status === "succeeded" || o.stale);
  return (
    <section
      className="flex min-w-0 flex-col gap-2"
      aria-label={tr("vulnerabilities.cve.come.titolo")}
      data-testid="come-si-chiude"
    >
      <span className="label text-muted">{tr("vulnerabilities.cve.come.titolo")}</span>
      <p className="m-0 max-w-3xl text-[12.5px]">{tr("vulnerabilities.cve.come.spiega")}</p>
      {fixes.length === 0 && ops.length === 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {tr(canPrepare ? "vulnerabilities.cve.come.nessuna" : "vulnerabilities.cve.come.none")}
        </p>
      )}
      {fixes.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0">
          {fixes.map((f) => (
            <CVEFix key={f.id} f={f} />
          ))}
        </ul>
      )}
      {withdrawnF > 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {tr("vulnerabilities.cve.come.withdrawn_many", { count: withdrawnF })}
        </p>
      )}
      {ops.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-1 p-0" aria-label={tr("vulnerabilities.cve.come.richieste")}>
          {ops.map((o) => (
            <li
              key={o.id}
              className="flex flex-wrap items-baseline gap-x-3 text-[12.5px]"
              data-testid="richiesta-della-cve"
            >
              <Link
                to="/devsecops/vulnerabilities"
                search={{ view: "operations", op: o.code }}
                className="font-mono font-semibold text-accent underline"
              >
                {o.code}
              </Link>
              <span>{o.service}</span>
              <OperationStatus op={o} />
              <span className="text-muted">{ago(o.updated_at)}</span>
              {o.fix_code && (
                <Link
                  to="/devsecops/vulnerabilities"
                  search={{ view: "fixes", fx: o.fix_code }}
                  className="font-mono font-semibold text-accent underline"
                >
                  {o.fix_code}
                </Link>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/** Il dettaglio di una CVE: le applicazioni colpite, le dichiarazioni e il modulo di triage. */
function CVEPanel({ cve, soon }: { cve: string; soon: number }) {
  const only = !featureOn(useMe().data, "operations");
  const pager = useHistorySearch(cve);
  const first = !pager.params.search && !pager.params.offset;
  // La scheda resta montata mentre si sfogliano le occorrenze. Le bozze
  // di triage e il perimetro della campagna restano legati alla CVE.
  const q = useQuery({
    queryKey: ["vuln", "cve", cve],
    queryFn: () => vulnApi.cve(cve, { limit: pager.params.limit, offset: 0 }),
  });
  const rows = useQuery({
    queryKey: ["vuln", "cve", cve, "rows", pager.params],
    queryFn: () => vulnApi.cve(cve, { ...pager.params, rows: true }),
    enabled: !first,
  });
  const table = first ? q.data : rows.data;
  const [msg, setMsg] = useState("");
  const d = q.data && only ? { ...q.data, operations: [] } : q.data;
  const e = epssText(d?.epss);
  return (
    <div className="flex flex-col gap-4 border-t border-hair bg-sel/40 px-3 py-3 md:px-4" data-testid="dettaglio-cve">
      <ErrorNote error={q.error} />
      {!d && !q.error && <p className="m-0 text-muted">{tr("governance.vulnerabilities.carico")}</p>}
      {d && (
        <>
          <div className="flex flex-wrap gap-x-5 gap-y-1 text-[13px]">
            <span>
              <span className="label text-muted">{tr("governance.vulnerabilities.first_detection")}</span>{" "}
              {dataOra(d.first_seen)}
            </span>
            <span className="basis-full text-muted">{tr("cveOps.cveScope")}</span>
            {e && (
              <span title={tr("vulnerabilities.epss.title")}>
                <span className="label text-muted">{tr("vulnerabilities.epss.etichetta")}</span> {e}
              </span>
            )}
            {d.aliases.length > 0 && (
              <span className="text-muted">
                {tr("governance.vulnerabilities.anche")} <span className="font-mono">{d.aliases.join(", ")}</span>
              </span>
            )}
          </div>
          {d.kev && (
            <p
              className="m-0 max-w-3xl border-l-2 border-danger pl-3 text-[12.5px]"
              title={tr("vulnerabilities.kev.title")}
            >
              {tr("vulnerabilities.kev.spiega")}
            </p>
          )}
          {msg && (
            <p role="status" className="m-0 border-l-2 border-accent bg-sel px-3 py-2 text-[13px]">
              {msg}{" "}
              <button type="button" className="ml-2 text-[12px] text-muted underline" onClick={() => setMsg("")}>
                {tr("governance.vulnerabilities.close")}
              </button>
            </p>
          )}
          {d.open > 0 && <HowTheCVECloses d={d} />}
          <section className="flex min-w-0 flex-col gap-1" aria-label={tr("vulnerabilities.cve.affected")}>
            <span className="label text-muted">{tr("vulnerabilities.cve.affected")}</span>
            {!first && <ErrorNote error={rows.error} />}
            {pager.controls(table?.page?.total, first ? q.isFetching : rows.isFetching)}
            {/* Sotto i 768 px ogni applicazione è una riga-scheda: date e nomi non si spezzano su cinque colonne. */}
            <div className="md:overflow-x-auto">
              <table className="block w-full border-collapse text-[12.5px] md:table">
                <thead className="hidden md:table-header-group">
                  <tr className="label h-8 text-left text-muted">
                    <th scope="col" className="border-b-2 border-rule pr-3 font-semibold">
                      {tr("governance.requirements.applicazione")}
                    </th>
                    <th scope="col" className="border-b-2 border-rule px-2 font-semibold">
                      {tr("vulnerabilities.cve.col_package")}
                    </th>
                    <th scope="col" className="border-b-2 border-rule px-2 font-semibold">
                      {tr("governance.vulnerabilities.stadio")}
                    </th>
                    <th scope="col" className="border-b-2 border-rule px-2 font-semibold">
                      {tr("governance.requirements.team")}
                    </th>
                    <th scope="col" className="border-b-2 border-rule pl-2 text-right font-semibold">
                      {tr("governance.requirements.scadenza")}
                    </th>
                  </tr>
                </thead>
                <tbody className="block md:table-row-group">
                  {table?.items.map((it) => (
                    <tr
                      key={it.id}
                      className="block border-b border-hair py-2 align-top md:table-row md:py-0"
                      data-testid="cve-applicazione"
                    >
                      <td className="block py-0.5 md:table-cell md:py-2 md:pr-3">
                        {it.application_key ? (
                          <Link
                            to="/e/$key"
                            params={{ key: it.application_key }}
                            search={{ tab: "production" }}
                            className="font-medium"
                          >
                            {it.application}
                          </Link>
                        ) : (
                          <span className="text-muted">{tr("governance.vulnerabilities.no_application")}</span>
                        )}
                        <span className="block text-muted">
                          {it.criticality && (
                            <>
                              <Criticality value={it.criticality} critical={it.dora} />
                              {" · "}
                            </>
                          )}
                          {it.service ?? "—"}
                        </span>
                      </td>
                      <td className="block py-0.5 md:table-cell md:px-2 md:py-2">
                        <span className="label mr-1.5 text-muted md:hidden">
                          {tr("vulnerabilities.cve.col_package")}
                        </span>
                        <span className="font-medium">{it.package ?? "—"}</span>{" "}
                        <span className="font-mono text-muted">{it.version}</span>
                      </td>
                      <td className="block py-0.5 md:table-cell md:px-2 md:py-2">
                        <span className="label mr-1.5 text-muted md:hidden">
                          {tr("governance.vulnerabilities.stadio")}
                        </span>
                        <span className="font-medium">{STAGE_NAME[it.stage] ?? it.stage}</span>
                        {it.where?.map((w) => (
                          <span className="block font-medium text-flag" key={w.environment}>
                            {tr("cveOps.present", { env: w.environment, version: w.version })}
                          </span>
                        ))}
                        {it.exception_until && it.stage !== "exception" && (
                          <span className="block">{tr("cveOps.exception", { day: day(it.exception_until) })}</span>
                        )}
                        <HowItCloses it={it} fixes={d.fixes} ops={d.operations} />
                        {it.statement && (
                          <span className="block text-muted">
                            <span className="font-mono">{it.statement}</span>
                          </span>
                        )}
                        {it.exception && (
                          <span className="block text-muted">
                            <span className="font-mono">{it.exception}</span>
                          </span>
                        )}
                        {["open", "taken", "in_progress"].includes(it.stage) &&
                          !alreadyInProgress(it, d.fixes, d.operations) && (
                            <PrepareFix origin={it.application_origin} finding={it.id} compact />
                          )}
                      </td>
                      <td className="block py-0.5 md:table-cell md:px-2 md:py-2">
                        <span className="label mr-1.5 text-muted md:hidden">{tr("governance.requirements.team")}</span>
                        {it.assignee && <span className="block font-medium">{it.assignee}</span>}
                        {it.team ?? <span className="text-muted">{tr("governance.vulnerabilities.no_team")}</span>}
                        <HandoffPanel item={it} prior={table?.handoffs?.[it.id]} can={d.can_assign} />
                      </td>
                      <td className="block py-0.5 md:table-cell md:py-2 md:pl-2 md:text-right">
                        <span className="label mr-1.5 text-muted md:hidden">
                          {tr("governance.requirements.scadenza")}
                        </span>
                        <Due it={it} soon={soon} />
                        <span className="block text-muted">{tr("cveOps.first", { at: dataOra(it.first_seen) })}</span>
                        {it.due_at && (
                          <span className="block text-muted">{tr("cveOps.sla", { day: dataOra(it.due_at) })}</span>
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
          <div className="grid grid-cols-1 gap-x-8 gap-y-5 lg:grid-cols-2">
            <StatementList d={d} onDone={setMsg} />
            {d.open > 0 ? (
              <TriageForm d={d} onDone={setMsg} />
            ) : (
              <p className="m-0 max-w-md text-[12.5px] text-muted" data-testid="triage-non-serve">
                {tr("vulnerabilities.triage.non_serve")}
              </p>
            )}
            <CVECampaigns d={d} />
          </div>
        </>
      )}
    </div>
  );
}

/** L'elenco per CVE, con i filtri della pagina e quelli propri (triage, scadenza, ordine). */
export function PerCVE({
  base,
  stage,
  setStage,
  due,
  setDue,
  sort,
  setSort,
  soon,
  openCve,
  onOpen,
}: {
  base: Filters;
  stage: CVEStage;
  setStage: (s: CVEStage) => void;
  due: "" | "overdue";
  setDue: (d: "" | "overdue") => void;
  sort: CVEFilters["sort"];
  setSort: (s: CVEFilters["sort"]) => void;
  soon: number;
  openCve: string;
  onOpen: (cve: string) => void;
}) {
  const filters: CVEFilters = { ...base, stage, due, sort };
  const history = useHistoryPage(filters, PAGE);
  const f = { ...filters, ...history.params };
  const list = useQuery({ queryKey: ["vuln", "cves", f], queryFn: () => vulnApi.cves(f) });
  const items = list.data?.items ?? [];
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("vulnerabilities.cve.elenco")}>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <div role="group" aria-label={tr("vulnerabilities.cve.triage_filter")} className="flex flex-wrap gap-1">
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
        <label className="flex items-center gap-2 text-[12.5px]">
          <span className="label text-muted">{tr("governance.requirements.scadenza")}</span>
          <Select className="field w-auto py-1" value={due} onChange={(e) => setDue(e.target.value as "" | "overdue")}>
            <option value="">{tr("governance.risks.tutte")}</option>
            <option value="overdue">{tr("governance.vulnerabilities.past_deadline")}</option>
          </Select>
        </label>
        <label className="flex items-center gap-2 text-[12.5px]">
          <span className="label text-muted">{tr("governance.vulnerabilities.ordina")}</span>
          <Select
            className="field w-auto py-1"
            value={sort ?? ""}
            onChange={(e) => setSort(e.target.value as CVEFilters["sort"])}
          >
            <option value="">{tr("vulnerabilities.cve.sort_urgency")}</option>
            <option value="applications">{tr("vulnerabilities.cve.sort_applications")}</option>
            <option value="age">{tr("governance.vulnerabilities.per_age")}</option>
            <option value="epss">{tr("vulnerabilities.cve.sort_epss")}</option>
          </Select>
        </label>
        <span className="ml-auto text-[12.5px] text-muted tabular" aria-live="polite">
          {list.data ? tr("vulnerabilities.cve.n_cve", { count: list.data.total }) : ""}
        </span>
      </div>
      <ErrorNote error={list.error} />
      {list.data && list.data.total > PAGE && history.controls(list.data.total, list.isFetching)}
      {list.data && items.length === 0 && <p className="m-0 py-6 text-muted">{tr("vulnerabilities.cve.nessuna")}</p>}
      {/* Una CVE aperta dall'indirizzo ma fuori da questa pagina dell'elenco: il dettaglio sta in alto. */}
      {openCve && list.data && !items.some((c) => c.cve === openCve) && (
        <div className="border border-hair">
          <div className="flex items-baseline justify-between gap-3 px-3 py-2 md:px-4">
            <span className="font-mono text-[13px] font-semibold text-accent">{openCve}</span>
            <button type="button" className="text-[12px] text-muted underline" onClick={() => onOpen("")}>
              {tr("governance.vulnerabilities.close")}
            </button>
          </div>
          <CVEPanel cve={openCve} soon={soon} />
        </div>
      )}
      <ul className="m-0 flex list-none flex-col border-t-2 border-rule p-0">
        {items.map((c) => (
          <CVELine
            key={c.cve}
            c={c}
            soon={soon}
            open={openCve === c.cve}
            onOpen={() => onOpen(openCve === c.cve ? "" : c.cve)}
          />
        ))}
      </ul>
      {history.controls(list.data?.total, list.isFetching)}
    </section>
  );
}
