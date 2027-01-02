// L'elenco delle applicazioni: filtri, ordine e gruppi. Solo funzioni pure, provate in test/catalog.test.ts.
import type { Application } from "../../api";
import type { Graph, GraphNode, LandscapeApp } from "../../api/eaApi";
import type { Adjacency } from "./graphModel.ts";
import { membership, whoAnswers } from "./landscapeModel.ts";

export type AssetRef = { id: string; key: string; name: string };
export type CatalogRow = {
  node: GraphNode;
  info?: LandscapeApp;
  assets: AssetRef[];
  /** Con quante altre applicazioni parla e quante la usano; null per chi non legge il grafo. */
  talks: number | null;
  usedBy: number;
  /** Il nome di quella in cui è stata riunita, quando si sa. */
  joinedInto?: string;
};

export const ROW_FILTERS = ["critical", "internet", "personal", "unanswered", "ended", "leaving", "retired"] as const;
export type RowFilter = (typeof ROW_FILTERS)[number];
export const ROW_GROUPS = ["none", "asset", "team", "technology"] as const;
export type RowGroup = (typeof ROW_GROUPS)[number];
export const ROW_ORDERS = ["importance", "used", "name"] as const;
export type RowOrder = (typeof ROW_ORDERS)[number];

const PERSONAL = /\b(personal|special|judicial)\b/;
const WEIGHT: Record<string, number> = { critical: 4, high: 3, medium: 2, low: 1 };

export function graphRows(graph: Graph, info: Map<string, LandscapeApp>, adj: Adjacency): CatalogRow[] {
  const members = membership(graph);
  const byID = new Map(graph.nodes.map((n) => [n.id, n]));
  const apps = (ids: string[] | undefined, self: string) =>
    new Set((ids ?? []).filter((id) => id !== self && byID.get(id)?.type === "application"));
  return graph.nodes
    .filter((n) => n.type === "application")
    .map((node) => {
      const usedBy = apps(adj.dependents.get(node.id), node.id);
      const uses = apps(adj.dependencies.get(node.id), node.id);
      return {
        node,
        info: info.get(node.id),
        assets: (members.get(node.id) ?? []).flatMap((m) => {
          const a = byID.get(m.id);
          return a ? [{ id: a.id, key: a.key, name: a.name }] : [];
        }),
        talks: new Set([...usedBy, ...uses]).size,
        usedBy: usedBy.size,
      };
    });
}

/** La stessa riga per chi non legge il grafo: arriva dall'elenco di ciò che può vedere. */
export function applicationRow(a: Application): CatalogRow {
  const node: GraphNode = {
    id: a.id,
    key: a.key,
    name: a.name,
    type: "application",
    type_name: "",
    state: a.state,
    state_category: a.state_category,
    code: a.code ?? undefined,
    criticality: (a.criticality as GraphNode["criticality"]) ?? undefined,
    dora: a.supports_critical_function,
    team: a.team ?? undefined,
  };
  const info: LandscapeApp = {
    id: a.id,
    summary: a.description,
    data_classification: a.data_classification ?? "",
    origin: a.origin ?? "internal",
    joined: !!a.joined_into,
    team_lead: "",
    exposure: "",
    technologies: [],
    owners: [],
  };
  return {
    node,
    info,
    assets: a.assets.map((name) => ({ id: name, key: "", name })),
    talks: null,
    usedBy: 0,
    joinedInto: a.joined_into_title ?? a.joined_into ?? undefined,
  };
}

export const isRetired = (r: CatalogRow) => r.node.state_category === "done" || !!r.info?.joined;

const TESTS: Record<RowFilter, (r: CatalogRow, today: string) => boolean> = {
  critical: (r) => r.node.criticality === "critical",
  internet: (r) => r.info?.exposure === "internet",
  personal: (r) => PERSONAL.test(r.info?.data_classification ?? ""),
  // Di un'applicazione che chi guarda non può aprire non si sa chi ne risponde: non è una mancanza.
  unanswered: (r) => !!r.info && !whoAnswers(r.node, r.info),
  ended: (r, today) => !!r.info?.technologies.some((t) => t.ends && t.ends < today),
  leaving: (r) => r.node.time === "migrate" || r.node.time === "eliminate",
  retired: isRetired,
};

