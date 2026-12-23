// Il foglio di calcolo di «Da completare»: come si scrive e come si legge, anche quando è un elenco nato altrove.
import type { SheetRow } from "../api/reachApi";
import { parseCsv } from "./csv.ts";
import { csv } from "./posture.ts";

export const COLUMNS = ["application", "service", "environment", "address", "exposure", "platform", "id"] as const;
export type Column = (typeof COLUMNS)[number];
type Exposure = "internet" | "restricted" | "internal" | "isolated";

// Come le persone chiamano queste colonne nei propri elenchi, in italiano e in inglese.
const HEADERS: Record<Column, string[]> = {
  application: ["applicazione", "applicativo", "application", "app", "software"],
  service: ["servizio", "componente", "service", "component"],
  environment: ["ambiente", "environment", "env"],
  address: ["indirizzo", "url", "address", "link"],
  exposure: ["chi la raggiunge", "chi le raggiunge?", "esposizione", "who can reach it", "exposure"],
  platform: ["dove gira", "piattaforma", "where it runs", "platform", "hosting"],
  id: ["codice regia", "regia code"],
};
const WORDS: Record<Exposure, string[]> = {
  internet: ["internet", "pubblica", "pubblico", "public"],
  restricted: ["restricted", "vpn"],
  internal: ["internal", "interna", "interno", "rete interna", "intranet"],
  isolated: ["isolated", "isolata", "isolato"],
};
const plain = (s: string) => s.trim().toLowerCase().replace(/\s+/g, " ");

export type Labels = { columns: Record<Column, string>; exposures: Record<Exposure, string> };

/** Il foglio da scaricare: ciò che si sa già è scritto, il resto è vuoto. */
export const sheetText = (rows: SheetRow[], l: Labels): string =>
  csv([
    COLUMNS.map((c) => l.columns[c]),
    ...rows.map((r) =>
      COLUMNS.map((c) => (c === "exposure" && r.exposure ? l.exposures[r.exposure as Exposure] : r[c])),
    ),
  ]);

/** Le righe del file; null se non si capisce a quali applicazioni si riferiscono. */
export function readSheet(text: string, l: Labels): SheetRow[] | null {
  const [head, ...rows] = parseCsv(text);
  if (!head) return null;
  const titles = head.map(plain);
  const at = Object.fromEntries(
    COLUMNS.map((c) => [c, titles.findIndex((x) => x === plain(l.columns[c]) || HEADERS[c].includes(x))]),
  ) as Record<Column, number>;
  if (at.id < 0 && at.address < 0 && (at.application < 0 || at.environment < 0)) return null;
  const exposures = Object.keys(WORDS) as Exposure[];
  return rows.map((r, n) => {
    // Un apice davanti a un testo che sembra una formula lo aggiunge il foglio scaricato.
    const cell = (c: Column) => (at[c] < 0 ? "" : (r[at[c]] ?? "").trim().replace(/^'(?=[=+\-@])/, ""));
    const said = cell("exposure");
    const known = exposures.find((e) => plain(l.exposures[e]) === plain(said) || WORDS[e].includes(plain(said)));
    return {
      row: n + 2,
      id: cell("id"),
      application: cell("application"),
      service: cell("service"),
      environment: cell("environment"),
      address: cell("address"),
      exposure: known ?? said,
      platform: cell("platform"),
    };
  });
}
