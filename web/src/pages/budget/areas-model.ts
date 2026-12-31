// La tabella delle aree, senza interfaccia: righe dall'organigramma e dagli importi già dati, somme, righe incollate da un
// foglio e che cosa inviare al server.
import type { AllocationNode, AreaAmountInput, BudgetPeriod, OrgUnitNode } from "../../api";
import type { Fund } from "../../api/fundsApi";
import { amountText, parseAmount } from "../../lib/money.ts";

/** Una riga: un'unità dell'organigramma, con il suo stanziamento se c'è già. */
export type AreaRow = {
  unit: string;
  node: string | null;
  name: string;
  manager: string | null;
  depth: number;
  /** La riga da cui prende i soldi; null se li prende dal budget dell'anno. */
  parent: string | null;
  saved: number;
  nature: "" | "capex" | "opex";
};

export type AreaTexts = Record<string, string>;

/**
 * Le righe nell'ordine dell'organigramma. Chi ha già un importo resta sotto chi glielo ha dato, anche se l'organigramma è
 * cambiato: i soldi non si spostano da soli. Con `under` restano solo le unità sotto quella indicata. L'unica società in
 * cima, senza un suo importo, non si mostra: il suo budget è quello dell'anno.
 */
export function areaRows(units: OrgUnitNode[], nodes: AllocationNode[], under?: string): AreaRow[] {
  const byUnit = new Map<string, AllocationNode>();
  for (const n of nodes) if (n.org_unit_id && !n.archived && !byUnit.has(n.org_unit_id)) byUnit.set(n.org_unit_id, n);
  const unitOfNode = new Map(nodes.map((n) => [n.id, n.org_unit_id]));
  const byId = new Map(units.map((u) => [u.id, u]));
  const live = units.filter((u) => !u.archived && (u.kind !== "program" || byUnit.has(u.id)));
  const tops = live.filter((u) => !u.parent_id);
  const companies = tops.filter((u) => u.kind === "company");
  const whole = companies.length === 1 ? companies[0] : tops.length === 1 ? tops[0] : undefined;
  const onlyTop = !under && whole && live.length > 1 && !byUnit.has(whole.id) ? whole.id : null;
  const shown = new Set(live.filter((u) => u.id !== onlyTop).map((u) => u.id));
  const parentOf = (u: OrgUnitNode): string | null => {
    const n = byUnit.get(u.id);
    if (n?.parent_id) return unitOfNode.get(n.parent_id) ?? null;
    let p = u.parent_id;
    while (p && !shown.has(p)) p = byId.get(p)?.parent_id ?? null;
    return p;
  };
  const children = new Map<string | null, OrgUnitNode[]>();
  for (const u of live) {
    if (!shown.has(u.id)) continue;
    const p = parentOf(u);
    children.set(p, [...(children.get(p) ?? []), u]);
  }
  const out: AreaRow[] = [];
  const visit = (parent: string | null, depth: number) => {
    for (const u of children.get(parent) ?? []) {
      const n = byUnit.get(u.id);
      out.push({
        unit: u.id,
        node: n?.id ?? null,
        name: u.name,
        manager: u.manager_name,
        depth,
        parent,
        saved: n?.allocated_cents ?? 0,
        nature: n?.nature ?? "",
      });
      visit(u.id, depth + 1);
    }
  };
  visit(under ?? null, 0);
  return out;
}

/** Le aree e i fondi a cui si toglie più della soglia degli spostamenti: di solito lo decide un altro. */
export function bigCuts(
  rows: { unit: string; name: string; saved: number }[],
  amount: (unit: string) => number,
  threshold: number | null | undefined,
): string[] {
  if (threshold == null) return [];
  return rows.filter((r) => r.saved > 0 && r.saved - amount(r.unit) > threshold).map((r) => r.name);
}

/**
 * I testi dei campi com'erano salvati: vuoto dove non c'è un importo e dove è solo la somma delle righe sotto, che così
 * continua a seguirle quando cambiano.
 */
export function savedTexts(rows: AreaRow[]): AreaTexts {
  const below = new Map<string, number>();
  for (const r of rows) if (r.parent) below.set(r.parent, (below.get(r.parent) ?? 0) + r.saved);
  return Object.fromEntries(
    rows.map((r) => [r.unit, r.saved && r.saved !== below.get(r.unit) ? amountText(r.saved) : ""]),
  );
}

export type AreaSums = {
  amount: Map<string, number>;
  /** Quanto resta da dividere sotto una riga (negativo: di troppo); solo per le righe che hanno altre righe sotto. */
  left: Map<string, number>;
  unreadable: string[];
  /** La somma delle righe in cima. */
  total: number;
};

