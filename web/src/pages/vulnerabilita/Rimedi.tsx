// Rimedi: le vulnerabilità da correggere raggruppate per l'intervento che le chiude, non per CVE
// (internal/modules/devsecops/remedies.go). Una libreria con tre CVE si porta una volta sola alla
// versione più bassa che le chiude tutte; i pacchetti di sistema si correggono ricostruendo
// l'immagine; senza correzione disponibile si decide (eccezione o mitigazione).
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import { ErrorNote } from "../../ui";
import { vulnApi, type Filters, type Remedy } from "../../vulnApi";
import { perApplicazione, riepilogoRimedi } from "../../vulnRimedi";
import { SevBadge, day } from "./parti";

/** Il titolo di un rimedio, a parole: cosa si fa. */
function titolo(r: Remedy): string {
  if (r.kind === "image") return tr("rimedi.tipo.image");
  if (r.kind === "library") return tr("rimedi.tipo.library", { pkg: r.package });
  return r.package ? tr("rimedi.tipo.no_fix", { pkg: r.package }) : tr("rimedi.tipo.no_fix_immagine");
}

/** La riga sotto il titolo: da quale versione a quale, o quanti pacchetti di sistema. */
function dettaglioBreve(r: Remedy): string {
  if (r.kind === "image") return tr("rimedi.sotto.image", { count: r.package_count });
  if (r.kind === "library") return r.current ? tr("rimedi.sotto.library", { da: r.current, a: r.target }) : tr("rimedi.sotto.library_senza", { a: r.target });
  return tr("rimedi.sotto.no_fix");
}

const SALTO: Record<string, () => string> = {
  patch: () => tr("rimedi.salto.patch"),
  minor: () => tr("rimedi.salto.minor"),
  major: () => tr("rimedi.salto.major"),
  unknown: () => tr("rimedi.salto.unknown"),
};

/** Il tipo di salto di versione: un major è avvertito in evidenza, gli altri sono discreti. */
export function BadgeSalto({ jump }: { jump: Remedy["jump"] }) {
  if (!jump) return null;
  const major = jump === "major";
  return (
    <span className={`inline-block border px-1.5 text-[11.5px] font-semibold ${major ? "border-flag text-flag" : "border-hair text-muted"}`} data-testid="salto" data-salto={jump}>
      {(SALTO[jump] ?? SALTO.unknown)()}
    </span>
  );
}

function Riga({ r, open, onOpen }: { r: Remedy; open: boolean; onOpen: () => void }) {
  return (
    <li className="border-b border-hair" data-testid="riga-rimedio" data-kind={r.kind}>
      <div className="grid grid-cols-1 gap-x-4 gap-y-1 px-1 py-2.5 md:grid-cols-[minmax(0,1.6fr)_minmax(0,1fr)_150px]">
        <div className="min-w-0">
          <button type="button" aria-expanded={open} onClick={onOpen} className="flex cursor-pointer flex-wrap items-baseline gap-x-2 border-0 bg-transparent p-0 text-left text-fg">
            <span className="text-[13px] font-semibold text-accent">{titolo(r)}</span>
            <SevBadge sev={r.max_severity} />
          </button>
          <span className="block min-w-0 break-words text-[12.5px] text-muted">
            <span className="font-mono">{dettaglioBreve(r)}</span>
            {r.kind === "library" && <>{" "}<BadgeSalto jump={r.jump} /></>}
          </span>
          <span className="mt-0.5 block text-[12.5px] font-medium" data-testid="chiude">
            {r.kind === "no_fix" ? tr("rimedi.chiude.no_fix", { count: r.findings }) : tr("rimedi.chiude", { count: r.findings })}
          </span>
          {r.kev && <span className="mt-1 inline-block border border-danger px-1.5 text-[11.5px] font-semibold text-danger" title={tr("vulnerabilita.kev.title")}>{tr("vulnerabilita.kev.label")}</span>}
        </div>
        <div className="min-w-0 text-[12.5px]">
          <span className="font-medium">{r.service}</span>
          {r.where.length > 0 ? (
            <span className="block text-muted">{tr("governance.vulnerabilities.gira_in")}{" "}{r.where.map((w) => w.environment).join(" · ")}</span>
          ) : (
            <span className="block text-muted">{tr("ambienti.vuln.riga.non_gira")}</span>
          )}
        </div>
        <div className="text-[12.5px] md:text-right">
          {r.due_at ? (
            <span className={`tabular ${r.overdue ? "font-semibold text-danger" : "text-muted"}`}>{r.overdue ? tr("rimedi.scaduta") : tr("rimedi.scade")}{" "}{day(r.due_at)}</span>
          ) : (
            <span className="text-muted">{tr("governance.vulnerabilities.nessuno_sla")}</span>
          )}
        </div>
      </div>
      {open && <Dettaglio r={r} />}
    </li>
  );
}

