// «Cosa vuoi fare?» in cima a Configurazione: le domande frequenti di chi configura senza essere
// tecnico (responsabili di sicurezza, architetture, PMO, legale), ognuna con il link all'azione.
// Come le voci dell'indice (configIndex.ts): si vede solo se la persona ha il permesso di farla e se
// il modulo della pagina è acceso. Una domanda per compito: dove c'è un'azione
// pronta (poche domande, anteprima, conferma) è lei la strada principale, e l'aiuto dice dove si fa
// la versione completa.
import type { Me } from "../api";
import { tr, type Key } from "../i18n/core";
import { anyModuleOn, pathVisible, type ModuleKey } from "../modules";
import { GOVERNED_MODULES, INVOLVE_PERMS, hasAnyPerm, norm } from "./configIndex";
import { managesAny, type ConfigArea } from "../pages/configuration/ownersModel";

type Def = {
  id: string;
  /** La domanda, detta come la direbbe chi la fa. */
  text: Key;
  /** Una riga che spiega dove si fa, quando il link da solo non basta. */
  hint?: Key;
  /** Parole con cui la si cerca («ferie», «sostituto»…), oltre a quelle del testo. */
  keys?: Key;
  to: string;
  search?: Record<string, string>;
  /** Ancora nella pagina di arrivo (per esempio un gruppo dell'indice). */
  hash?: string;
  /** Basta uno: sono i permessi per FARE la cosa, non solo per vedere la pagina. */
  perms: string[];
  /** Oppure chi è responsabile (anche di un solo oggetto) di una di queste aree di configurazione. */
  areas?: ConfigArea[];
  /** La domanda ha senso solo se almeno uno di questi moduli è acceso (come nell'indice). */
  modules?: ModuleKey[];
};

const DEFS: Def[] = [
  // La richiesta si riprende dalla sua pagina (pannello del percorso): qui si arriva all'elenco.
  {
    id: "riprendi",
    text: "configHub.whatToDo.q.riprendi",
    hint: "configHub.whatToDo.q.riprendi.h",
    to: "/requests",
    perms: ["element.write"],
  },
  // Stessi permessi della voce «Coinvolgi un team» dell'indice.
  {
    id: "coinvolgi",
    text: "configHub.whatToDo.q.coinvolgi",
    to: "/settings/involve",
    perms: INVOLVE_PERMS,
  },
  // Due cose diverse con la stessa parola: le fasi del piano di un progetto e i passaggi di stato di un tipo di elemento.
  {
    id: "fasiPiano",
    text: "configHub.whatToDo.q.fasiPiano",
    hint: "configHub.whatToDo.q.fasiPiano.h",
    to: "/settings/plan-templates",
    perms: ["tenant.admin"],
  },
  {
    id: "passaggio",
    text: "configHub.whatToDo.q.passaggio",
    hint: "configHub.whatToDo.q.passaggio.h",
    to: "/processes",
    perms: ["process.admin"],
  },
  // «Chi approva»: la pagina unica degli iter (richieste, progetti, budget, trasferimenti, eccezioni).
  {
    id: "approva",
    text: "configHub.whatToDo.q.approva",
    hint: "configHub.questions.approva.h",
    to: "/settings/who-approves",
    perms: ["process.admin", "tenant.admin", "finance.write", "risk.admin", "devsecops.admin", "requirements.admin"],
    areas: ["approvals"],
  },
  {
    id: "comitato",
    text: "configHub.whatToDo.q.comitato",
    to: "/governance",
    perms: ["portfolio.admin"],
    modules: GOVERNED_MODULES,
  },
  {
    id: "calendario",
    text: "configHub.whatToDo.q.calendario",
    hint: "configHub.whatToDo.q.calendario.h",
    to: "/settings/calendars",
    perms: ["tenant.admin"],
    areas: ["organization"],
  },
  { id: "persona", text: "configHub.whatToDo.q.persona", to: "/settings/people", perms: ["tenant.admin"] },
  {
    id: "sostituisci",
    text: "configHub.whatToDo.q.sostituisci",
    hint: "configHub.whatToDo.q.sostituisci.h",
    keys: "configHub.whatToDo.q.sostituisci.k",
    to: "/settings/people",
    perms: ["tenant.admin"],
  },
  {
    id: "avvisi",
    text: "configHub.whatToDo.q.avvisi",
    hint: "configHub.whatToDo.q.avvisi.h",
    to: "/processes",
    perms: ["process.admin"],
  },
  {
    id: "avvisiOrg",
    text: "configHub.whatToDo.q.avvisiOrg",
    hint: "configHub.whatToDo.q.avvisiOrg.h",
    to: "/settings/notices",
    perms: ["process.admin"],
    areas: ["processes"],
  },
  {
    id: "rilascio",
    text: "configHub.whatToDo.q.rilascio",
    to: "/settings/gate",
    perms: ["devsecops.admin", "tenant.admin"],
  },
  {
    id: "prepara",
    text: "prepare.whatToDo",
    hint: "prepare.whatToDo.h",
    to: "/devsecops/vulnerabilities/prepare",
    perms: ["devsecops.admin", "tenant.admin"],
  },
  // Azioni pronte (docs/development/ready-actions.md): poche domande, anteprima in frasi, conferma.
  {
    id: "azDomanda",
    text: "configHub.whatToDo.q.azDomanda",
    hint: "configHub.questions.azDomanda.h",
    to: "/settings/actions/question",
    perms: ["process.admin", "tenant.admin"],
    areas: ["reviews"],
  },
  {
    id: "azCampo",
    text: "configHub.whatToDo.q.azCampo",
    hint: "configHub.questions.azCampo.h",
    to: "/settings/actions/field",
    perms: ["process.admin", "tenant.admin", "fields.admin"],
    areas: ["processes"],
  },
  {
    id: "azIndietro",
    text: "configHub.whatToDo.q.azIndietro",
    to: "/settings/actions/back",
    perms: ["process.admin", "tenant.admin"],
    areas: ["processes"],
  },
  {
    id: "azSla",
    text: "configHub.whatToDo.q.azSla",
    to: "/settings/actions/sla",
    perms: ["devsecops.admin", "tenant.admin"],
    areas: ["devsecops"],
  },
  {
    id: "azNorma",
    text: "configHub.whatToDo.q.azNorma",
    hint: "configHub.questions.azNorma.h",
    to: "/settings/actions/regulation",
    perms: ["grc.admin", "tenant.admin"],
  },
  {
    id: "sistema",
    text: "configHub.whatToDo.q.sistema",
    to: "/settings",
    hash: "obiettivo-integrations",
    perms: ["tenant.admin"],
  },
  // Per oggetto: la pagina «Progetto» riunisce fasi, cancelli, chi approva, documenti, valutazioni, organi, status report.
  {
    id: "progetto",
    text: "config.progetto.domanda",
    hint: "config.progetto.domanda.h",
    to: "/settings/project",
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
export function whatToDo(me: Me | undefined | null): Domanda[] {
  return DEFS.filter(
    (d) =>
      (hasAnyPerm(me, d.perms) || (d.areas ?? []).some((a) => managesAny(me, a))) &&
      pathVisible(me, d.to) &&
      (!d.modules || anyModuleOn(me, d.modules)),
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
export function searchQuestions(domande: Domanda[], query: string): Domanda[] {
  const words = norm(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) return [];
  return domande.filter((d) => {
    const hay = norm(`${d.text} ${d.hint ?? ""} ${d.keywords ?? ""}`);
    return words.every((w) => hay.includes(w));
  });
}
