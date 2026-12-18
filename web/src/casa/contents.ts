// Ricerca della Configurazione nei contenuti (usabilità A11): oltre a titolo, descrizione e sinonimi delle
// pagine (configIndex.ts), si cercano le cose che stanno dentro: regole di «Chi approva», fasi dei modelli di
// piano, campi, organi, valutazioni, documenti del piano, gate di rilascio. L'elenco arriva dal server già
// ristretto a ciò che la persona può leggere (GET /configurazione/contenuti); il filtro per parole sta qui
// perché conosce anche i nomi tradotti («cancello» trova «Cancelli di fase dei progetti»).
import type { Contenuto, ContenutoKind } from "../configProjectApi";
import { lookup, tr, type Key } from "../i18n/core";
import type { ConfigEntry } from "./configIndex";

/** La pagina di configurazione dove sta ogni tipo di contenuto (id della voce dell'indice). */
export const PAGINA: Record<ContenutoKind, string> = {
  policy: "chiApprova", // i18n-ok: identificatore della voce dell'indice
  phase: "modelliPiano", // i18n-ok: identificatore della voce dell'indice
  field: "fields", // i18n-ok: identificatore della voce dell'indice
  body: "bodies", // i18n-ok: identificatore della voce dell'indice
  review: "reviews", // i18n-ok: identificatore della voce dell'indice
  document: "pianoDocumentale", // i18n-ok: identificatore della voce dell'indice
  gate: "gate", // i18n-ok: identificatore della voce dell'indice
};

const norm = (s: string) => s.normalize("NFD").replace(/[̀-ͯ]/g, "").toLowerCase();

export const kindLabel = (k: ContenutoKind): string => tr(`config.cerca.kind.${k}` as Key);

/** Il «dove» in parole: tipo di contenuto e il resto (modello di piano, tipo di valutazione, area dell'iter…). */
export function dove(c: Contenuto): string {
  let ctx = c.context;
  if (c.kind === "review") ctx = lookup(`config.cerca.scope.${c.context}`) ?? c.context;
  if (c.kind === "policy" && c.area)
    ctx = lookup(`whoApproves.approva.area.${c.area}`, { phase: c.context, process: "" }) ?? c.context;
  return ctx ? tr("config.cerca.dove", { kind: kindLabel(c.kind), context: ctx }) : kindLabel(c.kind);
}

/** Contenuti che corrispondono a tutte le parole (accenti e maiuscole ignorati). */
export function searchContenuti(items: Contenuto[], query: string, limit = 30): Contenuto[] {
  const words = norm(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) return [];
  const out: Contenuto[] = [];
  for (const c of items) {
    const hay = norm(`${c.name} ${dove(c)} ${lookup(`config.cerca.kind.${c.kind}.k`) ?? ""} ${c.owners.join(" ")}`);
    if (words.every((w) => hay.includes(w))) out.push(c);
    if (out.length >= limit) break;
  }
  return out;
}

export type Destinazione = { entry: ConfigEntry | undefined; hash?: string };

/** Dove si apre: la voce dell'indice che la persona può aprire (se non può, nessun link: si dice chi lo gestisce). */
export function destinazione(c: Contenuto, entries: ConfigEntry[]): Destinazione {
  const entry = entries.find((e) => e.id === PAGINA[c.kind]);
  return { entry, hash: entry && c.hash ? c.hash : undefined };
}