/** Il dettaglio di un rimedio aperto: le CVE che chiude e dove gira il servizio. */
function Dettaglio({ r }: { r: Remedy }) {
  return (
    <div className="flex flex-col gap-3 border-t border-hair bg-sel/40 px-3 py-3 text-[12.5px] md:px-4" data-testid="dettaglio-rimedio">
      <div className="flex flex-col gap-1">
        <span className="label text-muted">{tr("rimedi.cve_chiuse")}</span>
        <span className="flex flex-wrap gap-x-3 gap-y-1">
          {r.cves.map((c) => (
            <Link key={c} to="/devsecops/vulnerabilita" search={{ vista: "cve", cve: c }} className="font-mono font-semibold">{c}</Link>
          ))}
          {r.cve_count > r.cves.length && <span className="text-muted">{tr("rimedi.altre_cve", { count: r.cve_count - r.cves.length })}</span>}
        </span>
      </div>
      {r.kind === "image" && r.packages.length > 0 && (
        <div className="flex flex-col gap-1">
          <span className="label text-muted">{tr("rimedi.pacchetti_di_sistema")}</span>
          <span className="font-mono">{r.packages.join(", ")}{r.package_count > r.packages.length ? ` …` : ""}</span>
        </div>
      )}
    </div>
  );
}

/** I rimedi dell'elenco «Da correggere»: stessi filtri dell'elenco, ambiente compreso. */
export function Rimedi({ filtri }: { filtri: Filters }) {
  const q = useQuery({ queryKey: ["vuln", "remedies", filtri], queryFn: () => vulnApi.remedies(filtri) });
  const [aperto, setAperto] = useState("");
  const items = q.data?.items ?? [];
  const r = riepilogoRimedi(items);
  const gruppi = perApplicazione(items);
  return (
    <section className="flex min-w-0 flex-col gap-3" aria-label={tr("rimedi.titolo")} data-testid="rimedi">
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("rimedi.spiega")}</p>
      <ErrorNote error={q.error} />
      {q.data && items.length === 0 && <p className="m-0 py-6 text-muted">{tr("rimedi.nessuno")}</p>}
      {q.data && items.length > 0 && (
        <p className="m-0 text-[13px]" role="status" data-testid="riepilogo-rimedi">
          {tr("rimedi.riepilogo", { count: r.interventi, chiuse: r.chiuse })}
          {r.daDecidere > 0 && <>{" "}{tr("rimedi.riepilogo_da_decidere", { count: r.vulnDaDecidere })}</>}
        </p>
      )}
      {q.data?.truncated && <p className="m-0 text-[12.5px] text-flag">{tr("rimedi.troncato")}</p>}
      {gruppi.map((g) => (
        <div key={g.key} className="flex min-w-0 flex-col" data-testid="gruppo-rimedi">
          <h4 className="m-0 border-b-2 border-rule pb-1 text-[13px] font-semibold">{g.nome}</h4>
          <ul className="m-0 flex list-none flex-col p-0">
            {g.items.map((x) => <Riga key={x.id} r={x} open={aperto === x.id} onOpen={() => setAperto((a) => (a === x.id ? "" : x.id))} />)}
          </ul>
        </div>
      ))}
    </section>
  );
}
