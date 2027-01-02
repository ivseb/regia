// Le parole della query, lette una volta sola per la barra (query.tsx) e per i chip (filters.ts): rispecchia
// la grammatica di internal/engine/search/query_lang.go.

export type Tok = {
  kind: "colon" | "comma" | "quoted" | "word" | "open" | "close";
  text: string;
  from: number;
  to: number;
};

export function lex(s: string): Tok[] {
  const out: Tok[] = [];
  let i = 0;
  // Sottoquery: «(» subito dopo «:» o «,» apre, la «)» corrispondente chiude (query_lang.go).
  let depth = 0;
  while (i < s.length) {
    const c = s[i];
    const prev = out[out.length - 1]?.kind;
    if (/\s/.test(c)) i++;
    else if (c === "(" && (prev === "colon" || prev === "comma")) {
      out.push({ kind: "open", text: c, from: i, to: i + 1 });
      depth++;
      i++;
    } else if (c === ")" && depth > 0) {
      out.push({ kind: "close", text: c, from: i, to: i + 1 });
      depth--;
      i++;
    } else if (c === ":" || c === ",") {
      out.push({ kind: c === ":" ? "colon" : "comma", text: c, from: i, to: i + 1 });
      i++;
    } else if (c === '"') {
      const j = s.indexOf('"', i + 1);
      const to = j < 0 ? s.length : j + 1;
      out.push({ kind: "quoted", text: s.slice(i, to), from: i, to });
      i = to;
    } else {
      let j = i;
      while (j < s.length && !/[\s:,"]/.test(s[j]) && !(depth > 0 && s[j] === ")")) j++;
      out.push({ kind: "word", text: s.slice(i, j), from: i, to: j });
      i = j;
    }
  }
  return out;
}

export const SORT = new Set(["ordina", "ordinamento", "sort", "order"]);
export const BY = new Set(["per", "by"]);
const ASC = ["asc", "crescente", "ascendente", "ascending"];
export const DIR = new Set([...ASC, "desc", "decrescente", "discendente", "descending"]);
export const isAscending = (word: string) => ASC.includes(word.toLowerCase());
export const OR = new Set(["oppure", "or"]);
export const KEYWORDS = new Set([
  "me",
  "io",
  "mine",
  "oggi",
  "ieri",
  "domani",
  "settimana",
  "mese",
  "anno",
  "today",
  "yesterday",
  "tomorrow",
  "week",
  "month",
  "year",
  "aperta",
  "aperte",
  "aperto",
  "aperti",
  "chiusa",
  "chiuse",
  "chiuso",
  "chiusi",
  "open",
  "closed",
  "resolved",
  "unresolved",
  "vuoto",
  "vuota",
  "assente",
  "nessuno",
  "nessuna",
  "empty",
  "none",
  "null",
  "presente",
  "qualsiasi",
  "present",
  "any",
  "set",
  "sì",
  "si",
  "no",
  "vero",
  "falso",
  "true",
  "false",
]);

/** Una data relativa: -7g, +30g. */
export const OFFSET = /^[+-]\d{1,4}[gdswmay]$/i;
