// Viste per ambiente di DevSecOps: «Cosa porta la promozione» nella scheda dell'applicazione.
// Per ogni servizio, tra un ambiente e il successivo del percorso con versioni diverse: quali CVE la
// promozione toglie, quali porta e quali componenti cambiano (GET /devsecops/promotion). In testa a
// ogni passaggio un esito a parole: rosso se porta critiche o vulnerabilità usate in attacchi nel mondo, verde
// se toglie senza portare. Il dettaglio sta in un <details>, a elenchi che vanno a capo sul telefono.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { envApi, type PromoComponent, type PromoCVE, type Promotion } from "../../environments";
import { tr } from "../../i18n/core";
import { ErrorNote, Loading, SectionTitle } from "../../ui";
import { SevBadge } from "../vulnerabilities/parts";

/** Il limite di voci per elenco del server: se un elenco lo raggiunge, ce ne sono probabilmente altre. */
const LIMITE = 60;
const SEV_ORDER = ["critical", "high", "medium", "low"] as const;

function bySeverity(list: PromoCVE[]): PromoCVE[] {
  const rank = (s: string) => {
    const i = SEV_ORDER.indexOf(s as (typeof SEV_ORDER)[number]);
    return i < 0 ? SEV_ORDER.length : i;
  };
  return [...list].sort(
    (a, b) => rank(a.severity) - rank(b.severity) || Number(b.kev) - Number(a.kev) || a.cve.localeCompare(b.cve),
  );
}

/** «2 critiche, 1 alta»: i conteggi per gravità, dalla più grave. */
function perGravita(list: PromoCVE[]): string {
  const n = (s: string) => list.filter((c) => c.severity === s).length;
  const parts = [
    n("critical") > 0 ? tr("environments.promozione.sev_critical", { count: n("critical") }) : "",
    n("high") > 0 ? tr("environments.promozione.sev_high", { count: n("high") }) : "",
    n("medium") > 0 ? tr("environments.promozione.sev_medium", { count: n("medium") }) : "",
    n("low") > 0 ? tr("environments.promozione.sev_low", { count: n("low") }) : "",
  ];
  const altre = list.filter((c) => !(SEV_ORDER as readonly string[]).includes(c.severity)).length;
  if (altre > 0) parts.push(tr("environments.promozione.sev_altre", { count: altre }));
  return parts.filter(Boolean).join(", ");
}

/** L'esito a parole, con il suo colore. */
function Esito({ p }: { p: Promotion }) {
  if (!p.analyzed)
    return (
      <span className="font-semibold text-flag" data-testid="promo-esito">
        {tr("environments.promozione.non_si_puo_dire")}
      </span>
    );
  const critiche = p.introduced.filter((c) => c.severity === "critical").length;
  const kev = p.introduced.some((c) => c.kev);
  let testo: string;
  let cls = "font-semibold";
  if (critiche > 0) {
    testo = tr("environments.promozione.esito_critiche", { count: critiche });
    cls += " text-danger";
  } else if (kev) {
    testo = tr("environments.promozione.esito_kev");
    cls += " text-danger";
  } else if (p.introduced.length === 0 && p.fixed.length > 0) {
    testo = tr("environments.promozione.esito_meglio");
    cls += " text-ok";
  } else if (p.introduced.length > 0 && p.fixed.length > 0) {
    testo = tr("environments.promozione.esito_misto");
  } else if (p.introduced.length > 0) {
    testo = tr("environments.promozione.esito_porta");
  } else {
    testo = tr("environments.promozione.esito_uguale");
    cls = "text-muted";
  }
  return (
    <span className={cls} data-testid="promo-esito">
      {testo}
    </span>
  );
}

/** I numeri: «toglie 2 critiche · porta 1 alta (1 usata in attacchi nel mondo) · 12 componenti cambiano». */
function Numeri({ p }: { p: Promotion }) {
  const parts: { key: string; text: string; cls?: string }[] = [];
  if (p.analyzed) {
    if (p.fixed.length > 0)
      parts.push({ key: "toglie", text: tr("environments.promozione.toglie", { elenco: perGravita(p.fixed) }) });
    if (p.introduced.length > 0) {
      const kev = p.introduced.filter((c) => c.kev).length;
      const extra = kev > 0 ? ` (${tr("environments.promozione.di_cui_kev", { count: kev })})` : "";
      parts.push({
        key: "porta",
        text: tr("environments.promozione.porta", { elenco: perGravita(p.introduced) }) + extra,
      });
    }
  }
  if (p.sbom) {
    parts.push({
      key: "comp",
      text: tr("environments.promozione.componenti", { count: p.added.length + p.removed.length + p.changed.length }),
    });
  } else {
    parts.push({ key: "comp", text: tr("environments.promozione.senza_sbom"), cls: "text-muted" });
  }
  return (
    <span className="flex flex-wrap gap-x-3 gap-y-0.5 text-[12.5px]">
      {parts.map((x) => (
        <span key={x.key} className={x.cls}>
          {x.text}
        </span>
      ))}
    </span>
  );
}

