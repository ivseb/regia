// Il file dei costi: riconoscere le colonne dai loro nomi e prepararlo per il server. Chi importa non sceglie formati né
// separatori: le date e gli importi si leggono da ciò che c'è scritto, con la stessa lettura dei campi a schermo.
import { parseAmount } from "../../lib/money.ts";

/** I campi del server che una colonna può riempire, nell'ordine in cui si propongono. */
export const COST_FIELDS = [
  "entry_date",
  "amount",
  "element",
  "order",
  "supplier",
  "source_ref",
  "category",
  "description",
  "kind",
  "currency",
  "org_unit",
  "capitalizable",
] as const;
export type CostField = (typeof COST_FIELDS)[number];

// i18n-ok: nomi di colonna che si trovano nei file, in italiano e in inglese; non sono testi dell'interfaccia
const NAMES: Record<CostField, string[]> = {
  entry_date: ["data", "data documento", "data fattura", "data registrazione", "date", "invoice date", "document date"],
  amount: ["importo", "importo netto", "imponibile", "totale", "amount", "net amount", "total"],
  element: [
    "richiesta",
    "codice richiesta",
    "progetto",
    "codice progetto",
    "lavoro",
    "commessa",
    "elemento",
    "request",
    "project",
    "work",
  ],
  order: [
    "ordine",
    "n ordine",
    "numero ordine",
    "nr ordine",
    "oda",
    "contratto",
    "order",
    "order number",
    "purchase order",
    "po",
    "po number",
  ],
  supplier: ["fornitore", "ragione sociale", "supplier", "vendor"],
  source_ref: [
    "numero",
    "numero documento",
    "n documento",
    "numero fattura",
    "n fattura",
    "nr fattura",
    "fattura",
    "riferimento",
    "invoice",
    "invoice number",
    "document number",
    "reference",
  ],
  category: ["categoria", "voce di costo", "voce", "category", "cost category"],
  description: ["descrizione", "causale", "note", "oggetto", "description", "notes"],
  kind: ["tipo", "tipo documento", "type", "document type"],
  currency: ["valuta", "divisa", "currency"],
  org_unit: ["centro di costo", "reparto", "cost center", "cost centre", "department"],
  capitalizable: ["capitalizzabile", "capitalizable"],
};

const plain = (s: string) =>
  s
    .toLowerCase()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/[^a-z0-9]+/g, " ")
    .trim();

export type ColumnMap = Record<string, CostField>;

/** Toglie le righe sopra le intestazioni (un titolo, il nome della società): le intestazioni sono la riga che ha più nomi noti. */
export function dropTitleRows(rows: string[][]): { rows: string[][]; skipped: number } {
  const known = (r: string[]) => Object.keys(guessColumns(r)).length;
  const first = rows.findIndex((r) => r.some((c) => c.trim()));
  if (first < 0) return { rows: [], skipped: 0 };
  let at = first;
  for (let i = first; i < Math.min(rows.length, first + 15); i++) if (known(rows[i]) > known(rows[at])) at = i;
  const [header, ...body] = rows.slice(at);
  return { rows: [header.map((c) => c.trim()), ...body], skipped: at };
}

/** Propone il campo di ogni colonna: prima ciò che la persona aveva scelto l'altra volta, poi il nome. Un campo si usa una volta sola. */
export function guessColumns(header: string[], remembered: Record<string, string> = {}): ColumnMap {
  const out: ColumnMap = {};
  const used = new Set<string>();
  const take = (column: string, field: string | undefined) => {
    if (!field || used.has(field) || out[column] || !(COST_FIELDS as readonly string[]).includes(field)) return;
    out[column] = field as CostField;
    used.add(field);
  };
  for (const c of header) take(c, remembered[plain(c)]);
  // Il nome più preciso vince: «Data documento» prima di «Data».
  const rank = (c: string, f: CostField) => NAMES[f].indexOf(plain(c));
  for (const f of COST_FIELDS) {
    const best = header.filter((c) => c && rank(c, f) >= 0 && !out[c] && remembered[plain(c)] === undefined);
    best.sort((a, b) => rank(a, f) - rank(b, f));
    if (best[0]) take(best[0], f);
  }
  return out;
}

