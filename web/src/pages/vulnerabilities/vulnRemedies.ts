// Regole pure per capire cosa correggere e come (pages/vulnerabilities/Vulnerabilities.tsx, pages/vulnerabilities/Advisory.tsx
// e Percorso.tsx). Niente import: le prove
// (web/test/vuln-remedies.test.ts) le usano così come sono.

/** Il minimo che serve di una vulnerabilità per scrivere l'avviso: descrizione e indirizzo. */
export type WithAlert = { description?: string | null; url?: string | null };

/**
 * L'avviso di una CVE letto dalle sue vulnerabilità (una per applicazione e pacchetto): la prima
 * descrizione che c'è e gli indirizzi distinti degli avvisi, al massimo `max`. Solo indirizzi
 * http(s): un altro schema non è mai un collegamento.
 */
export function cveNotice(items: WithAlert[] | null | undefined, max = 3): { description: string; urls: string[] } {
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

/** Il minimo di una vulnerabilità per accorpare la stessa CVE ripetuta su più pacchetti. */
export type ConCVE = { id: string; cve: string; service_id: string | null; stage: string; package: string | null } & {
  /** Più rilievi della stessa regola nel codice sono lavori diversi; lo stesso problema in due immagini anche. */
  category?: string;
  base_image?: string;
};

/**
 * Accorpa nell'elenco le righe che sono la stessa CVE sullo stesso servizio e nello stesso stadio
 * ma su pacchetti diversi (busybox, busybox-binsh, ssl_client…): una riga sola, con gli altri pacchetti
 * sotto. Senza servizio non si accorpa nulla. L'ordine è quello di arrivo.
 */
export function mergeSameCVE<T extends ConCVE>(items: T[] | null | undefined): { principale: T; altri: T[] }[] {
  const out: { principale: T; altri: T[] }[] = [];
  const at = new Map<string, number>();
  for (const it of items ?? []) {
    if (!it.service_id || (it.category && it.category !== "vulnerability")) {
      out.push({ principale: it, altri: [] });
      continue;
    }
    const key = `${it.cve}|${it.service_id}|${it.stage}|${it.base_image ?? ""}`;
    const i = at.get(key);
    if (i === undefined) {
      at.set(key, out.length);
      out.push({ principale: it, altri: [] });
    } else {
      out[i].altri.push(it);
    }
  }
  return out;
}

/** Nel dettaglio, «la stessa vulnerabilità altrove»: una riga per applicazione (o servizio) con i suoi pacchetti. */
export function elsewhereGrouped<
  T extends { application?: string | null; service?: string | null; package: string | null },
>(others: T[] | null | undefined): { nome: string; packages: string[] }[] {
  const out: { nome: string; packages: string[] }[] = [];
  for (const o of others ?? []) {
    const nome = o.application ?? o.service ?? "—";
    let g = out.find((x) => x.nome === nome);
    if (!g) {
      g = { nome, packages: [] };
      out.push(g);
    }
    if (o.package && !g.packages.includes(o.package)) g.packages.push(o.package);
  }
  return out;
}

/**
 * Cosa dice lo SBOM dell'ambito di un pacchetto, se lo dice: solo «development» ed «excluded»
 * dicono che non finisce nel prodotto, «optional» che potrebbe non servire. Mai una deduzione
 * dal nome del pacchetto: se lo SBOM non lo dice, non c'è nulla da scrivere.
 */
export function packageScope(scope: string | null | undefined): "development" | "excluded" | "optional" | null {
  return scope === "development" || scope === "excluded" || scope === "optional" ? scope : null;
}
