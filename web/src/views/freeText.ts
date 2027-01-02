import { OR } from "./queryLexer.ts";

const KEY_RE = /^[A-Za-z][A-Za-z0-9_]{0,19}-[1-9][0-9]{0,17}$/;

/** Il testo scritto da una persona come parole della query: una chiave esatta, oppure parole con l'ultima come inizio. */
export function freeText(text: string): string | null {
  const words = text
    .replace(/[:",*]/g, " ")
    .split(/\s+/)
    .filter(Boolean);
  if (words.length === 0) return null;
  if (words.length === 1 && KEY_RE.test(words[0])) return words[0].toUpperCase();
  const last = words[words.length - 1];
  // «oppure» subito dopo un filtro verrebbe letto come un altro valore: tra virgolette resta una parola cercata.
  const rest = words.slice(0, -1).map((w) => (OR.has(w.toLowerCase()) ? `"${w}"` : w));
  return [...rest, last.length >= 2 ? `${last}*` : last].join(" ");
}
