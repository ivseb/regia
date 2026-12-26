// Modello della mappa a riquadri: un riquadro per asset logico con dentro le sue applicazioni, uno per
// quelle che servono a più asset e uno per quelle ancora senza asset. Solo funzioni pure, provate in
// test/landscape.test.ts: la pagina disegna ciò che qui è già deciso.
import type { EdgeType, Graph, GraphNode, LandscapeApp } from "../../api/eaApi";
import { reach, type Adjacency, type Pos } from "./graphModel.ts";

export const CARD_W = 196;
export const CARD_H = 70;
const GAP = 14;
const PAD = 16;
const HEAD = 46;
/** Spazio tra un riquadro e l'altro: abbastanza perché le frecce si leggano. */
const BOX_GAP = 60;
const COLUMN_GAP = 104;

/** Il riquadro delle applicazioni in comune e quello delle applicazioni senza asset. */
export const SHARED = "_shared";
export const UNGROUPED = "_ungrouped";
export const EXTERNAL = "_external";
/** Oltre questo numero le applicazioni senza asset si dividono per team: un riquadro solo sarebbe un muro. */
const SPLIT_ABOVE = 30;
/** Oltre questo numero di schede le frecce tutte insieme coprono la mappa: si vedono quelle di ciò che si sceglie. */
export const CROWDED_ABOVE = 150;

export type Box = { id: string; name: string; kind: "asset" | "shared" | "ungrouped" | "external"; apps: GraphNode[] };
export type PlacedBox = Box & { x: number; y: number; w: number; h: number; columns: number };
export type Membership = Map<string, { id: string; relation: string }[]>;

/** A quali asset appartiene ogni applicazione: «è composto da» viene prima di «usa». */
export function membership(graph: Pick<Graph, "nodes" | "edges">): Membership {
  const type = new Map(graph.nodes.map((n) => [n.id, n.type]));
  const out: Membership = new Map();
  for (const e of graph.edges) {
    if (e.type !== "composed_of" && e.type !== "uses") continue;
    if (type.get(e.source) !== "logical_asset" || type.get(e.target) !== "application") continue;
    const l = out.get(e.target) ?? [];
    if (!l.some((x) => x.id === e.source)) l.push({ id: e.source, relation: e.type });
    out.set(e.target, l);
  }
  for (const l of out.values())
    l.sort((a, b) => Number(a.relation === "uses") - Number(b.relation === "uses") || a.id.localeCompare(b.id));
  return out;
}

/**
 * Dove si disegna un'applicazione: nell'asset di cui fa parte; tra quelle in comune se fa parte di più asset.
 * Un asset che la usa soltanto decide il posto solo quando nessuno la comprende.
 */
export function homeOf(memberships: { id: string; relation: string }[] | undefined): string {
  const all = memberships ?? [];
  const own = all.filter((m) => m.relation === "composed_of");
  const from = own.length ? own : all;
  return from.length === 0 ? UNGROUPED : from.length === 1 ? from[0].id : SHARED;
}

/** I riquadri con le applicazioni visibili, nell'ordine dei nomi. Un asset senza applicazioni resta, vuoto. */
export function groupBoxes(
  graph: Pick<Graph, "nodes" | "edges">,
  visible: (n: GraphNode) => boolean,
  names: { shared: string; ungrouped: string; ungroupedOf: (team: string) => string },
  keepEmpty = true,
): Box[] {
  const members = membership(graph);
  const boxes = new Map<string, Box>();
  for (const n of graph.nodes)
    if (n.type === "logical_asset") boxes.set(n.id, { id: n.id, name: n.name, kind: "asset", apps: [] });
  const shared: Box = { id: SHARED, name: names.shared, kind: "shared", apps: [] };
  const alone: Box = { id: UNGROUPED, name: names.ungrouped, kind: "ungrouped", apps: [] };
  for (const n of graph.nodes) {
    if (n.type !== "application" || !visible(n)) continue;
    const home = homeOf(members.get(n.id));
    (home === SHARED ? shared : home === UNGROUPED ? alone : (boxes.get(home) ?? alone)).apps.push(n);
  }
  const list = [...boxes.values()].filter((b) => keepEmpty || b.apps.length > 0);
  for (const b of [...list, shared, alone]) b.apps.sort((a, c) => a.name.localeCompare(c.name));
  list.sort((a, b) => a.name.localeCompare(b.name));
  return [...list, ...(shared.apps.length ? [shared] : []), ...byTeam(alone, names.ungroupedOf)];
}

