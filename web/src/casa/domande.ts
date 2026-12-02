// «Cosa vuoi fare?» in cima a Configurazione: le domande frequenti di chi configura senza essere
// tecnico (responsabili di sicurezza, architetture, PMO, legale), ognuna con il link all'azione.
// Come le voci dell'indice (indice.ts): si vede solo se la persona ha il permesso di farla e se
// il modulo della pagina è acceso.
import type { Me } from "../api";
import { tr, type Key } from "../i18n/core";
import { pathVisible } from "../modules";
import { hasAnyPerm } from "./indice";
import { managesAny, type ConfigArea } from "../responsabiliModel";

type Def = {
  id: string;
  /** La domanda, detta come la direbbe chi la fa. */
  text: Key;
  /** Una riga che spiega dove si fa, quando il link da solo non basta. */
  hint?: Key;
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
  { id: "riprendi", text: "casa.cosaFare.q.riprendi", hint: "casa.cosaFare.q.riprendi.h", to: "/richieste", perms: ["element.write"] },
  // Stessi permessi della voce «Coinvolgi un team» dell'indice.
  { id: "coinvolgi", text: "casa.cosaFare.q.coinvolgi", to: "/configurazione/coinvolgi", perms: ["tenant.admin", "process.admin"] },
  { id: "obbligatorio", text: "casa.cosaFare.q.obbligatorio", hint: "casa.cosaFare.q.obbligatorio.h", to: "/configurazione/campi", perms: ["fields.admin", "tenant.admin"] },
  { id: "passaggio", text: "casa.cosaFare.q.passaggio", to: "/processi", perms: ["process.admin"] },
  { id: "approva", text: "casa.cosaFare.q.approva", hint: "casa.cosaFare.q.approva.chi", to: "/processi", perms: ["process.admin"] },
  { id: "approvaBudget", text: "casa.cosaFare.q.approvaBudget", to: "/finanza", search: { tab: "struttura" }, perms: ["finance.write", "tenant.admin"] },
  { id: "comitato", text: "casa.cosaFare.q.comitato", to: "/governance", perms: ["portfolio.admin"] },
  { id: "questionario", text: "casa.cosaFare.q.questionario", to: "/configurazione/valutazioni", search: { tab: "modelli" }, perms: ["process.admin"] },
  { id: "calendario", text: "casa.cosaFare.q.calendario", hint: "casa.cosaFare.q.calendario.h", to: "/configurazione/calendari", perms: ["tenant.admin", "finance.write"] },
  { id: "persona", text: "casa.cosaFare.q.persona", to: "/configurazione/persone", perms: ["tenant.admin"] },
  { id: "avvisi", text: "casa.cosaFare.q.avvisi", hint: "casa.cosaFare.q.avvisi.h", to: "/processi", perms: ["process.admin"] },
  { id: "avvisiOrg", text: "casa.cosaFare.q.avvisiOrg", hint: "casa.cosaFare.q.avvisiOrg.h", to: "/configurazione/avvisi", perms: ["process.admin"], areas: ["processes"] },
  { id: "norma", text: "casa.cosaFare.q.norma", to: "/conformita", search: { tab: "regole" }, perms: ["grc.admin"] },
  { id: "rilascio", text: "casa.cosaFare.q.rilascio", to: "/configurazione/gate", perms: ["devsecops.admin", "tenant.admin"] },
  // Azioni pronte (docs/sviluppo/azioni-pronte.md): poche domande, anteprima in frasi, conferma.
  { id: "azDomanda", text: "casa.cosaFare.q.azDomanda", to: "/configurazione/azioni/domanda", perms: ["process.admin", "tenant.admin"], areas: ["reviews"] },
  { id: "azCampo", text: "casa.cosaFare.q.azCampo", to: "/configurazione/azioni/campo", perms: ["process.admin", "tenant.admin"], areas: ["processes"] },
  { id: "azIndietro", text: "casa.cosaFare.q.azIndietro", to: "/configurazione/azioni/indietro", perms: ["process.admin", "tenant.admin"], areas: ["processes"] },
  { id: "azSla", text: "casa.cosaFare.q.azSla", to: "/configurazione/azioni/sla", perms: ["devsecops.admin", "tenant.admin"], areas: ["devsecops"] },
  { id: "azNorma", text: "casa.cosaFare.q.azNorma", to: "/configurazione/azioni/norma", perms: ["grc.admin", "tenant.admin"] },
  { id: "sistema", text: "casa.cosaFare.q.sistema", to: "/configurazione", hash: "obiettivo-integrations", perms: ["tenant.admin"] },
];

export type Domanda = {
  id: string;
  text: string;
  hint?: string;
  to: string;
  search?: Record<string, string>;
  hash?: string;
};

/** Le domande che la persona può portare a termine, nella lingua corrente. */
export function cosaFare(me: Me | undefined | null): Domanda[] {
  return DEFS.filter((d) => (hasAnyPerm(me, d.perms) || (d.areas ?? []).some((a) => managesAny(me, a))) && pathVisible(me, d.to)).map((d) => ({
    id: d.id,
    text: tr(d.text),
    hint: d.hint ? tr(d.hint) : undefined,
    to: d.to,
    search: d.search,
    hash: d.hash,
  }));
}
