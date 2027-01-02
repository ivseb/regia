// Ciò che le schede del pannello condividono: stato, modifiche, nomi e dati di base dell'elemento.
import type { Definition, FactInfo, ProcessMeta } from "../../api";
import type { TypeLockItem } from "../../api/blocksApi";
import type { LinkState } from "../../api/elementPanelApi";
import { tr, type Key } from "../../i18n/core.ts";
import type { Names, RuleRefs } from "../processEditor/rulePhrases.ts";
import { linkFrom, linkTo, rolesNamed, type PanelState } from "./model.ts";

export type Tab = "path" | "reviews" | "data" | "links";
/** Le domande di una valutazione; senza nome non ce n'è una versione pubblicata, e la valutazione non si apre. */
export type Questionnaire = { key: string; name: string };
export type Panel = {
  typeKey: string;
  processKey: string;
  s: PanelState;
  base: PanelState;
  meta: ProcessMeta;
  names: Names;
  refs: RuleRefs;
  locks: TypeLockItem[];
  /** I ruoli di chi risponde dell'elemento: i primi da proporre per correggere un dato bloccato. */
  responsible: string[];
  /** Nome di un tipo di elemento con l'articolo, se è quello di serie. */
  the: (typeKey: string) => string;
  typeName: (typeKey: string) => string;
  edit: (fn: (s: PanelState) => void) => void;
  /** Il questionario di ogni tipo di valutazione: solo da leggere, si cambia nella sua pagina. */
  questionnaires: Record<string, Questionnaire>;
  canPath: boolean;
  canFields: boolean;
  canLocks: boolean;
  canLinks: boolean;
  phase: string;
  /** La fase da cui parte la freccia scelta; vuota = si guarda la fase. */
  from: string;
  /** Sceglie una fase, o la freccia che ci arriva da un'altra. */
  pick: (phase: string, from?: string) => void;
  /** La valutazione aperta nella scheda «Valutazioni»; vuota = nessuna. */
  review: string;
  pickReview: (key: string) => void;
  goTab: (t: Tab, field?: string) => void;
  goType: (typeKey: string, phase?: string) => void;
};

/** Un dato che c'è sempre: del modulo o una persona con un ruolo sull'elemento. */
export type BaseField = { key: string; name: string; person: boolean; lockable: boolean; requirable: boolean };

/**
 * I ruoli che hanno a che fare con l'elemento: quelli del suo processo e quelli già assegnati. Finché
 * non c'è nessun elemento il server non sa quali siano e li dà tutti: allora contano solo i primi.
 */
export function ownRoles(meta: ProcessMeta, def: Definition): Set<string> {
  const own = rolesNamed(def);
  const roles = meta.facts.filter((f) => f.source === "role");
  if (roles.some((f) => f.advanced))
    for (const f of roles) if (!f.advanced) own.add(f.key.slice("role.".length).toLowerCase());
  return own;
}

export function baseFields(meta: ProcessMeta, locks: TypeLockItem[], def: Definition): BaseField[] {
  const fact = (k: string): FactInfo | undefined => meta.facts.find((f) => f.key === k.toLowerCase());
  const data = locks.filter((l) => l.kind === "data");
  const own = ownRoles(meta, def);
  const out: BaseField[] = data.map((l) => ({
    key: l.key,
    name: l.name,
    person: false,
    lockable: true,
    requirable: !!fact(l.key)?.input,
  }));
  for (const f of meta.facts) {
    if (!f.input || f.source === "field" || data.some((l) => l.key.toLowerCase() === f.key)) continue;
    if (f.source === "role") {
      const key = f.key.slice("role.".length);
      if (!own.has(key.toLowerCase())) continue;
      const name = meta.roles.find((r) => r.key === key)?.name ?? f.name;
      out.push({ key: f.key, name, person: true, lockable: false, requirable: true });
    } else out.push({ key: f.key, name: f.name, person: false, lockable: false, requirable: true });
  }
  return out;
}

const THE: Record<string, Key> = {
  business_request: "elementPanel.the.business_request",
  project: "elementPanel.the.project",
  work_package: "elementPanel.the.work_package",
  epic: "elementPanel.the.epic",
};
const STANDARD: Record<string, Key> = {
  business_request: "elementPanel.standard.business_request",
  project: "elementPanel.standard.project",
  work_package: "elementPanel.standard.work_package",
  epic: "elementPanel.standard.epic",
};

/** «la richiesta»; un tipo rinominato o aggiunto dall'organizzazione si cita col suo nome. */
export function withArticle(typeKey: string, name: string): string {
  const std = STANDARD[typeKey];
  return std && tr(std).toLowerCase().split("|").includes(name.toLowerCase()) ? tr(THE[typeKey]) : `«${name}»`;
}

export const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
export const quoted = (s: string) => `«${s}»`;

/** Un elenco in parole: «a, b e c». */
export function listed(items: string[], or = false): string {
  if (items.length < 2) return items[0] ?? "";
  return tr(or ? "elementPanel.or" : "elementPanel.and", {
    first: items.slice(0, -1).join(", "),
    last: items[items.length - 1],
  });
}

/** Un legame in una frase. */
export function linkSentence(p: Pick<Panel, "the">, l: LinkState): string {
  const args = { from: p.the(l.from), to: p.the(l.to), a: linkFrom(l), b: linkTo(l) };
  return capital(tr(`elementPanel.link.${l.kind}` as Key, args));
}
