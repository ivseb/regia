import { useFilteredPages } from "../../components/Pages";
// Scheda del software di terze parti nella pagina dell'applicazione (origine «third_party»: Frigate,
// Gitea… installati da un repository infrastrutturale). Tre domande, in quest'ordine:
// «Sono aggiornato?» (versione che gira e aggiornamenti in attesa di Renovate), «Cosa risolvo
// aggiornando?» (quante vulnerabilità hanno una correzione a monte) e «Cosa resta, e dove sta»
// (da guardare per prime, poi i gruppi: prodotto, sistema dell'immagine, librerie).
// Dice che cosa chiude un aggiornamento solo se la pipeline ha analizzato l'immagine proposta (impact).
// Dati: GET /devsecops/elements/{ref}/third-party (thirdparty.go). Nessun pulsante di correzione.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import {
  dsoApi,
  type TPGroup,
  type TPHighlight,
  type TPPackage,
  type TPService,
  type TPSplit,
  type TPUpdate,
  type ThirdPartySheet,
} from "../../devsecopsApi";
import { tr } from "../../i18n/core";
import { ErrorNote, Loading, SectionTitle, ago } from "../../ui";
import { SevBadge } from "../vulnerabilita/parti";
import { CercaAggiornamenti, ChiediProposta } from "../vulnerabilita/AzioniRenovate";
import { ImpattoAggiornamento } from "./ImpattoAggiornamento";
import { RiunisciProdotto } from "./RiunisciProdotto";
import { nomeAmbiente, serveEtichettaProduzione } from "../../ambienti";

const sum = (s: TPSplit) => s.critical + s.high + s.other;

/** «2 critiche, 5 alte»: le parti non nulle, dalla più grave. */
function perGravita(s: TPSplit): string {
  return [
    s.critical > 0 ? tr("applicazione.terzeparti.risolvo.critiche", { count: s.critical }) : "",
    s.high > 0 ? tr("applicazione.terzeparti.risolvo.alte", { count: s.high }) : "",
    s.other > 0 ? tr("applicazione.terzeparti.risolvo.altre", { count: s.other }) : "",
  ]
    .filter(Boolean)
    .join(", ");
}

function Kev() {
  return (
    <span
      className="border border-danger px-1 text-[11px] font-semibold whitespace-nowrap text-danger"
      title={tr("applicazione.terzeparti.resta.sfruttata_title")}
    >
      {tr("applicazione.terzeparti.resta.sfruttata")}
    </span>
  );
}

// ---------------------------------------------------------------------
// 1. Sono aggiornato?

/** «0.14.0 su 2 installazioni, 0.13.0 su 1 installazione»; vuoto se la versione è una sola. */
function versioniDiverse(services: TPService[]): string {
  const n = new Map<string, number>();
  for (const s of services) for (const r of s.running) n.set(r.version, (n.get(r.version) ?? 0) + 1);
  if (n.size < 2) return "";
  return [...n]
    .sort((a, b) => b[1] - a[1])
    .map(([version, count]) => tr("applicazione.prodotto.versione_su", { version, count }))
    .join(", ");
}

