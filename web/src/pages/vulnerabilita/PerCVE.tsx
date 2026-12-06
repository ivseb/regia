// Vista per CVE (DevSecOps, passo 2; internal/modules/devsecops/vulncve.go). Nelle ondate (una
// libreria usata ovunque, una CVE critica) si ragiona per CVE: quante applicazioni, quante scadute,
// il triage è fatto? Il dettaglio mostra ogni applicazione colpita, le dichiarazioni e il modulo di triage.
import { useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Select } from "../../select";
import { tr } from "../../i18n/core";
import { Criticality, ErrorNote } from "../../ui";
import { STAGE_NAME, vulnApi, type CVEFilters, type CVERow, type Filters, type Triage } from "../../vulnApi";
import { giorniAlla } from "../../vulnTriage";
import { Due, Segni, SevBadge, day, testoEpss } from "./parti";
import { StatementList, TriageForm } from "./Triage";
import { PreparaCorrezione } from "./Operazioni";
import { CampagneDellaCVE } from "./Campagne";

const PAGE = 50;

const TRIAGE_NAME: Record<Triage, string> = {
  get none() { return tr("vulnerabilita.triage_stato.none"); },
  get partial() { return tr("vulnerabilita.triage_stato.partial"); },
  get affected() { return tr("vulnerabilita.triage_stato.affected"); },
  get not_affected() { return tr("vulnerabilita.triage_stato.not_affected"); },
};

export type CVEStage = "" | "untriaged" | "all";
const STAGES: { key: CVEStage; label: string }[] = [
  { key: "", get label() { return tr("vulnerabilita.cve.filtro_aperte"); } },
  { key: "untriaged", get label() { return tr("vulnerabilita.cve.filtro_senza_triage"); } },
  { key: "all", get label() { return tr("vulnerabilita.cve.filtro_tutte"); } },
];

/** La scadenza più vicina tra le vulnerabilità da correggere di una CVE. */
function DueCVE({ c, soon }: { c: CVERow; soon: number }) {
  if (c.open === 0) return <span className="text-muted">—</span>;
  const d = giorniAlla(c.due_at);
  if (d == null) return <span className="text-muted">{tr("governance.vulnerabilities.nessuno_sla")}</span>;
  return (
    <span className="tabular">
      {d < 0 || c.overdue > 0 ? (
        <span className="font-semibold text-danger">{tr("vulnerabilita.cve.scadute", { count: c.overdue })}</span>
      ) : (
        <span className={d <= soon ? "font-semibold text-flag" : "text-muted"}>{d === 0 ? tr("governance.vulnerabilities.scade_oggi") : tr("governance.vulnerabilities.tra_giorni", { count: d })}</span>
      )}
      <span className="block text-[11.5px] text-muted">{tr("vulnerabilita.cve.la_prima", { day: day(c.due_at) })}</span>
    </span>
  );
}

function CVELine({ c, soon, open, onOpen }: { c: CVERow; soon: number; open: boolean; onOpen: () => void }) {
  const others = [
    c.not_affected > 0 ? tr("vulnerabilita.cve.non_ci_riguardano", { count: c.not_affected }) : "",
    c.exception > 0 ? tr("vulnerabilita.cve.in_eccezione", { count: c.exception }) : "",
    c.closed > 0 ? tr("vulnerabilita.cve.chiuse", { count: c.closed }) : "",
  ].filter(Boolean);
  return (
    <li className="border-b border-hair" data-testid="riga-cve">
      <div className="grid grid-cols-1 gap-x-4 gap-y-1 px-1 py-2.5 md:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_minmax(0,1fr)_150px]">
        <div className="min-w-0">
          <button type="button" aria-expanded={open} onClick={onOpen} className="flex cursor-pointer flex-wrap items-baseline gap-x-2 border-0 bg-transparent p-0 text-left text-fg">
            <span className="font-mono text-[13px] font-semibold text-accent">{c.cve}</span>
            <SevBadge sev={c.severity} />
          </button>
          <Segni kev={c.kev} epss={c.epss} />
          <span className="block min-w-0 text-[12.5px] text-muted">
            {c.packages.join(", ") || "—"}
            {c.fixed_in && <>{" · "}{tr("governance.vulnerabilities.correggi_con")}{" "}<span className="font-mono">{c.fixed_in}</span></>}
          </span>
        </div>
        <div className="min-w-0 text-[12.5px]">
          <span className="font-medium tabular">{tr("vulnerabilita.cve.da_correggere", { count: c.open })}</span>
          {c.open > 0 && <span className="block text-muted tabular">{tr("vulnerabilita.cve.in_applicazioni", { count: c.applications })}</span>}
          {others.length > 0 && <span className="block text-muted tabular">{others.join(" · ")}</span>}
        </div>
        <div className="min-w-0 text-[12.5px]">
          <span className={`font-medium ${c.triage === "none" ? "text-flag" : ""}`}>{TRIAGE_NAME[c.triage]}</span>
          {c.statements > 0 && <span className="block text-muted">{tr("vulnerabilita.cve.dichiarazioni", { count: c.statements })}</span>}
        </div>
        <div className="text-[12.5px] md:text-right"><DueCVE c={c} soon={soon} /></div>
      </div>
      {open && <CVEPanel cve={c.cve} soon={soon} />}
    </li>
  );
}

