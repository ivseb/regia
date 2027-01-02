// Filtri visuali e query testuale sono la stessa cosa (piano, passo 16): ogni clausola
// "campo: valore, valore" della query è un chip, e ogni chip si scrive come clausola. Qui
// c'è solo la traduzione, senza interfaccia: la usano i chip, le viste, la tabella e il test.
//
// Il resto della query (ordinamento, testo libero) non è un chip e resta com'è, nello stesso
// ordine: chi scrive a mano non perde nulla quando usa i chip.
import { BY, DIR, isAscending, KEYWORDS, lex, OR, SORT, type Tok } from "./queryLexer.ts";

export type Clause = { kind: "clause"; field: string; neg: boolean; values: string[] };
export type Part = Clause | { kind: "sort"; raw: string } | { kind: "text"; raw: string };
/** Un pezzo con il punto della query in cui sta; `more`: dopo c'è «oppure». */
type Placed = { part: Part; from: number; to: number; more?: boolean };

const OP = /^(>=|<=|>|<|=)$/;

export function unquote(v: string): string {
  return v.length >= 2 && v.startsWith('"') && v.endsWith('"') ? v.slice(1, -1) : v;
}

/** Un valore con gli spazi o i simboli della sintassi va tra virgolette; una sottoquery resta com'è. */
export function quoteValue(v: string): string {
  if (v.startsWith('"') || v.startsWith("(")) return v;
  return /[\s:,"]|\.\./.test(v) && !/^(>=|<=|>|<|=)\S+$/.test(v) && !/^\S*\.\.\S*$/.test(v)
    ? `"${v.replace(/"/g, "")}"`
    : v;
}

const reserved = (v: string) => KEYWORDS.has(v.toLowerCase()) || OR.has(v.toLowerCase());

/** Un nome preso com'è: tra virgolette anche se da solo sarebbe una parola del linguaggio («nessuno», «chiusa»). */
export function quoteName(name: string): string {
  const bare = name.replace(/"/g, "");
  return /^[\p{L}\p{N}_-]+$/u.test(bare) && !reserved(bare) ? bare : `"${bare}"`;
}

/**
 * Lo stesso valore, scritto in un modo solo per i confronti. Le virgolette contano solo per le parole del
 * linguaggio: «"Chiusa"» è la fase con quel nome, «chiusa» vuol dire conclusa o annullata.
 */
function canonical(v: string): string {
  const bare = unquote(v.trim())
    .toLowerCase()
    .replace(/^(>=|<=|>|<|=)\s+/, "$1");
  return v.trim().startsWith('"') && reserved(bare) ? `"${bare}"` : bare;
}
export const sameValue = (a: string, b: string) => canonical(a) === canonical(b);

const isName = (t?: Tok) => !!t && (t.kind === "word" || t.kind === "quoted");

/** L'ordinamento che comincia in toks[i]: dove finisce, campo e direzione; null se non è un ordinamento. */
function sortAt(toks: Tok[], i: number) {
  if (toks[i].kind !== "word" || !SORT.has(toks[i].text.toLowerCase())) return null;
  let j = i + 1;
  if (toks[j]?.kind === "word" && BY.has(toks[j].text.toLowerCase())) j++;
  if (toks[j]?.kind !== "colon" || !isName(toks[j + 1])) return null;
  const field = toks[j + 1];
  const dir = toks[j + 2];
  return dir?.kind === "word" && DIR.has(dir.text.toLowerCase())
    ? { next: j + 3, to: dir.to, field: unquote(field.text), dir: dir.text }
    : { next: j + 2, to: field.to, field: unquote(field.text), dir: undefined };
}

/** I valori di una clausola da toks[i]; `more` se l'elenco finisce con «oppure». */
function valuesAt(src: string, toks: Tok[], i: number) {
  const values: string[] = [];
  let expect = true;
  let more = false;
  let to = toks[i - 1].to;
  while (i < toks.length) {
    const v = toks[i];
    const or = v.kind === "word" && OR.has(v.text.toLowerCase()) && !expect;
    if (v.kind === "comma" || or) {
      expect = true;
      more = or;
      i++;
      continue;
    }
    if (!expect) break;
    const from = v.from;
    if (v.kind === "open") {
      // Una sottoquery è un valore solo, fino alla sua parentesi chiusa.
      let depth = 0;
      do {
        if (toks[i].kind === "open") depth++;
        else if (toks[i].kind === "close") depth--;
        to = toks[i].to;
        i++;
      } while (i < toks.length && depth > 0);
    } else {
      if (!isName(v) || toks[i + 1]?.kind === "colon") break; // inizia la clausola seguente
      const spaced = v.kind === "word" && OP.test(v.text) && isName(toks[i + 1]) && toks[i + 2]?.kind !== "colon";
      to = spaced ? toks[i + 1].to : v.to;
      i += spaced ? 2 : 1;
    }
    values.push(src.slice(from, to));
    expect = false;
    more = false;
  }
  return { values, next: i, to, more };
}

/** I pezzi della query nell'ordine in cui sono scritti, ognuno con il suo posto. */
function place(src: string): Placed[] {
  const toks = lex(src);
  const out: Placed[] = [];
  let i = 0;
  // I pezzi di testo contigui restano un solo pezzo (con gli spazi originali).
  let run: Tok[] = [];
  const flush = () => {
    if (run.length) {
      const [from, to] = [run[0].from, run[run.length - 1].to];
      out.push({ part: { kind: "text", raw: src.slice(from, to) }, from, to });
    }
    run = [];
  };
  while (i < toks.length) {
    const t = toks[i];
    const sort = sortAt(toks, i);
    if (sort) {
      flush();
      out.push({ part: { kind: "sort", raw: src.slice(t.from, sort.to) }, from: t.from, to: sort.to });
      i = sort.next;
      continue;
    }
    // Clausola: [-]campo ":" valori.
    if (isName(t) && toks[i + 1]?.kind === "colon") {
      flush();
      const neg = t.kind === "word" && t.text.startsWith("-") && t.text.length > 1;
      const field = t.kind === "quoted" ? unquote(t.text) : neg ? t.text.slice(1) : t.text;
      const { values, next, to, more } = valuesAt(src, toks, i + 2);
      out.push({ part: { kind: "clause", field, neg, values }, from: t.from, to, more });
      i = next;
      continue;
    }
    run.push(t);
    i++;
  }
  flush();
  return out;
}

/** Scompone la query in clausole (chip), ordinamento e testo libero. */
export function parseQuery(src: string): Part[] {
  const out: Part[] = [];
  let before: Placed | undefined;
  for (const p of place(src)) {
    const { part } = p;
    if (part.kind === "text") {
      // Un "oppure" rimasto in fondo non è testo da cercare.
      const raw = part.raw.replace(/\s+(oppure|or)\s*$/i, "").trim();
      if (raw && !/^(oppure|or)$/i.test(raw)) out.push({ kind: "text", raw });
    } else if (part.kind === "clause") {
      // «fase: A oppure fase: B» è un solo chip con due valori. Senza «oppure» le due clausole valgono
      // insieme («etichetta: a etichetta: b» le vuole tutte e due) e restano due chip.
      const same = out[out.length - 1];
      if (
        before?.more &&
        same?.kind === "clause" &&
        same.field.toLowerCase() === part.field.toLowerCase() &&
        same.neg === part.neg
      )
        same.values.push(...part.values.filter((v) => !same.values.includes(v)));
      else out.push({ ...part, values: [...part.values] });
    } else out.push(part);
    before = p;
  }
  return out;
}

const fieldText = (f: string) => (/[\s:,"]/.test(f) ? `"${f}"` : f);

export function clauseText(c: Clause): string {
  return `${c.neg ? "-" : ""}${fieldText(c.field)}: ${c.values.join(", ")}`;
}

export function formatQuery(parts: Part[]): string {
  return parts
    .map((p) => (p.kind === "clause" ? (p.values.length ? clauseText(p) : "") : p.raw))
    .filter(Boolean)
    .join(" ");
}

/** Le clausole della query, nell'ordine in cui compaiono. */
export function clausesOf(q: string): Clause[] {
  return parseQuery(q).filter((p): p is Clause => p.kind === "clause");
}

/** Imposta (o aggiunge) la clausola di un campo; senza valori la toglie. */
export function setClause(q: string, field: string, values: string[], neg = false): string {
  const i = clausesOf(q).findIndex((c) => c.field.toLowerCase() === field.toLowerCase());
  const next: Clause = { kind: "clause", field, neg, values: values.map(quoteValue) };
  if (i >= 0) return replaceClause(q, i, next);
  return values.length ? addClause(q, next) : formatQuery(parseQuery(q));
}

/** Chip → query: sostituisce la clausola in posizione `index` tra le clausole; senza valori la toglie. */
export function replaceClause(q: string, index: number, next: Clause | null): string {
  const parts = parseQuery(q);
  let n = -1;
  for (let k = 0; k < parts.length; k++) {
    if (parts[k].kind !== "clause") continue;
    if (++n !== index) continue;
    if (next && next.values.length) parts[k] = next;
    else parts.splice(k, 1);
    break;
  }
  return formatQuery(parts);
}

/** Dove finisce un chip nuovo tra le clausole: prima dell'ordinamento, che resta in fondo come si scrive di solito. */
export function newClauseIndex(q: string): number {
  const parts = parseQuery(q);
  const s = parts.findIndex((p) => p.kind === "sort");
  return parts.slice(0, s < 0 ? parts.length : s).filter((p) => p.kind === "clause").length;
}

export function addClause(q: string, c: Clause): string {
  const parts = parseQuery(q);
  const s = parts.findIndex((p) => p.kind === "sort");
  parts.splice(s < 0 ? parts.length : s, 0, c);
  return formatQuery(parts);
}

/** Aggiunge alla query il filtro per un'etichetta (se non c'è già): lo usa il clic su un chip. */
export function withLabel(query: string, name: string): string {
  const field = "etichetta"; // i18n-ok: sintassi della query
  const value = quoteName(name);
  const there = clausesOf(query).some(
    (c) => c.field.toLowerCase() === field && !c.neg && c.values.length === 1 && sameValue(c.values[0], value),
  );
  return there ? query : addClause(query, { kind: "clause", field, neg: false, values: [value] });
}

/** Sostituisce (o aggiunge) l'ordinamento nella query: lo usa l'intestazione della tabella. */
export function withSort(query: string, field: string, dir: "asc" | "desc"): string {
  const rest = parseQuery(query).filter((p) => p.kind !== "sort");
  return formatQuery([...rest, { kind: "sort", raw: `ordina per: ${fieldText(field)} ${dir}` }]); // i18n-ok: sintassi della query
}

/** Legge l'ordinamento scritto nella query (campo in minuscolo e direzione, se indicata). */
export function sortOf(query: string): { field: string; dir?: "asc" | "desc" } | null {
  const toks = lex(query);
  let depth = 0;
  for (let i = 0; i < toks.length; i++) {
    if (toks[i].kind === "open") depth++;
    else if (toks[i].kind === "close") depth--;
    const s = depth === 0 ? sortAt(toks, i) : null;
    if (s) return { field: s.field.toLowerCase(), dir: s.dir ? (isAscending(s.dir) ? "asc" : "desc") : undefined };
  }
  return null;
}

/**
 * La query senza il pezzo in cui sta la posizione `pos`, per uscire da un errore con un clic: l'ordinamento
 * o il filtro che il server non accetta. null se lì c'è solo testo.
 */
export function withoutPartAt(query: string, pos: number): { part: Part; query: string } | null {
  const hit = place(query).find((p) => p.part.kind !== "text" && pos >= p.from && pos <= p.to);
  if (!hit) return null;
  const rest = `${query.slice(0, hit.from)} ${query.slice(hit.to)}`;
  return { part: hit.part, query: formatQuery(parseQuery(rest)) };
}

const COMPARE = /^(>=|<=|>|<|=)?\s*(.*)$/s;

/** Un numero come lo scrive una persona («1.250,50», «200mila») nella forma della query; null se non è un numero. */
function plainNumber(text: string, parse: (s: string) => number | null): string | null {
  const n = parse(text);
  return n == null ? null : String(n / 100);
}

/** Il giorno scritto all'italiana («31/12/2026») nella forma della query. */
function plainDate(text: string): string {
  const m = /^(\d{1,2})[/.](\d{1,2})[/.](\d{4})$/.exec(text);
  return m ? `${m[3]}-${m[2].padStart(2, "0")}-${m[1].padStart(2, "0")}` : text;
}

/** Una durata come si scrive nella scheda («2g 3h 30m», o i soli minuti), senza spazi. */
function plainDuration(text: string): string | null {
  const s = text.replace(/\s+/g, "").replace(/,/g, ".").toLowerCase();
  return /^(\d+(\.\d+)?[a-z]+)+$|^\d+$/.test(s) ? s : null;
}

export type TypedKind = "number" | "duration" | "date" | "text" | "name";

/**
 * Ciò che una persona scrive nel pannello di un filtro, come valore della query. Per i numeri e le date vale
 * anche con un confronto («> 5») o un intervallo («10..50»); per i testi si cerca chi lo contiene.
 * null: per quel campo il testo non ha senso. `parse` legge un importo e lo restituisce in centesimi.
 */
export function typedValue(kind: TypedKind, text: string, parse: (s: string) => number | null): string | null {
  const t = text.trim();
  if (!t) return null;
  if (kind === "name" || KEYWORDS.has(t.toLowerCase())) return quoteValue(t);
  if (kind === "text") return quoteValue(t.includes("*") ? t : `*${t}*`);
  const one = (s: string) =>
    kind === "number" ? plainNumber(s, parse) : kind === "duration" ? plainDuration(s) : plainDate(s);
  const range = /^(.*?)\s*\.\.\s*(.*)$/s.exec(t);
  if (range) {
    const [a, b] = [range[1], range[2]].map((s) => (s ? one(s) : ""));
    return a == null || b == null || !(a || b) ? null : `${a}..${b}`;
  }
  const [, op = "", rest] = COMPARE.exec(t)!;
  const value = rest ? one(rest) : null;
  return value && !/\s/.test(value) ? op + value : null;
}