/** Ciò che si ricorda per la prossima volta: anche le colonne che non si importano. */
export function rememberColumns(header: string[], map: ColumnMap): Record<string, string> {
  return Object.fromEntries(header.filter(Boolean).map((c) => [plain(c), map[c] ?? ""]));
}

/** Il formato delle date, letto dalle date stesse. */
export function dateFormat(values: string[]): string {
  const v = values.map((x) => x.trim()).filter(Boolean);
  if (v.some((x) => /^\d{4}-\d{1,2}-\d{1,2}$/.test(x))) return "AAAA-MM-GG";
  if (v.some((x) => /^\d{1,2}\.\d{1,2}\.\d{4}$/.test(x))) return "GG.MM.AAAA";
  if (v.some((x) => /^\d{1,2}-\d{1,2}-\d{4}$/.test(x))) return "GG-MM-AAAA";
  // Giorno e mese scambiati solo se il file lo dimostra: un secondo numero oltre il 12.
  const parts = v.map((x) => /^(\d{1,2})\/(\d{1,2})\/\d{4}$/.exec(x)).filter((m) => m !== null);
  if (parts.some((m) => Number(m[2]) > 12) && !parts.some((m) => Number(m[1]) > 12)) return "MM/GG/AAAA";
  return "GG/MM/AAAA";
}

/** «5/3/2027» diventa «05/03/2027»: il server vuole due cifre. */
const padDate = (v: string) => v.trim().replace(/(^|[/.-])(\d)(?=[/.-]|$)/g, "$10$2");

/** L'importo in una forma sola; se non si legge resta com'è, e il server lo segnala sulla sua riga. */
function amountCell(v: string): string {
  // Le celle numeriche di Excel hanno il punto decimale e a volte una coda di arrotondamento.
  if (/^-?\d+\.\d{4,}$/.test(v.trim())) return Number(v).toFixed(2);
  const cents = parseAmount(v);
  return cents == null ? v : (cents / 100).toFixed(2);
}

const quote = (v: string) => (/[";\r\n]/.test(v) ? `"${v.replaceAll('"', '""')}"` : v);

/** Il file pronto per il server: una colonna per campo, con i nomi dei campi, e la mappatura che li descrive. */
export function costCsv(rows: string[][], map: ColumnMap, defaultCategory: string) {
  const defaults: Record<string, string> = defaultCategory ? { category: defaultCategory } : {};
  const [header = [], ...body] = rows;
  const cols = header.flatMap((c, i) => (map[c] && header.indexOf(c) === i ? [{ i, field: map[c] }] : []));
  const dateCol = cols.find((c) => c.field === "entry_date")?.i ?? -1;
  const lines = body.map((r) =>
    cols
      .map(({ i, field }) => {
        const v = (r[i] ?? "").trim();
        return quote(field === "amount" ? amountCell(v) : field === "entry_date" ? padDate(v) : v);
      })
      .join(";"),
  );
  return {
    csv: [cols.map((c) => c.field).join(";"), ...lines].join("\n") + "\n",
    mapping: {
      columns: Object.fromEntries(cols.map((c) => [c.field, c.field])),
      delimiter: ";",
      decimal: ".",
      date_format: dateFormat(body.map((r) => r[dateCol] ?? "")),
      defaults,
    },
  };
}

/** Le colonne che mancano perché il file si possa importare. */
export function missingFields(map: ColumnMap): CostField[] {
  const has = new Set<string>(Object.values(map));
  const out: CostField[] = [];
  if (!has.has("entry_date")) out.push("entry_date");
  if (!has.has("amount")) out.push("amount");
  if (!has.has("element") && !has.has("order")) out.push("element");
  return out;
}