function Versioni({ services }: { services: TPService[] }) {
  const running = services.filter((s) => s.running.length > 0);
  if (running.length === 0) {
    return (
      <p className="m-0 text-muted">
        {services.length === 0
          ? tr("applicazione.terzeparti.aggiornato.nessun_deploy")
          : tr("applicazione.terzeparti.aggiornato.nessuna_versione")}
      </p>
    );
  }
  const diverse = services.length > 1 ? versioniDiverse(running) : "";
  return (
    <>
      {diverse && (
        <p className="m-0 max-w-2xl font-semibold text-flag" data-testid="terzeparti-versioni-diverse">
          {tr("applicazione.prodotto.versioni_diverse", { elenco: diverse })}
        </p>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {running.map((s) => (
          <li key={s.id} className="flex flex-col gap-0.5 border-b border-hair py-1.5">
            {services.length > 1 && (
              <span className="label text-muted">
                {tr("applicazione.terzeparti.aggiornato.servizio", { name: s.name })}
              </span>
            )}
            {s.running.map((r) => (
              <span key={r.environment} className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5">
                <span className={r.production ? "font-semibold" : "text-muted"}>
                  {nomeAmbiente(r.environment)}
                  {serveEtichettaProduzione(r.environment, r.production) && (
                    <span className="ml-1 font-mono text-[10px] text-muted">
                      {tr("applicazione.terzeparti.aggiornato.produzione")}
                    </span>
                  )}
                </span>
                <span className="font-mono font-semibold tabular [overflow-wrap:anywhere]">{r.version}</span>
                <span className="text-[12.5px] text-muted">
                  {tr("applicazione.terzeparti.aggiornato.da", { quando: ago(r.since) })}
                </span>
              </span>
            ))}
            <span className={`text-[12.5px] ${s.analyzed_at ? "text-muted" : "font-semibold text-flag"}`}>
              {s.analyzed_at
                ? tr("applicazione.terzeparti.aggiornato.analizzata", { quando: ago(s.analyzed_at) })
                : tr("applicazione.terzeparti.aggiornato.mai_analizzata")}
            </span>
          </li>
        ))}
      </ul>
    </>
  );
}

function Aggiornamento({ u, withService }: { u: TPUpdate; withService: boolean }) {
  return (
    <li className="flex flex-col gap-0.5 border-b border-hair py-1.5">
      <span className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5">
        <span className={`font-semibold ${u.state === "pending_approval" ? "text-flag" : ""}`}>
          {tr(`applicazione.terzeparti.aggiornato.stato_${u.state}`)}
        </span>
        {u.url ? (
          <a href={u.url} target="_blank" rel="noreferrer" className="[overflow-wrap:anywhere]">
            {u.title}
          </a>
        ) : (
          <span className="[overflow-wrap:anywhere]">{u.title}</span>
        )}
      </span>
      {u.packages.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0 text-[12.5px]">
          {u.packages.map((p) => (
            <li key={p.name} className="flex flex-wrap items-baseline gap-x-2">
              <span className="font-mono [overflow-wrap:anywhere]">{p.name}</span>
              {(p.from || p.to) && (
                <span className="font-mono text-muted tabular">
                  {p.from ?? "?"} → {p.to ?? "?"}
                </span>
              )}
            </li>
          ))}
        </ul>
      )}
      <span className="text-[12px] text-muted">
        {tr("applicazione.terzeparti.aggiornato.trovato", { quando: ago(u.opened_at) })}
        {withService && ` · ${tr("applicazione.terzeparti.aggiornato.servizio", { name: u.service })}`}
      </span>
      <ImpattoAggiornamento impact={u.impact} />
      <ChiediProposta aggiornamento={u} />
    </li>
  );
}

function Aggiornato({ d, refKey, title }: { d: ThirdPartySheet; refKey: string; title: string }) {
  const pager = useFilteredPages(d.updates, (u) => [u.service, u.title], 20, -1, refKey);
  return (
    <section className="flex flex-col gap-3" data-testid="terzeparti-aggiornato">
      <SectionTitle>{tr("applicazione.terzeparti.aggiornato.titolo")}</SectionTitle>
      <Versioni services={d.services} />
      {d.can_join && d.services.length > 0 && <RiunisciProdotto refKey={refKey} title={title} />}
      <div className="flex flex-col gap-1">
        <span className="label text-muted">{tr("applicazione.terzeparti.aggiornato.in_attesa")}</span>
        {pager.controls}
        {d.updates.length === 0 ? (
          <p className="m-0 text-muted">{tr("applicazione.terzeparti.aggiornato.nessuno")}</p>
        ) : (
          <ul className="m-0 flex list-none flex-col p-0">
            {pager.items.map((u) => (
              <Aggiornamento key={u.id} u={u} withService={d.services.length > 1} />
            ))}
          </ul>
        )}
        {d.services.map((s) => (
          <CercaAggiornamenti key={s.id} servizio={s.id} nome={d.services.length > 1 ? s.name : undefined} />
        ))}
      </div>
    </section>
  );
}

// ---------------------------------------------------------------------
// 2. Cosa risolvo aggiornando?

function Risolvo({ d }: { d: ThirdPartySheet }) {
  const con = sum(d.fix.with_fix);
  const senza = sum(d.fix.without_fix);
  const analizzata = d.services.some((s) => s.analyzed_at);
  let body;
  if (con + senza === 0) {
    body = (
      <p className="m-0 text-muted">
        {analizzata
          ? tr("applicazione.terzeparti.risolvo.nessuna")
          : tr("applicazione.terzeparti.risolvo.senza_analisi")}
      </p>
    );
  } else {
    body = (
      <div className="flex max-w-2xl flex-col gap-1.5">
        <p className="m-0">
          {tr("applicazione.terzeparti.risolvo.con_correzione", { count: con })}
          {con > 0 && <span className="text-muted"> ({perGravita(d.fix.with_fix)})</span>}
        </p>
        <p className="m-0">
          {tr("applicazione.terzeparti.risolvo.senza_correzione", { count: senza })}
          {senza > 0 && <span className="text-muted"> ({perGravita(d.fix.without_fix)})</span>}
        </p>
        {d.services.length > 1 && (
          <p className="m-0 text-[12.5px] text-muted">{tr("applicazione.prodotto.conta_per_servizio")}</p>
        )}
        {!d.updates.some((u) => u.impact) && (
          <p className="m-0 text-[12.5px] text-muted">{tr("applicazione.terzeparti.risolvo.nota")}</p>
        )}
      </div>
    );
  }
  return (
    <section className="flex flex-col gap-3" data-testid="terzeparti-risolvo">
      <SectionTitle>{tr("applicazione.terzeparti.risolvo.titolo")}</SectionTitle>
      {body}
    </section>
  );
}

// ---------------------------------------------------------------------
// 3. Cosa resta, e dove sta

function Prima({ h, withServices }: { h: TPHighlight; withServices: boolean }) {
  return (
    <li className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1">
      <Link
        to="/devsecops/vulnerabilita"
        search={{ vista: "cve", cve: h.cve }}
        className="font-mono font-semibold [overflow-wrap:anywhere]"
      >
        {h.cve}
      </Link>
      <SevBadge sev={h.severity} />
      {h.package && (
        <span className="font-mono text-muted [overflow-wrap:anywhere]">
          {h.package}
          {h.installed_version ? ` ${h.installed_version}` : ""}
        </span>
      )}
      <span className="text-muted">
        {h.fixed_in
          ? tr("applicazione.terzeparti.resta.corretta_in", { version: h.fixed_in })
          : tr("applicazione.terzeparti.resta.senza_correzione")}
      </span>
      {withServices && h.services.length > 0 && (
        <span className="text-[12.5px] text-muted [overflow-wrap:anywhere]">
          {tr("applicazione.prodotto.su", { elenco: h.services.join(", ") })}
        </span>
      )}
      {h.kev && <Kev />}
    </li>
  );
}

function titoloGruppo(g: TPGroup): string {
  if (g.key === "libraries" && g.subtype) {
    return tr("applicazione.terzeparti.resta.gruppo_libraries_tipo", {
      tipo: g.subtype === "other" ? tr("applicazione.terzeparti.resta.tipo_altro") : g.subtype,
    });
  }
  return tr(`applicazione.terzeparti.resta.gruppo_${g.key}`);
}

/** «96 critiche, 700 alte, 310 con correzione a monte». */
function sintesi(g: TPGroup): string {
  return [
    g.kev > 0 ? tr("applicazione.terzeparti.resta.sintesi_kev", { count: g.kev }) : "",
    g.critical > 0 ? tr("applicazione.terzeparti.resta.sintesi_critiche", { count: g.critical }) : "",
    g.high > 0 ? tr("applicazione.terzeparti.resta.sintesi_alte", { count: g.high }) : "",
    g.other > 0 ? tr("applicazione.terzeparti.resta.sintesi_altre", { count: g.other }) : "",
    g.with_fix > 0 ? tr("applicazione.terzeparti.resta.sintesi_correzione", { count: g.with_fix }) : "",
  ]
    .filter(Boolean)
    .join(", ");
}

function Pacchetto({ p }: { p: TPPackage }) {
  return (
    <li className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1">
      <span className="font-mono font-semibold [overflow-wrap:anywhere]">{p.name || "—"}</span>
      {p.installed_version && (
        <span className="font-mono text-muted tabular [overflow-wrap:anywhere]">{p.installed_version}</span>
      )}
      <span className="text-muted">
        {p.fixed_in
          ? tr("applicazione.terzeparti.resta.corretta_in", { version: p.fixed_in })
          : tr("applicazione.terzeparti.resta.senza_correzione")}
      </span>
      <span className="text-[12.5px] text-muted">
        {[
          p.critical > 0 ? tr("applicazione.terzeparti.resta.sintesi_critiche", { count: p.critical }) : "",
          p.high > 0 ? tr("applicazione.terzeparti.resta.sintesi_alte", { count: p.high }) : "",
          tr("applicazione.terzeparti.resta.pacchetto_conta", { count: p.count }),
        ]
          .filter(Boolean)
          .join(" · ")}
      </span>
      {p.kev > 0 && <Kev />}
    </li>
  );
}

function Pacchetti({ g }: { g: TPGroup }) {
  return (
    <div className="flex flex-col gap-1">
      <ul className="m-0 flex list-none flex-col p-0">
        {g.packages.map((p) => (
          <Pacchetto key={`${p.name}|${p.installed_version ?? ""}`} p={p} />
        ))}
      </ul>
      {g.more > 0 && (
        <span className="text-[12.5px] text-muted">
          {tr("applicazione.terzeparti.resta.altri_pacchetti", { count: g.more })}
        </span>
      )}
    </div>
  );
}

/** Il prodotto stesso resta aperto; il resto è chiuso, con una riga di sintesi. */
function Gruppo({ g }: { g: TPGroup }) {
  const title = titoloGruppo(g);
  return (
    <details
      open={g.key === "product" || g.key === "bundled"}
      className="text-[13px]"
      data-testid={`terzeparti-gruppo-${g.key}${g.subtype ? `-${g.subtype}` : ""}`}
    >
      <summary className="cursor-pointer">
        <span className="font-semibold">{title}</span>
        <span className="text-muted">: {sintesi(g)}</span>
      </summary>
      <div className="mt-2">
        <Pacchetti g={g} />
      </div>
    </details>
  );
}

function Resta({ d, title }: { d: ThirdPartySheet; title: string }) {
  const totale = d.totals.critical + d.totals.high + d.totals.medium + d.totals.low;
  return (
    <section className="flex flex-col gap-3" data-testid="terzeparti-resta">
      <SectionTitle>{tr("applicazione.terzeparti.resta.titolo")}</SectionTitle>
      {totale === 0 ? (
        <p className="m-0 text-muted">{tr("applicazione.terzeparti.resta.nessuna")}</p>
      ) : (
        <>
          {d.highlights.length > 0 && (
            <div className="flex flex-col gap-1">
              <span className="label text-muted">{tr("applicazione.terzeparti.resta.prime")}</span>
              <p className="m-0 text-[12.5px] text-muted">{tr("applicazione.terzeparti.resta.prime_spiega")}</p>
              <ul className="m-0 flex list-none flex-col p-0">
                {d.highlights.map((h) => (
                  <Prima key={h.id} h={h} withServices={d.services.length > 1} />
                ))}
              </ul>
            </div>
          )}
          <div className="flex flex-col gap-2">
            <span className="label text-muted">{tr("applicazione.terzeparti.resta.dove")}</span>
            {d.groups.map((g) => (
              <Gruppo key={`${g.key}|${g.subtype ?? ""}`} g={g} />
            ))}
          </div>
          <p className="m-0 text-[12.5px] text-muted">{tr("applicazione.terzeparti.resta.come_si_correggono")}</p>
          <Link to="/devsecops/vulnerabilita" search={{ q: title }} className="self-start text-[12.5px]">
            {tr("applicazione.terzeparti.resta.tutte")}
          </Link>
        </>
      )}
    </section>
  );
}

export function SchedaTerzeParti({ refKey, title }: { refKey: string; title: string }) {
  const sheet = useQuery({ queryKey: ["dso-third-party", refKey], queryFn: () => dsoApi.thirdParty(refKey) });
  if (sheet.isPending) return <Loading className="m-0 text-muted" />;
  if (!sheet.data) return <ErrorNote error={sheet.error} />;
  return (
    <section
      className="flex flex-col gap-6"
      data-testid="scheda-terzeparti"
      aria-label={tr("applicazione.terzeparti.titolo")}
    >
      <Aggiornato d={sheet.data} refKey={refKey} title={title} />
      <Risolvo d={sheet.data} />
      <Resta d={sheet.data} title={title} />
    </section>
  );
}