/** Il dettaglio di una CVE: le applicazioni colpite, le dichiarazioni e il modulo di triage. */
function CVEPanel({ cve, soon }: { cve: string; soon: number }) {
  const q = useQuery({ queryKey: ["vuln", "cve", cve], queryFn: () => vulnApi.cve(cve) });
  const [msg, setMsg] = useState("");
  const d = q.data;
  const e = testoEpss(d?.epss);
  return (
    <div className="flex flex-col gap-4 border-t border-hair bg-sel/40 px-3 py-3 md:px-4" data-testid="dettaglio-cve">
      <ErrorNote error={q.error} />
      {!d && !q.error && <p className="m-0 text-muted">{tr("governance.vulnerabilities.carico")}</p>}
      {d && (
        <>
          <div className="flex flex-wrap gap-x-5 gap-y-1 text-[13px]">
            <span><span className="label text-muted">{tr("governance.vulnerabilities.prima_rilevazione")}</span>{" "}{day(d.first_seen)}</span>
            {e && <span title={tr("vulnerabilita.epss.title")}><span className="label text-muted">{tr("vulnerabilita.epss.etichetta")}</span>{" "}{e}</span>}
            {d.aliases.length > 0 && <span className="text-muted">{tr("governance.vulnerabilities.anche")}{" "}<span className="font-mono">{d.aliases.join(", ")}</span></span>}
          </div>
          {d.kev && <p className="m-0 max-w-3xl border-l-2 border-danger pl-3 text-[12.5px]" title={tr("vulnerabilita.kev.title")}>{tr("vulnerabilita.kev.spiega")}</p>}
          {msg && <p role="status" className="m-0 border-l-2 border-accent bg-sel px-3 py-2 text-[13px]">{msg} <button type="button" className="ml-2 text-[12px] text-muted underline" onClick={() => setMsg("")}>{tr("governance.vulnerabilities.chiudi")}</button></p>}
          <section className="flex min-w-0 flex-col gap-1" aria-label={tr("vulnerabilita.cve.colpite")}>
            <span className="label text-muted">{tr("vulnerabilita.cve.colpite")}</span>
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-[12.5px]">
                <thead>
                  <tr className="label h-8 text-left text-muted">
                    <th scope="col" className="border-b-2 border-rule pr-3 font-semibold">{tr("governance.requirements.applicazione")}</th>
                    <th scope="col" className="border-b-2 border-rule px-2 font-semibold">{tr("vulnerabilita.cve.col_pacchetto")}</th>
                    <th scope="col" className="border-b-2 border-rule px-2 font-semibold">{tr("governance.vulnerabilities.stadio")}</th>
                    <th scope="col" className="border-b-2 border-rule px-2 font-semibold">{tr("governance.requirements.team")}</th>
                    <th scope="col" className="border-b-2 border-rule pl-2 text-right font-semibold">{tr("governance.requirements.scadenza")}</th>
                  </tr>
                </thead>
                <tbody>
                  {d.items.map((it) => (
                    <tr key={it.id} className="border-b border-hair align-top">
                      <td className="py-2 pr-3">
                        {it.application_key ? (
                          <Link to="/e/$key" params={{ key: it.application_key }} search={{ scheda: "produzione" }} className="font-medium">{it.application}</Link>
                        ) : (
                          <span className="text-muted">{tr("governance.vulnerabilities.senza_applicazione")}</span>
                        )}
                        <span className="block text-muted">
                          {it.criticality && <><Criticality value={it.criticality} critical={it.dora} />{" · "}</>}
                          {it.service ?? "—"}
                        </span>
                      </td>
                      <td className="px-2 py-2">
                        <span className="font-medium">{it.package ?? "—"}</span> <span className="font-mono text-muted">{it.version}</span>
                      </td>
                      <td className="px-2 py-2">
                        <span className="font-medium">{STAGE_NAME[it.stage] ?? it.stage}</span>
                        {it.statement && <span className="block text-muted"><span className="font-mono">{it.statement}</span></span>}
                        {it.exception && <span className="block text-muted"><span className="font-mono">{it.exception}</span></span>}
                        {["open", "taken", "in_progress"].includes(it.stage) && <PreparaCorrezione origin={it.application_origin} finding={it.id} compact />}
                      </td>
                      <td className="px-2 py-2">{it.team ?? <span className="text-muted">{tr("governance.vulnerabilities.senza_team")}</span>}</td>
                      <td className="py-2 pl-2 text-right"><Due it={it} soon={soon} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
          <div className="grid grid-cols-1 gap-x-8 gap-y-5 lg:grid-cols-2">
            <StatementList items={d.statements} onDone={setMsg} />
            <TriageForm d={d} onDone={setMsg} />
            <CampagneDellaCVE d={d} />
          </div>
        </>
      )}
    </div>
  );
}

/** L'elenco per CVE, con i filtri della pagina e quelli propri (triage, scadenza, ordine). */
export function PerCVE({ base, stage, setStage, due, setDue, sort, setSort, soon, openCve, onOpen }: {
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
  const [limit, setLimit] = useState(PAGE);
  const f: CVEFilters = { ...base, stage, due, sort, limit };
  const list = useQuery({ queryKey: ["vuln", "cves", f], queryFn: () => vulnApi.cves(f), placeholderData: keepPreviousData });
  const baseKey = JSON.stringify(base);
  useEffect(() => setLimit(PAGE), [baseKey, stage, due, sort]);
  const items = list.data?.items ?? [];
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={tr("vulnerabilita.cve.elenco")}>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <div role="group" aria-label={tr("vulnerabilita.cve.filtro_triage")} className="flex flex-wrap gap-1">
          {STAGES.map((t) => (
            <button key={t.key} type="button" aria-pressed={stage === t.key} onClick={() => setStage(t.key)}
              className={`cursor-pointer border px-2.5 py-1 text-[12.5px] font-semibold ${stage === t.key ? "border-accent bg-sel text-accent" : "border-hair bg-transparent text-fg"}`}>
              {t.label}
            </button>
          ))}
        </div>
        <label className="flex items-center gap-2 text-[12.5px]">
          <span className="label text-muted">{tr("governance.requirements.scadenza")}</span>
          <Select className="field w-auto py-1" value={due} onChange={(e) => setDue(e.target.value as "" | "overdue")}>
            <option value="">{tr("governance.risks.tutte")}</option>
            <option value="overdue">{tr("governance.vulnerabilities.oltre_la_scadenza")}</option>
          </Select>
        </label>
        <label className="flex items-center gap-2 text-[12.5px]">
          <span className="label text-muted">{tr("governance.vulnerabilities.ordina")}</span>
          <Select className="field w-auto py-1" value={sort ?? ""} onChange={(e) => setSort(e.target.value as CVEFilters["sort"])}>
            <option value="">{tr("vulnerabilita.cve.ordina_urgenza")}</option>
            <option value="applications">{tr("vulnerabilita.cve.ordina_applicazioni")}</option>
            <option value="age">{tr("governance.vulnerabilities.per_anzianita")}</option>
            <option value="epss">{tr("vulnerabilita.cve.ordina_epss")}</option>
          </Select>
        </label>
        <span className="ml-auto text-[12.5px] text-muted tabular" aria-live="polite">{list.data ? tr("vulnerabilita.cve.n_cve", { count: list.data.total }) : ""}</span>
      </div>
      <ErrorNote error={list.error} />
      {list.data && items.length === 0 && <p className="m-0 py-6 text-muted">{tr("vulnerabilita.cve.nessuna")}</p>}
      {/* Una CVE aperta dall'indirizzo ma fuori da questa pagina dell'elenco: il dettaglio sta in alto. */}
      {openCve && list.data && !items.some((c) => c.cve === openCve) && (
        <div className="border border-hair">
          <div className="flex items-baseline justify-between gap-3 px-3 py-2 md:px-4">
            <span className="font-mono text-[13px] font-semibold text-accent">{openCve}</span>
            <button type="button" className="text-[12px] text-muted underline" onClick={() => onOpen("")}>{tr("governance.vulnerabilities.chiudi")}</button>
          </div>
          <CVEPanel cve={openCve} soon={soon} />
        </div>
      )}
      <ul className="m-0 flex list-none flex-col border-t-2 border-rule p-0">
        {items.map((c) => <CVELine key={c.cve} c={c} soon={soon} open={openCve === c.cve} onOpen={() => onOpen(openCve === c.cve ? "" : c.cve)} />)}
      </ul>
      {list.data && list.data.total > items.length && (
        <button type="button" className="btn self-start" onClick={() => setLimit((l) => l + PAGE)}>{tr("governance.vulnerabilities.mostra_altre", { p: list.data.total - items.length })}</button>
      )}
    </section>
  );
}