/** Le righe di un filtro. Quelle fuori uso compaiono solo se le si chiede: negli altri conti non ci sono. */
export function filterRows(rows: CatalogRow[], filter: RowFilter | "", today: string): CatalogRow[] {
  if (filter === "retired") return rows.filter(isRetired);
  const inUse = rows.filter((r) => !isRetired(r));
  return filter ? inUse.filter((r) => TESTS[filter](r, today)) : inUse;
}

/** Si cerca per nome, codice, che cosa fa, persone, asset e tecnologie: ogni parola scritta deve esserci. */
export function searchRows(rows: CatalogRow[], text: string): CatalogRow[] {
  const words = text.toLowerCase().split(/\s+/).filter(Boolean);
  if (words.length === 0) return rows;
  return rows.filter((r) => {
    const all = [
      r.node.name,
      r.node.code,
      r.node.key,
      r.node.team,
      r.info?.summary,
      whoAnswers(r.node, r.info),
      ...r.assets.map((a) => a.name),
      ...(r.info?.technologies ?? []).map((t) => `${t.name} ${t.version}`),
    ]
      .join(" ")
      .toLowerCase();
    return words.every((w) => all.includes(w));
  });
}

export function orderRows(rows: CatalogRow[], order: RowOrder): CatalogRow[] {
  const name = (a: CatalogRow, b: CatalogRow) => a.node.name.localeCompare(b.node.name);
  const weight = (r: CatalogRow) => WEIGHT[r.node.criticality ?? ""] ?? 0;
  return [...rows].sort((a, b) =>
    order === "importance"
      ? weight(b) - weight(a) || name(a, b)
      : order === "used"
        ? b.usedBy - a.usedBy || name(a, b)
        : name(a, b),
  );
}

/** total: quante applicazioni ha il gruppo, anche quando rows ne porta solo una parte. */
export type RowGroupList = { name: string; asset?: AssetRef; rows: CatalogRow[]; total: number };

/** I gruppi in ordine alfabetico, con in fondo chi non ne ha uno. Un'applicazione sta in tutti i suoi gruppi. */
export function groupRows(rows: CatalogRow[], by: RowGroup, none: string): RowGroupList[] {
  if (by === "none") return [{ name: "", rows, total: rows.length }];
  const groups = new Map<string, RowGroupList>();
  const missing: RowGroupList = { name: none, rows: [], total: 0 };
  const add = (id: string, name: string, row: CatalogRow, asset?: AssetRef) => {
    const g = groups.get(id) ?? { name, asset, rows: [], total: 0 };
    g.rows.push(row);
    groups.set(id, g);
  };
  for (const r of rows) {
    if (by === "asset" && r.assets.length) for (const a of r.assets) add(a.id, a.name, r, a);
    else if (by === "team" && r.node.team) add(r.node.team, r.node.team, r);
    else if (by === "technology" && r.info?.technologies.length)
      for (const name of new Set(r.info.technologies.map((t) => t.name))) add(name, name, r);
    else missing.rows.push(r);
  }
  const list = [...groups.values()].sort((a, b) => a.name.localeCompare(b.name));
  const all = missing.rows.length ? [...list, missing] : list;
  return all.map((g) => ({ ...g, total: g.rows.length }));
}

/** I gruppi di una pagina: le righe da `start` contando un gruppo dopo l'altro; un gruppo a cavallo tiene il suo totale. */
export function groupsInPage(groups: RowGroupList[], start: number, size: number): RowGroupList[] {
  let before = 0;
  return groups.flatMap((g) => {
    const rows = g.rows.slice(Math.max(0, start - before), Math.max(0, start + size - before));
    before += g.rows.length;
    return rows.length ? [{ ...g, rows }] : [];
  });
}