/** L'importo di ogni riga: quello scritto oppure, se il campo è vuoto, la somma delle righe sotto. */
export function areaSums(rows: AreaRow[], texts: AreaTexts): AreaSums {
  const amount = new Map<string, number>();
  const left = new Map<string, number>();
  const below = new Map<string, number>();
  const unreadable: string[] = [];
  let total = 0;
  // Dal basso: quando si arriva a una riga, quelle sotto sono già sommate.
  for (const r of [...rows].reverse()) {
    const text = (texts[r.unit] ?? "").trim();
    const typed = text === "" ? null : parseAmount(text);
    if (text !== "" && (typed == null || typed < 0)) unreadable.push(r.unit);
    const sum = below.get(r.unit);
    const mine = typed ?? sum ?? 0;
    amount.set(r.unit, mine);
    if (sum !== undefined || rows.some((x) => x.parent === r.unit)) left.set(r.unit, mine - (sum ?? 0));
    if (r.parent) below.set(r.parent, (below.get(r.parent) ?? 0) + mine);
    else total += mine;
  }
  return { amount, left, unreadable, total };
}

/** Le righe da inviare: quelle con un importo o un tipo di spesa diverso da quello salvato. */
export function areaChanges(
  rows: AreaRow[],
  sums: AreaSums,
  natures: Record<string, string> | null,
): AreaAmountInput[] {
  return rows.flatMap((r) => {
    const amount_cents = sums.amount.get(r.unit) ?? 0;
    const nature = natures ? (natures[r.unit] ?? "") : r.nature;
    if (amount_cents === r.saved && nature === r.nature) return [];
    return [{ allocation_id: r.node ?? "", org_unit_id: r.unit, amount_cents, nature: nature as AreaRow["nature"] }];
  });
}

/** Gli importi dei fondi, accanto a quelli delle aree: la somma, che cosa inviare e se qualcosa non si legge. */
export function fundAmounts(funds: Fund[], texts: AreaTexts) {
  const typed = funds.map((f) => ({ fund: f, cents: texts[f.id]?.trim() ? parseAmount(texts[f.id]) : 0 }));
  return {
    total: typed.reduce((sum, x) => sum + (x.cents ?? 0), 0),
    unreadable: typed.some((x) => x.cents == null || x.cents < 0),
    changes: typed.flatMap(({ fund, cents }): AreaAmountInput[] =>
      cents == null || cents === fund.amount_cents
        ? []
        : [{ allocation_id: "", org_unit_id: "", fund_id: fund.id, amount_cents: cents, nature: "" }],
    ),
  };
}

const plain = (s: string) => s.trim().toLowerCase().replace(/\s+/g, " ");

/** Due colonne copiate da un foglio, area o fondo e importo. Un nome che compare in più righe non si indovina. */
export function readPasted(
  text: string,
  rows: { unit: string; name: string }[],
): { found: AreaTexts; unknown: string[] } {
  const found: AreaTexts = {};
  const unknown: string[] = [];
  for (const line of text.split(/\r?\n/)) {
    if (!line.trim()) continue;
    const cells = line.split(/\t|;/).map((c) => c.trim());
    const match = rows.filter((r) => plain(r.name) === plain(cells[0]));
    const cents = parseAmount(cells.slice(1).find((c) => c !== "") ?? "");
    if (match.length === 1 && cents != null && cents >= 0) found[match[0].unit] = amountText(cents);
    else unknown.push(cells[0] || line.trim());
  }
  return { found, unknown };
}

/** Più righe incollate in un campo: riempiono quello e i successivi. Una riga sola si incolla come sempre (null). */
export function pasteDown(text: string, rows: AreaRow[], from: string): AreaTexts | null {
  const lines = text.replace(/\r?\n$/, "").split(/\r?\n/);
  if (lines.length < 2) return null;
  const start = rows.findIndex((r) => r.unit === from);
  const out: AreaTexts = {};
  lines.forEach((line, i) => {
    const row = rows[start + i];
    if (row) out[row.unit] = (line.split("\t").pop() ?? "").trim();
  });
  return out;
}

/** Il periodo appena prima, da cui ripartire. */
export function previousPeriod(periods: BudgetPeriod[], current: BudgetPeriod): BudgetPeriod | undefined {
  return periods
    .filter((p) => p.end_date < current.start_date)
    .sort((a, b) => a.end_date.localeCompare(b.end_date))
    .at(-1);
}
