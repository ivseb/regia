// Regole pure per capire cosa correggere e come (DevSecOps: flusso di correzione; pages/vulnerabilita/
// Rimedi.tsx e Avviso.tsx; internal/modules/devsecops/remedies.go). Niente import: le prove
// (web/test/vulnRimedi.test.ts) le usano così come sono.

/** Il minimo che serve di una vulnerabilità per scrivere l'avviso: descrizione e indirizzo. */
export type ConAvviso = { description?: string | null; url?: string | null };

/**
 * L'avviso di una CVE letto dalle sue vulnerabilità (una per applicazione e pacchetto): la prima
 * descrizione che c'è e gli indirizzi distinti degli avvisi, al massimo `max`. Solo indirizzi
 * http(s): un altro schema non è mai un collegamento.
 */
export function avvisoDellaCVE(items: ConAvviso[] | null | undefined, max = 3): { description: string; urls: string[] } {
  let description = "";
  const urls: string[] = [];
  for (const it of items ?? []) {
    const d = (it.description ?? "").trim();
    if (!description && d) description = d;
    const u = (it.url ?? "").trim();
    if (/^https?:\/\//i.test(u) && !urls.includes(u) && urls.length < max) urls.push(u);
  }
  return { description, urls };
}

/** Il minimo di un rimedio per riassumere e raggruppare l'elenco. */
export type RimedioBreve = {
  kind: "image" | "library" | "no_fix";
  findings: number;
  application_key?: string | null;
  application?: string | null;
  service: string;
};

/**
 * Il riassunto dell'elenco: quanti interventi servono, quante vulnerabilità chiudono, e quante
 * restano da decidere perché nessuna versione le corregge.
 */
export function riepilogoRimedi(items: RimedioBreve[] | null | undefined): { interventi: number; chiuse: number; daDecidere: number; vulnDaDecidere: number } {
  let interventi = 0, chiuse = 0, daDecidere = 0, vulnDaDecidere = 0;
  for (const r of items ?? []) {
    if (r.kind === "no_fix") {
      daDecidere++;
      vulnDaDecidere += r.findings;
    } else {
      interventi++;
      chiuse += r.findings;
    }
  }
  return { interventi, chiuse, daDecidere, vulnDaDecidere };
}

/**
 * I rimedi raggruppati per applicazione (quelli senza applicazione per servizio), nell'ordine in cui
 * compaiono: ogni gruppo tiene l'ordine di gravità dato dal server.
 */
export function perApplicazione<T extends RimedioBreve>(items: T[] | null | undefined): { key: string; nome: string; items: T[] }[] {
  const out: { key: string; nome: string; items: T[] }[] = [];
  for (const r of items ?? []) {
    const key = r.application_key ? `app:${r.application_key}` : `svc:${r.service}`;
    let g = out.find((x) => x.key === key);
    if (!g) {
      g = { key, nome: r.application ?? r.service, items: [] };
      out.push(g);
    }
    g.items.push(r);
  }
  return out;
}
