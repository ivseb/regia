// La vista «Aggiornamenti» della pagina Vulnerabilità: tutte le pull request aperte dai robot delle
// dipendenze (Renovate, Dependabot e gli autori in più configurati nei connettori), di ogni servizio,
// in un posto solo (GET /api/v1/devsecops/dependency-updates; internal/modules/devsecops/renovate.go).
// Prima quelle da guardare (toccano un pacchetto fermo per una correzione o introducono un override),
// poi le più vecchie. Rispetta il filtro «Applicazione» della pagina (application, l'id
// dell'elemento) e ha il suo selettore, che elenca solo le applicazioni con aggiornamenti aperti
// (anche quelle senza vulnerabilità, che il filtro della pagina non propone). Il dettaglio per servizio, con la configurazione di
// Renovate, resta nella scheda «Servizi e rilasci» dell'applicazione (RenovateServizio.tsx).
import { useMemo, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Select } from "../../select";
import { tr } from "../../i18n/core";
import { ErrorNote, Loading } from "../../ui";
import { campaignApi } from "../../vulnCampaignApi";
import { aggiornamentiDi, applicazioniAggiornamenti, daGuardare, ordinaAggiornamenti } from "../../vulnCampaign";
import { Aggiornamento } from "./RenovateServizio";

export function AggiornamentiDipendenze({ application = "" }: { application?: string }) {
  const q = useQuery({ queryKey: ["vuln-dependency-updates", application], queryFn: () => campaignApi.dependencyUpdates(application), placeholderData: keepPreviousData });
  const [scelta, setApp] = useState("");
  const [soloDaGuardare, setSoloDaGuardare] = useState(false);
  const [soloDaApprovare, setSoloDaApprovare] = useState(false);
  const all = useMemo(() => q.data?.items ?? [], [q.data]);
  const apps = useMemo(() => applicazioniAggiornamenti(all), [all]);
  // La scelta vale finché l'applicazione è nell'elenco (il filtro della pagina può toglierla).
  const app = apps.some((a) => (a.key || "-") === scelta) ? scelta : "";
  const xs = useMemo(() => {
    const per = ordinaAggiornamenti(aggiornamentiDi(all, app));
    return per.filter((u) => (!soloDaGuardare || u.risk !== "ok") && (!soloDaApprovare || u.state === "pending_approval"));
  }, [all, app, soloDaGuardare, soloDaApprovare]);
  const nDaApprovare = aggiornamentiDi(all, app).filter((u) => u.state === "pending_approval").length;
  const red = daGuardare(aggiornamentiDi(all, app));
  const title = tr("vulnerabilita.agg.titolo");
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={title} data-testid="aggiornamenti-dipendenze">
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("vulnerabilita.agg.spiega")}</p>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("vulnerabilita.agg.stato.spiega")}</p>
      <div className="flex flex-wrap items-end gap-x-5 gap-y-2">
        <label className="flex min-w-[220px] flex-col gap-1">
          <span className="label text-muted">{tr("vulnerabilita.agg.filtro.applicazione")}</span>
          <Select className="field py-1.5" value={app} onChange={(e) => setApp(e.target.value)} data-testid="aggiornamenti-applicazione">
            <option value="">{tr("vulnerabilita.agg.filtro.tutte")}</option>
            {apps.map((a) => (
              <option key={a.key || "-"} value={a.key || "-"}>
                {tr("vulnerabilita.agg.filtro.voce", { app: a.key ? a.name : tr("governance.vulnerabilities.senza_applicazione"), count: a.count })}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex items-center gap-2 pb-1.5 text-[13px]">
          <input type="checkbox" className="size-4" checked={soloDaGuardare} onChange={(e) => setSoloDaGuardare(e.target.checked)} />
          {tr("vulnerabilita.agg.filtro.da_guardare")}
        </label>
        <label className="flex items-center gap-2 pb-1.5 text-[13px]">
          <input type="checkbox" className="size-4" checked={soloDaApprovare} onChange={(e) => setSoloDaApprovare(e.target.checked)} />
          {tr("vulnerabilita.agg.filtro.da_approvare")}
        </label>
        <span className="ml-auto flex flex-wrap items-baseline gap-x-3 pb-1.5 text-[12.5px] tabular" aria-live="polite">
          {q.data && <span>{tr("vulnerabilita.rnv.n_aggiornamenti", { count: aggiornamentiDi(all, app).length })}</span>}
          {nDaApprovare > 0 && <span>{tr("vulnerabilita.agg.n_da_approvare", { count: nDaApprovare })}</span>}
          {red > 0 && <span className="font-semibold text-danger">{tr("vulnerabilita.rnv.da_guardare", { count: red })}</span>}
        </span>
      </div>
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={3} />}
      {q.data && all.length === 0 && <p className="m-0 max-w-3xl py-6 text-muted">{tr("vulnerabilita.agg.vuoto")}</p>}
      {q.data && all.length > 0 && xs.length === 0 && <p className="m-0 py-6 text-muted">{tr("vulnerabilita.agg.vuoto_filtro")}</p>}
      {xs.length > 0 && (
        <ul className="m-0 flex list-none flex-col border-t-2 border-rule p-0">
          {xs.map((u) => <Aggiornamento key={u.id} u={u} contesto />)}
        </ul>
      )}
    </section>
  );
}