/** Le applicazioni senza asset: un riquadro finché sono poche, poi uno per team e uno per quelle senza team. */
function byTeam(alone: Box, name: (team: string) => string): Box[] {
  if (alone.apps.length <= SPLIT_ABOVE) return alone.apps.length ? [alone] : [];
  const out = new Map<string, Box>();
  for (const n of alone.apps) {
    const id = n.team_id ? `${UNGROUPED}:${n.team_id}` : UNGROUPED;
    const box = out.get(id) ?? { ...alone, id, name: n.team_id && n.team ? name(n.team) : alone.name, apps: [] };
    box.apps.push(n);
    out.set(id, box);
  }
  return [...out.values()].sort((a, b) => a.name.localeCompare(b.name));
}

function size(b: Pick<Box, "kind" | "apps">): { w: number; h: number; columns: number } {
  const n = b.apps.length;
  const columns = b.kind === "external" || n <= 3 ? 1 : n <= 12 ? 2 : Math.ceil(Math.sqrt(n / 1.6));
  const rows = Math.ceil(n / columns);
  return {
    columns,
    w: columns * CARD_W + (columns - 1) * GAP + 2 * PAD,
    h: HEAD + (rows ? rows * CARD_H + (rows - 1) * GAP + PAD : PAD),
  };
}

/**
 * Riquadri in colonne: le applicazioni in comune stanno in mezzo, perché le frecce arrivano da tutti i lati;
 * gli asset riempiono le colonne accanto; i servizi esterni stanno sotto quelle in comune, o a destra se non ci
 * stanno. Il numero di colonne cresce con la superficie, così un catalogo grande resta largo quanto alto. Su uno
 * schermo stretto la colonna è una sola e si scorre verso il basso.
 */
export function placeBoxes(boxes: Box[], narrow = false): PlacedBox[] {
  const sized = boxes.map((b) => ({ ...b, ...size(narrow ? { ...b, kind: "external" } : b) }));
  if (narrow) {
    let y = 0;
    return sized.map((b) => {
      const placed = { ...b, x: 0, y };
      y += b.h + BOX_GAP / 2;
      return placed;
    });
  }
  const middle = sized.filter((b) => b.kind === "shared");
  const last = sized.filter((b) => b.kind === "external");
  const around = sized.filter((b) => b.kind !== "shared" && b.kind !== "external");
  const area = around.reduce((s, b) => s + (b.w + COLUMN_GAP) * (b.h + BOX_GAP), 0);
  const wide = Math.max(...around.map((b) => b.w), CARD_W) + COLUMN_GAP;
  const count = Math.max(1, Math.min(around.length, Math.round(Math.sqrt(area * 1.6) / wide) || 1));
  const columns: (typeof sized)[] = Array.from({ length: Math.max(count, middle.length ? 2 : 1) }, () => []);
  const heights = columns.map(() => 0);
  // I più alti prima, ognuno nella colonna più corta: colonne di altezza simile.
  for (const b of [...around].sort((a, c) => c.h - a.h || a.name.localeCompare(c.name))) {
    const i = heights.indexOf(Math.min(...heights));
    columns[i].push(b);
    heights[i] += b.h + BOX_GAP;
  }
  const filled = columns.filter((c) => c.length);
  const total = (c: typeof sized) => c.reduce((s, b) => s + b.h, 0) + (c.length - 1) * BOX_GAP;
  const together = [...middle, ...last];
  const fits = middle.length > 0 && total(together) <= Math.max(620, ...filled.map(total));
  if (middle.length) filled.splice(Math.ceil(filled.length / 2), 0, fits ? together : middle);
  if (last.length && !fits) filled.push(last);
  const tallest = Math.max(0, ...filled.map(total));
  const out: PlacedBox[] = [];
  let x = 0;
  for (const c of filled) {
    const w = Math.max(...c.map((b) => b.w));
    let y = (tallest - total(c)) / 2;
    for (const b of c) {
      out.push({ ...b, x: x + (w - b.w) / 2, y });
      y += b.h + BOX_GAP;
    }
    x += w + COLUMN_GAP;
  }
  return out;
}

/** L'angolo in alto a sinistra di ogni scheda, dal posto del suo riquadro. */
export function cardPositions(boxes: PlacedBox[]): Map<string, Pos> {
  const out = new Map<string, Pos>();
  for (const b of boxes)
    b.apps.forEach((a, i) =>
      out.set(a.id, {
        x: b.x + PAD + (i % b.columns) * (CARD_W + GAP),
        y: b.y + HEAD + Math.floor(i / b.columns) * (CARD_H + GAP),
      }),
    );
  return out;
}