function ElencoCVE({ title, list }: { title: string; list: PromoCVE[] }) {
  if (list.length === 0) return null;
  return (
    <div className="flex flex-col gap-1">
      <span className="label text-muted">{title}</span>
      <ul className="m-0 flex list-none flex-col p-0">
        {bySeverity(list).map((c) => (
          <li
            key={`${c.cve}-${c.package}`}
            className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1"
          >
            <Link
              to="/devsecops/vulnerabilities"
              search={{ vista: "cve", cve: c.cve }}
              className="font-mono font-semibold [overflow-wrap:anywhere]"
            >
              {c.cve}
            </Link>
            <SevBadge sev={c.severity} />
            {c.package && <span className="font-mono text-muted [overflow-wrap:anywhere]">{c.package}</span>}
            {c.fixed_in && (
              <span className="text-muted">{tr("environments.promozione.corretta_in", { version: c.fixed_in })}</span>
            )}
            {c.kev && (
              <span
                className="border border-danger px-1 text-[11px] font-semibold whitespace-nowrap text-danger"
                title={tr("environments.promozione.kev_title")}
              >
                {tr("environments.promozione.kev")}
              </span>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

function ElencoComponenti({ title, list }: { title: string; list: PromoComponent[] }) {
  if (list.length === 0) return null;
  return (
    <div className="flex flex-col gap-1">
      <span className="label text-muted">{title}</span>
      <ul className="m-0 flex list-none flex-col p-0">
        {list.map((c) => (
          <li key={c.name} className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-1">
            <span className="font-mono [overflow-wrap:anywhere]">{c.name}</span>
            <span className="font-mono text-muted tabular [overflow-wrap:anywhere]">
              {c.from ? `${c.from} → ${c.version}` : c.version}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

function Dettaglio({ p }: { p: Promotion }) {
  const cve = p.analyzed && (p.fixed.length > 0 || p.introduced.length > 0);
  const comp = p.sbom && (p.added.length > 0 || p.removed.length > 0 || p.changed.length > 0);
  if (!cve && !comp) return null;
  const tronco = [p.fixed, p.introduced, p.added, p.removed, p.changed].some((l) => l.length >= LIMITE);
  return (
    <details className="text-[12.5px]">
      <summary className="cursor-pointer text-muted">{tr("environments.promozione.dettaglio")}</summary>
      <div className="mt-2 flex flex-col gap-3">
        {cve && (
          <>
            <ElencoCVE title={tr("environments.promozione.cve_portate")} list={p.introduced} />
            <ElencoCVE title={tr("environments.promozione.cve_tolte")} list={p.fixed} />
          </>
        )}
        {comp && (
          <>
            <ElencoComponenti title={tr("environments.promozione.cambiati")} list={p.changed} />
            <ElencoComponenti title={tr("environments.promozione.aggiunti")} list={p.added} />
            <ElencoComponenti title={tr("environments.promozione.tolti")} list={p.removed} />
          </>
        )}
        {tronco && <p className="m-0 text-muted">{tr("environments.promozione.troncato", { n: LIMITE })}</p>}
      </div>
    </details>
  );
}

function Passaggio({ p }: { p: Promotion }) {
  return (
    <li
      className="flex min-w-0 flex-col gap-1 border-b border-hair py-2.5"
      data-testid={`promozione-${p.service}-${p.from.name}-${p.to.name}`}
    >
      <span className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
        <span className="font-medium">{p.service}</span>
        <span className="text-muted" aria-hidden="true">
          ·
        </span>
        <span className="whitespace-nowrap">
          {p.from.name} → <span className={p.to.production ? "font-semibold" : undefined}>{p.to.name}</span>
        </span>
        <span className="text-muted" aria-hidden="true">
          ·
        </span>
        <span className="text-[12.5px] tabular [overflow-wrap:anywhere]">
          {p.to_version
            ? tr("environments.promozione.sostituisce", { nuova: p.from_version, vecchia: p.to_version })
            : tr("environments.promozione.prima_volta", { nuova: p.from_version })}
        </span>
      </span>
      <Esito p={p} />
      <Numeri p={p} />
      <Dettaglio p={p} />
    </li>
  );
}

/**
 * «Cosa porta la promozione» nella scheda di un'applicazione: un passaggio per servizio e coppia di
 * ambienti consecutivi con versioni diverse. Non mostra nulla se non ci sono passaggi.
 */
export function CosaPortaLaPromozione({ application }: { application: string }) {
  const q = useQuery({
    queryKey: ["devsecops", "promotion", application],
    queryFn: () => envApi.promotion(application),
  });
  if (q.isPending) return <Loading className="m-0 text-muted" rows={2} />;
  if (!q.data) return <ErrorNote error={q.error} />;
  if (q.data.items.length === 0) return null;
  return (
    <section
      className="flex min-w-0 flex-col gap-1"
      aria-label={tr("environments.promozione.titolo")}
      data-testid="cosa-porta-la-promozione"
    >
      <SectionTitle aside={<span className="text-[12px] text-muted">{tr("environments.promozione.aside")}</span>}>
        {tr("environments.promozione.titolo")}
      </SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {q.data.items.map((p) => (
          <Passaggio key={`${p.service_id}-${p.from.name}-${p.to.name}`} p={p} />
        ))}
      </ul>
    </section>
  );
}
