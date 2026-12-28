import type { Suggestion } from "../../api/discoveryAssistantApi";
import { plain } from "./today.ts";

export type Piece = { text: string; quote?: string };

const escape = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

/** Divide un testo in pezzi, segnando le frasi citate. Gli spazi e gli a capo possono essere diversi da quelli della citazione. */
export function markQuotes(body: string, quotes: string[]): Piece[] {
  const found: { from: number; to: number; quote: string }[] = [];
  for (const quote of new Set(quotes)) {
    const words = quote.trim().split(/\s+/).filter(Boolean);
    if (!words.length) continue;
    const m = new RegExp(words.map(escape).join("\\s+")).exec(body);
    if (m) found.push({ from: m.index, to: m.index + m[0].length, quote });
  }
  found.sort((a, b) => a.from - b.from || b.to - a.to);
  const out: Piece[] = [];
  let at = 0;
  for (const f of found) {
    if (f.from < at) continue;
    if (f.from > at) out.push({ text: body.slice(at, f.from) });
    out.push({ text: body.slice(f.from, f.to), quote: f.quote });
    at = f.to;
  }
  if (at < body.length) out.push({ text: body.slice(at) });
  return out;
}

/** Dove sta una citazione nel testo già impaginato, dove i segni del Markdown e gli a capo non ci sono più. */
export function findRendered(shown: string, quote: string): { from: number; to: number } | undefined {
  const words = plain(quote).split(" ").filter(Boolean);
  if (!words.length) return undefined;
  const m = new RegExp(words.map(escape).join("\\s*")).exec(shown);
  return m ? { from: m.index, to: m.index + m[0].length } : undefined;
}

/** Prima ciò che aspetta una decisione, poi ciò che è stato deciso; dentro, nell'ordine in cui è stato detto. */
export const pendingFirst = (items: Suggestion[]) => [
  ...items.filter((x) => x.state === "new"),
  ...items.filter((x) => x.state !== "new"),
];
