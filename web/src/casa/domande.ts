// «Cosa vuoi fare?» in cima a Configurazione: le domande frequenti di chi configura senza essere
// tecnico (responsabili di sicurezza, architetture, PMO, legale), ognuna con il link all'azione.
// Come le voci dell'indice (indice.ts): si vede solo se la persona ha il permesso di farla e se
// il modulo della pagina è acceso. Una domanda per compito (quinta ondata): dove c'è un'azione
// pronta (poche domande, anteprima, conferma) è lei la strada principale, e l'aiuto dice dove si fa
// la versione completa.
import type { Me } from "../api";
import { tr, type Key } from "../i18n/core";
import { pathVisible } from "../modules";
import { hasAnyPerm, norm } from "./indice";
import { managesAny, type ConfigArea } from "../responsabiliModel";

type Def = {
  id: string;
  /** La domanda, detta come la direbbe chi la fa. */
  text: Key;
  /** Una riga che spiega dove si fa, quando il link da solo non basta. */
  hint?: Key;
  /** Parole con cui la si cerca (K16: «ferie», «sostituto»…), oltre a quelle del testo. */
  keys?: Key;
  to: string;
  search?: Record<string, string>;
  /** Ancora nella pagina di arrivo (per esempio un gruppo dell'indice). */
  hash?: string;
  /** Basta uno: sono i permessi per FARE la cosa, non solo per vedere la pagina. */
  perms: string[];
  /** Oppure chi è responsabile (anche di un solo oggetto) di una di queste aree di configurazione. */
  areas?: ConfigArea[];
};

