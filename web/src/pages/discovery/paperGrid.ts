import type { DocumentPart } from "../../api/discoveryDocumentApi";

export type Grid = { heads: string[]; rows: string[][] };
const cells = (line: string) =>
  line
    .trim()
    .replace(/^\||\|$/g, "")
    .split("|")
    .map((c) => c.trim());

/** Una parte fatta di una sola tabella si corregge casella per casella; un'altra si corregge come testo. */
export function readGrid(text: string): Grid | undefined {
  const lines = text.trim().split("\n");
  if (lines.length < 2 || !lines.every((l) => l.trim().startsWith("|")) || !/^[|\s:-]+$/.test(lines[1])) return;
  const heads = cells(lines[0]);
  return { heads, rows: lines.slice(2).map((l) => heads.map((_, i) => cells(l)[i] ?? "")) };
}

/** Le righe vuote non si salvano, e una casella resta su una riga sola. */
export function writeGrid({ heads, rows }: Grid): string {
  const line = (list: string[]) =>
    "| " + list.map((c) => c.replace(/\s+/g, " ").replace(/\|/g, "/").trim()).join(" | ") + " |";
  const full = rows.filter((r) => r.some((c) => c.trim()));
  return full.length ? [line(heads), line(heads.map(() => "---")), ...full.map(line)].join("\n") : "";
}

/** Le applicazioni si leggono subito dopo ciò che si chiede. */
export function splitParts(parts: DocumentPart[]) {
  const first = parts.filter((p) => p.key === "summary" || p.key === "scope");
  return { first, rest: parts.filter((p) => !first.includes(p)) };
}

export const openChoices = (parts: DocumentPart[]) =>
  readGrid(parts.find((p) => p.key === "decide")?.text ?? "")?.rows.length ?? 0;
