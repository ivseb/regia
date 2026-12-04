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

/** Il minimo di una vulnerabilità per accorpare la stessa CVE ripetuta su più pacchetti. */
export type ConCVE = { id: string; cve: string; service_id: string | null; stage: string; package: string | null };

/**
 * Accorpa nell'elenco le righe che sono la stessa CVE sullo stesso servizio e nello stesso stadio
 * ma su pacchetti diversi (busybox, busybox-binsh, ssl_client…): una riga sola, con gli altri pacchetti
 * sotto. Senza servizio non si accorpa nulla. L'ordine è quello di arrivo.
 */
export function accorpaStessaCVE<T extends ConCVE>(items: T[] | null | undefined): { principale: T; altri: T[] }[] {
  const out: { principale: T; altri: T[] }[] = [];
  const at = new Map<string, number>();
  for (const it of items ?? []) {
    if (!it.service_id) {
      out.push({ principale: it, altri: [] });
      continue;
    }
    const key = `${it.cve}|${it.service_id}|${it.stage}`;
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
export function altroveRaggruppato<T extends { application?: string | null; service?: string | null; package: string | null }>(others: T[] | null | undefined): { nome: string; packages: string[] }[] {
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

/** Il minimo di un rimedio per cercare gli altri che toccano lo stesso pacchetto. */
export type RimedioPacchetto = { id: string; kind: "image" | "library" | "no_fix"; package: string; current: string; service: string; service_id: string; findings: number };

/**
 * I servizi, oltre a questo, dove gira lo stesso pacchetto con vulnerabilità da correggere: anche lì,
 * dopo l'aggiornamento, va ritestato. Solo ciò che si vede nell'elenco: se un servizio ha il
 * pacchetto senza vulnerabilità, Regia non lo sa da qui.
 */
export function altriServiziConPacchetto(items: RimedioPacchetto[] | null | undefined, r: RimedioPacchetto): string[] {
  const out: string[] = [];
  for (const x of items ?? []) {
    if (x.id !== r.id && x.kind !== "image" && x.package === r.package && x.service_id !== r.service_id && !out.includes(x.service)) out.push(x.service);
  }
  return out;
}

/**
 * Le vulnerabilità dello stesso pacchetto, nello stesso servizio e alla stessa versione, che nessuna
 * versione corregge: l'aggiornamento non le chiude e vanno decise a parte.
 */
export function restanoSenzaCorrezione(items: RimedioPacchetto[] | null | undefined, r: RimedioPacchetto): number {
  let n = 0;
  for (const x of items ?? []) {
    if (x.kind === "no_fix" && x.service_id === r.service_id && x.package === r.package && x.current === r.current) n += x.findings;
  }
  return n;
}

/**
 * Cosa dice lo SBOM dell'ambito di un pacchetto, se lo dice: solo «development» ed «excluded»
 * dicono che non finisce nel prodotto, «optional» che potrebbe non servire. Mai una deduzione
 * dal nome del pacchetto: se lo SBOM non lo dice, non c'è nulla da scrivere.
 */
export function ambitoDelPacchetto(scope: string | null | undefined): "development" | "excluded" | "optional" | null {
  return scope === "development" || scope === "excluded" || scope === "optional" ? scope : null;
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