const DEFS: Def[] = [
  // La richiesta si riprende dalla sua pagina (pannello del percorso): qui si arriva all'elenco.
  {
    id: "riprendi",
    text: "casa.cosaFare.q.riprendi",
    hint: "casa.cosaFare.q.riprendi.h",
    to: "/richieste",
    perms: ["element.write"],
  },
  // Stessi permessi della voce «Coinvolgi un team» dell'indice.
  {
    id: "coinvolgi",
    text: "casa.cosaFare.q.coinvolgi",
    to: "/configurazione/coinvolgi",
    perms: ["tenant.admin", "process.admin"],
  },
  // Due cose diverse con la stessa parola: le fasi del piano di un progetto e i passaggi di stato di un tipo di elemento.
  {
    id: "fasiPiano",
    text: "casa.cosaFare.q.fasiPiano",
    hint: "casa.cosaFare.q.fasiPiano.h",
    to: "/configurazione/modelli-di-piano",
    perms: ["tenant.admin"],
  },
  {
    id: "passaggio",
    text: "casa.cosaFare.q.passaggio",
    hint: "casa.cosaFare.q.passaggio.h",
    to: "/processi",
    perms: ["process.admin"],
  },
  // «Chi approva»: la pagina unica degli iter (richieste, progetti, budget, trasferimenti, eccezioni).
  {
    id: "approva",
    text: "casa.cosaFare.q.approva",
    hint: "usabilita.c5.cosaFare.approva.h",
    to: "/configurazione/chi-approva",
    perms: ["process.admin", "tenant.admin", "finance.write", "risk.admin", "devsecops.admin", "requirements.admin"],
    areas: ["approvals"],
  },
  { id: "comitato", text: "casa.cosaFare.q.comitato", to: "/governance", perms: ["portfolio.admin"] },
  {
    id: "calendario",
    text: "casa.cosaFare.q.calendario",
    hint: "casa.cosaFare.q.calendario.h",
    to: "/configurazione/calendari",
    perms: ["tenant.admin", "finance.write"],
  },
  { id: "persona", text: "casa.cosaFare.q.persona", to: "/configurazione/persone", perms: ["tenant.admin"] },
  {
    id: "sostituisci",
    text: "casa.cosaFare.q.sostituisci",
    hint: "casa.cosaFare.q.sostituisci.h",
    keys: "casa.cosaFare.q.sostituisci.k",
    to: "/configurazione/persone",
    perms: ["tenant.admin"],
  },
  {
    id: "avvisi",
    text: "casa.cosaFare.q.avvisi",
    hint: "casa.cosaFare.q.avvisi.h",
    to: "/processi",
    perms: ["process.admin"],
  },
  {
    id: "avvisiOrg",
    text: "casa.cosaFare.q.avvisiOrg",
    hint: "casa.cosaFare.q.avvisiOrg.h",
    to: "/configurazione/avvisi",
    perms: ["process.admin"],
    areas: ["processes"],
  },
  {
    id: "rilascio",
    text: "casa.cosaFare.q.rilascio",
    to: "/configurazione/gate",
    perms: ["devsecops.admin", "tenant.admin"],
  },
  {
    id: "prepara",
    text: "prepara.cosaFare",
    hint: "prepara.cosaFare.h",
    to: "/devsecops/vulnerabilita/prepara",
    perms: ["devsecops.admin", "tenant.admin"],
  },
  // Azioni pronte (docs/sviluppo/azioni-pronte.md): poche domande, anteprima in frasi, conferma.
  {
    id: "azDomanda",
    text: "casa.cosaFare.q.azDomanda",
    hint: "usabilita.c5.cosaFare.azDomanda.h",
    to: "/configurazione/azioni/domanda",
    perms: ["process.admin", "tenant.admin"],
    areas: ["reviews"],
  },
  {
    id: "azCampo",
    text: "casa.cosaFare.q.azCampo",
    hint: "usabilita.c5.cosaFare.azCampo.h",
    to: "/configurazione/azioni/campo",
    perms: ["process.admin", "tenant.admin", "fields.admin"],
    areas: ["processes"],
  },
  {
    id: "azIndietro",
    text: "casa.cosaFare.q.azIndietro",
    to: "/configurazione/azioni/indietro",
    perms: ["process.admin", "tenant.admin"],
    areas: ["processes"],
  },
  {
    id: "azSla",
    text: "casa.cosaFare.q.azSla",
    to: "/configurazione/azioni/sla",
    perms: ["devsecops.admin", "tenant.admin"],
    areas: ["devsecops"],
  },
  {
    id: "azNorma",
    text: "casa.cosaFare.q.azNorma",
    hint: "usabilita.c5.cosaFare.azNorma.h",
    to: "/configurazione/azioni/norma",
    perms: ["grc.admin", "tenant.admin"],
  },
  {
    id: "sistema",
    text: "casa.cosaFare.q.sistema",
    to: "/configurazione",
    hash: "obiettivo-integrations",
    perms: ["tenant.admin"],
  },
  // Per oggetto: la pagina «Progetto» riunisce fasi, cancelli, chi approva, documenti, valutazioni, organi, status report.
  {
    id: "progetto",
    text: "config.progetto.domanda",
    hint: "config.progetto.domanda.h",
    to: "/configurazione/progetto",
    perms: ["element.read"],
  },
];

export type Domanda = {
  id: string;
  text: string;
  hint?: string;
  keywords?: string;
  to: string;
  search?: Record<string, string>;
  hash?: string;
};

/** Le domande che la persona può portare a termine, nella lingua corrente. */
export function cosaFare(me: Me | undefined | null): Domanda[] {
  return DEFS.filter(
    (d) => (hasAnyPerm(me, d.perms) || (d.areas ?? []).some((a) => managesAny(me, a))) && pathVisible(me, d.to),
  ).map((d) => ({
    id: d.id,
    text: tr(d.text),
    hint: d.hint ? tr(d.hint) : undefined,
    keywords: d.keys ? tr(d.keys) : undefined,
    to: d.to,
    search: d.search,
    hash: d.hash,
  }));
}

/** Le domande che corrispondono a tutte le parole cercate (accenti e maiuscole ignorati): chi cerca «ferie» trova
 * «Sostituire chi è assente o se ne va», non solo la pagina delle persone. */
export function cercaDomande(domande: Domanda[], query: string): Domanda[] {
  const words = norm(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) return [];
  return domande.filter((d) => {
    const hay = norm(`${d.text} ${d.hint ?? ""} ${d.keywords ?? ""}`);
    return words.every((w) => hay.includes(w));
  });
}