/** La curva fra due schede: esce e arriva dal lato che si guarda; in colonna gira all'esterno. */
export function link(a: Pos, b: Pos): string {
  const y1 = a.y + CARD_H / 2;
  const y2 = b.y + CARD_H / 2;
  if (b.x > a.x + CARD_W) {
    const x1 = a.x + CARD_W;
    const c = Math.max(40, (b.x - x1) / 2);
    return `M${x1},${y1}C${x1 + c},${y1} ${b.x - c},${y2} ${b.x},${y2}`;
  }
  if (a.x > b.x + CARD_W) {
    const x2 = b.x + CARD_W;
    const c = Math.max(40, (a.x - x2) / 2);
    return `M${a.x},${y1}C${a.x - c},${y1} ${x2 + c},${y2} ${x2},${y2}`;
  }
  const x1 = a.x + CARD_W;
  const x2 = b.x + CARD_W;
  return `M${x1},${y1}C${x1 + 46},${y1} ${x2 + 46},${y2} ${x2},${y2}`;
}

/** Il nome su due righe al massimo, spezzato tra le parole. */
export function wrapName(name: string, perLine = 24): string[] {
  const lines: string[] = [];
  let line = "";
  for (const word of name.split(/\s+/)) {
    const next = line ? `${line} ${word}` : word;
    if (next.length <= perLine || !line) line = next;
    else {
      lines.push(line);
      line = word;
    }
  }
  if (line) lines.push(line);
  const cut = (s: string) => (s.length > perLine ? `${s.slice(0, perLine - 1)}…` : s);
  if (lines.length <= 2) return lines.map(cut);
  return [cut(lines[0]), cut(`${lines[1]} ${lines.slice(2).join(" ")}`)];
}

/** Un servizio esterno sulla mappa: chi lo usa tra le applicazioni che chi guarda può vedere. */
export type MapExternal = { id: string; name: string; applications: string[] };
/** I servizi esterni hanno un prefisso: i loro identificativi non si confondono con quelli delle applicazioni. */
export const externalId = (id: string) => `ext:${id}`;

/** I servizi esterni come schede di un riquadro a parte; restano solo quelli usati da ciò che si vede. */
export function externalBox(externals: MapExternal[], visible: Set<string>, name: string): Box | null {
  const apps = externals
    .filter((e) => e.applications.some((a) => visible.has(a)))
    .map((e): GraphNode => {
      const id = externalId(e.id);
      return { id, key: "", name: e.name, type: "external", type_name: name, state: "", state_category: "" };
    })
    .sort((a, b) => a.name.localeCompare(b.name));
  return apps.length ? { id: EXTERNAL, name, kind: "external", apps } : null;
}

export type MapLink = { source: string; target: string; external: boolean };

/** Le frecce della mappa: solo le dipendenze, una per coppia anche se i motivi sono più d'uno. */
export function mapLinks(
  graph: Pick<Graph, "edges"> & { edge_types: EdgeType[] },
  externals: MapExternal[],
  shown: Set<string>,
): MapLink[] {
  const dependency = new Set(graph.edge_types.filter((t) => t.category === "dependency").map((t) => t.key));
  const out = new Map<string, MapLink>();
  const add = (source: string, target: string, external: boolean) => {
    if (shown.has(source) && shown.has(target)) out.set(`${source}|${target}`, { source, target, external });
  };
  for (const e of graph.edges) if (dependency.has(e.type)) add(e.source, e.target, false);
  for (const x of externals) for (const a of x.applications) add(a, externalId(x.id), true);
  return [...out.values()];
}

/**
 * Chi risente del fermo di uno o più elementi, con la distanza. Di un servizio esterno risentono per prime le
 * applicazioni che lo usano, poi chi dipende da loro.
 */
export function affected(adj: Adjacency, starts: string[], externals: MapExternal[]): Map<string, number> {
  const out = new Map<string, number>();
  for (const start of starts) {
    const ext = externals.find((x) => externalId(x.id) === start);
    const from = ext ? ext.applications : [start];
    out.set(start, 0);
    for (const f of from)
      for (const [id, level] of reach(adj.dependents, f, 0)) {
        const l = level + (ext ? 1 : 0);
        if ((out.get(id) ?? Infinity) > l) out.set(id, l);
      }
  }
  return out;
}

/** Chi ne risponde: la persona o il gruppo con un ruolo sull'applicazione; altrimenti chi guida il team, o il team. */
export function whoAnswers(node: GraphNode, info: LandscapeApp | undefined): string {
  return info?.owners[0]?.name || info?.team_lead || node.team || "";
}
