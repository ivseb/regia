// DevSecOps, scheda «Applicazioni» (/devsecops/applicazioni): dove gira ogni versione di ogni
// servizio, applicazione per applicazione, con le CVE della versione che gira e le analisi dei
// rami. Filtri: solo i team di chi guarda (in partenza), team, testo. Il selettore «Stai
// guardando» evidenzia la colonna dell'ambiente scelto, ricordato per la sessione (ambienti.tsx).
import { useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { AmbienteScelto, ALL_ENVS, EtichettaTerzeParti, FiltroOrigine, envApi, useAmbiente, useOrigine } from "../../ambienti";
import { useDebounced } from "../../casaApi";
import { crumbs } from "../../crumbs";
import { tr } from "../../i18n/core";
import { Select } from "../../select";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading } from "../../ui";
import { DevsecopsTabs } from "../portafoglio-ui";
import { MatriceAmbienti } from "./MatriceAmbienti";

/** Il limite di servizi della matrice (internal/modules/devsecops/envmatrix.go, maxMatrixServices). */
const MAX_SERVIZI = 400;

export function ApplicazioniPage() {
  const [mine, setMine] = useState(true);
  const [team, setTeam] = useState("");
  const [typed, setTyped] = useState("");
  const q = useDebounced(typed.trim(), 300);
  const { env, setEnv, envs } = useAmbiente();
  const { origine, setOrigine } = useOrigine();
  const teams = useQuery({ queryKey: ["teams"], queryFn: api.teams, staleTime: 60_000 });
  const filters = { team, mine, q, origin: origine || undefined };
  const m = useQuery({ queryKey: ["devsecops", "env-matrix", filters], queryFn: () => envApi.matrix(filters), placeholderData: keepPreviousData });
  const d = m.data;
  const empty = d && d.apps.length === 0;
  const filtered = !!(team || q || origine);
  // Chi non è in nessun team con servizi (per esempio l'amministratore) non parte da una pagina
  // vuota: si passa da soli a tutti i team, e lo si dice.
  const [autoAll, setAutoAll] = useState(false);
  useEffect(() => {
    if (empty && mine && !filtered && !m.isPlaceholderData) {
      setMine(false);
      setAutoAll(true);
    }
  }, [empty, mine, filtered, m.isPlaceholderData]);
  return (
    <>
      <PageHeader path={crumbs("devsecops")} title={tr("ambienti.matrice.scheda")} />
      <DevsecopsTabs />
      <div className="flex flex-col gap-6 px-4 pb-24 md:px-7" data-testid="scheda-applicazioni">
        <p className="m-0 max-w-3xl text-muted max-md:hidden">{tr("ambienti.matrice.intro")}</p>
        <section aria-label={tr("governance.vulnerabilities.filtri")} className="flex flex-wrap items-end gap-x-4 gap-y-2.5 border-b border-hair pb-4">
          <label className="flex min-h-[36px] items-center gap-2 text-[13px]">
            <input type="checkbox" className="size-4" checked={mine} onChange={(e) => { setMine(e.target.checked); setAutoAll(false); }} data-testid="solo-miei-team" />
            {tr("ambienti.matrice.solo_miei")}
          </label>
          <label className="flex min-w-0 flex-[0_1_220px] flex-col gap-1">
            <span className="label text-muted">{tr("governance.requirements.team")}</span>
            <Select className="field py-1.5" value={team} onChange={(e) => setTeam(e.target.value)}>
              <option value="">{tr("governance.vulnerabilities.tutti_i_team")}</option>
              <option value="none">{tr("governance.vulnerabilities.senza_team")}</option>
              {(teams.data?.items ?? []).map((t) => <option key={t.id} value={t.id}>{t.name}</option>)}
            </Select>
          </label>
          <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
            <span className="label text-muted">{tr("governance.risks.cerca")}</span>
            <input className="field py-1.5" type="search" placeholder={tr("ambienti.matrice.cerca_placeholder")} value={typed} onChange={(e) => setTyped(e.target.value)} />
          </label>
          <FiltroOrigine origine={origine} setOrigine={setOrigine} className="flex-[0_1_180px]" />
          {envs.length > 1 && <AmbienteScelto env={env} setEnv={setEnv} envs={envs} className="pb-0.5" />}
        </section>

        {autoAll && !mine && !empty && <p className="m-0 text-[13px] text-muted" data-testid="tutti-i-team-da-soli">{tr("ambienti.matrice.nessun_tuo_team")}</p>}
        <ErrorNote error={m.error} />
        {m.isPending && <Loading className="m-0 text-muted" />}
        {d?.truncated && <p className="m-0 border-l-2 border-flag pl-3 text-[13px]" data-testid="matrice-troncata">{tr("ambienti.matrice.troncata", { n: MAX_SERVIZI })}</p>}
        {empty && (
          <div className="flex max-w-2xl flex-col items-start gap-2" data-testid="matrice-vuota">
            {mine ? (
              <>
                <p className="m-0 text-muted">{tr("ambienti.matrice.vuoto_miei")}</p>
                <button type="button" className="btn" onClick={() => setMine(false)}>{tr("ambienti.matrice.mostra_tutti")}</button>
              </>
            ) : filtered ? (
              <p className="m-0 text-muted">{tr("ambienti.matrice.vuoto_filtri")}</p>
            ) : (
              <>
                <p className="m-0 text-muted">{tr("ambienti.matrice.vuoto")}</p>
                <Link to="/devsecops/vulnerabilita/prepara" className="btn no-underline">{tr("prepara.link")}</Link>
              </>
            )}
          </div>
        )}
        {d && !empty && (
          <div className={m.isPlaceholderData ? "opacity-60" : undefined}>
            <MatriceAmbienti data={d} env={env === ALL_ENVS ? undefined : env} />
          </div>
        )}
        {/* Anche a matrice vuota: un'applicazione appena censita non ha ancora servizi e va detto. */}
        {d && (d.no_data?.length ?? 0) > 0 && (
          <p className="m-0 max-w-3xl text-[13px] text-muted" data-testid="senza-dati">
            {tr("ambienti.matrice.senza_dati", { count: d.no_data!.length })}{" "}
            {d.no_data!.map((a, i) => (
              <span key={a.ref}>
                {i > 0 && ", "}
                <Link to="/e/$key" params={{ key: a.ref }} search={{ scheda: "produzione" }}>{a.title || a.ref}</Link>{" "}
                <EtichettaTerzeParti origin={a.origin} />
              </span>
            ))}
            .
          </p>
        )}
      </div>
    </>
  );
}
