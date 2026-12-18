import { DependencyPath as PercorsoOperativo } from "./Presidio";
// Il percorso di un'applicazione (/devsecops/applicazioni/$key): in cima che cosa gira in ogni ambiente e a che punto è
// ogni ramo, con la sicurezza di oggi (InstallationsStatus.tsx); poi ciò che c'è da fare sulle vulnerabilità e, chiuse, le
// tappe dal ramo alla produzione di ogni componente, con i nomi della sua pipeline (internal/modules/devsecops/journey.go). Si apre dal nome dell'applicazione in tutti i pannelli.
import { useMe } from "../../shell";
import { reads } from "../../reads";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import { pannelliApi, type DependencyPath, type Tappa } from "../../panelsApi";
import { ErrorNote, Loading } from "../../ui";
import { Cella } from "./Environments";
import { FaiIntervento, dettaglioIntervento, titoloIntervento } from "./Interventions";
import { Mono, Pannello, Sezione, giorno, quando } from "./parts";
import { StatoApplicazione } from "./InstallationsStatus";
import { Differenza, EsitoPipeline, nomeProvider } from "./Development";
import { nomeAmbiente, serveEtichettaProduzione } from "../../environments";

const TIPO: Record<Tappa["kind"], () => string> = {
  branch: () => tr("pannelli.per.ramo"),
  environment: () => tr("pannelli.per.ambiente"),
  approval: () => tr("pannelli.per.approvazione"),
  release: () => tr("pannelli.per.versione"),
};

function UnaTappa({ t }: { t: Tappa }) {
  return (
    <li className="tappa" data-tono={t.tone} data-testid={`tappa-${t.name}`}>
      <span className="text-[13px] text-muted">
        {t.production && !(t.kind === "environment" && !serveEtichettaProduzione(t.name, true))
          ? tr("pannelli.amb.produzione")
          : TIPO[t.kind]()}
      </span>
      <h3 className={t.kind === "branch" ? "font-mono" : ""}>
        {t.kind === "environment" ? nomeAmbiente(t.name) : t.name}
      </h3>
      {t.kind === "branch" ? (
        t.branch ? (
          <>
            <span>
              <EsitoPipeline p={t.branch.pipeline} />
            </span>
            <span className="text-[13.5px]">
              <Differenza v={t.branch.vulns} />
            </span>
            <span className="text-[13px] text-muted">
              {tr("pannelli.per.ultimo_lavoro", { quando: quando(t.branch.last_at) })}
            </span>
          </>
        ) : (
          <span className="text-muted">{tr("pannelli.per.nessun_segnale")}</span>
        )
      ) : t.kind === "environment" ? (
        t.cell ? (
          <Cella c={t.cell} />
        ) : (
          <span className="text-muted">{tr("pannelli.amb.non_gira")}</span>
        )
      ) : (
        <>
          {t.version && <Mono>{t.version}</Mono>}
          <span className={t.waiting ? "font-semibold text-flag" : "text-muted"}>
            {t.waiting
              ? t.at
                ? tr("pannelli.per.in_attesa_dal", { day: giorno(t.at) })
                : tr("pannelli.per.in_attesa")
              : t.at
                ? giorno(t.at)
                : tr("pannelli.per.niente_in_attesa")}
          </span>
        </>
      )}
    </li>
  );
}

function Componente({ p, solo }: { p: DependencyPath; solo: boolean }) {
  const chi = [
    p.team ? tr("pannelli.per.responsabile", { name: p.team }) : "",
    p.supplier ?? "",
    p.origin === "third_party" ? tr("ambienti.origine.third_party_etichetta") : "",
    p.provider ? nomeProvider(p.provider) : "",
  ]
    .filter(Boolean)
    .join(", ");
  return (
    <Sezione
      title={solo ? tr("pannelli.per.il_suo") : p.service}
      note={
        <>
          {chi}
          {p.repository && (
            <>
              {chi && ", "}
              <Mono>{p.repository}</Mono>
            </>
          )}
        </>
      }
      testid={`percorso-${p.service}`}
    >
      {p.stages.length === 0 ? (
        <p className="mt-4 mb-0 text-muted">
          {tr("pannelli.per.vuoto")} <Link to="/configurazione/collegamenti">{tr("pannelli.come_si_collega")}</Link>
        </p>
      ) : (
        <ol className="percorso m-0 mt-5 list-none p-0">
          {p.stages.map((t, i) => (
            <UnaTappa key={`${t.kind}${t.name}${i}`} t={t} />
          ))}
        </ol>
      )}
    </Sezione>
  );
}

export function PercorsoApplicazionePage({ application }: { application: string }) {
  const q = useQuery({
    queryKey: ["pannelli", "percorso", application],
    queryFn: () => pannelliApi.percorsi(application),
  });
  // Gli interventi sono le vulnerabilità viste per rimedio: li chiede solo chi le legge (lettura per modulo).
  const canVuln = reads(useMe().data?.active_tenant?.permissions ?? [], "vuln.read");
  const v = useQuery({
    queryKey: ["pannelli", "interventi", "app", application],
    queryFn: () => pannelliApi.interventi({ application }),
    enabled: canVuln,
  });
  const items = q.data?.items ?? [];
  const interventi = (v.data?.items ?? []).filter((i) => i.state !== "nofix");
  const titolo = items.find((i) => i.application)?.application ?? application;
  return (
    <Pannello
      title={titolo}
      testid="percorso-applicazione"
      actions={
        <Link to="/e/$key" params={{ key: application }} search={{ scheda: "produzione" }} className="btn no-underline">
          {tr("pannelli.per.scheda")}
        </Link>
      }
    >
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={6} />}
      {q.data && items.length === 0 && (
        <p className="m-0 max-w-[70ch] text-muted">
          {tr("pannelli.per.vuoto")} <Link to="/configurazione/collegamenti">{tr("pannelli.come_si_collega")}</Link>
        </p>
      )}
      {q.data && items.length > 0 && <StatoApplicazione application={application} />}
      {q.data && <PercorsoOperativo application={application} canVuln={canVuln} />}
      {interventi.length > 0 && (
        <Sezione title={tr("pannelli.vulnerabilita")}>
          <ul className="m-0 list-none p-0">
            {interventi.map((i) => (
              <li
                key={i.id}
                className="grid grid-cols-1 items-center gap-x-6 gap-y-1.5 border-b border-hair py-3 md:grid-cols-[minmax(0,1.3fr)_minmax(0,2fr)_190px]"
              >
                <span className="min-w-0">
                  <b className="[overflow-wrap:anywhere]">{titoloIntervento(i)}</b>
                  {items.length > 1 && <span className="block text-[13px] text-muted">{i.service}</span>}
                </span>
                <span className="min-w-0">
                  {tr(i.state === "decided" ? "pannelli.per.decise" : "pannelli.per.chiude", { count: i.count })}{" "}
                  <span className="text-muted">{dettaglioIntervento(i)}</span>
                </span>
                <span className="md:text-right">
                  <FaiIntervento i={i} />
                </span>
              </li>
            ))}
          </ul>
        </Sezione>
      )}
      {items.length > 0 && (
        <details data-testid="tappe">
          <summary className="cursor-pointer font-semibold text-accent">{tr("pannelli.per.tappe")}</summary>
          <div className="mt-6 flex flex-col gap-10">
            {items.map((p) => (
              <Componente key={p.service_id} p={p} solo={items.length === 1} />
            ))}
          </div>
        </details>
      )}
    </Pannello>
  );
}
