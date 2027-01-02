import type { OrgUnitNode } from "../../api";

export type Branch = { unit: OrgUnitNode; children: Branch[] };

/** L'organigramma da disegnare: le società con le loro divisioni e, a parte, ciò che non sta sotto nessuna. */
export type OrgLayout = { companies: Branch[]; loose: Branch[]; suppliers: number };

/** I fornitori hanno la loro pagina: qui si contano soltanto. */
export function layoutOf(items: OrgUnitNode[]): OrgLayout {
  const own = items.filter((u) => u.kind !== "supplier");
  const roots = branchesOf(own);
  return {
    companies: roots.filter((b) => b.unit.kind === "company"),
    loose: roots.filter((b) => b.unit.kind !== "company"),
    suppliers: items.length - own.length,
  };
}

/** Le unità date, ognuna con sotto le sue; in cima quelle il cui padre non è nell'elenco. */
export function branchesOf(items: OrgUnitNode[]): Branch[] {
  const branches = new Map(items.map((u) => [u.id, { unit: u, children: [] as Branch[] }]));
  const roots: Branch[] = [];
  for (const u of items) (branches.get(u.parent_id ?? "")?.children ?? roots).push(branches.get(u.id)!);
  return roots;
}

export const countBelow = (b: Branch): number => b.children.reduce((n, c) => n + 1 + countBelow(c), 0);

/** Id dell'unità e di tutte quelle sotto. */
export function subtreeIds(items: OrgUnitNode[], id: string): Set<string> {
  const out = new Set([id]);
  // L'elenco è in ordine di visita: un padre viene sempre prima dei suoi figli.
  for (const u of items) if (u.parent_id && out.has(u.parent_id)) out.add(u.id);
  return out;
}

/** Id delle unità sopra quelle date: servono aperte perché le si veda. */
export function ancestorIds(items: OrgUnitNode[], ids: Iterable<string>): Set<string> {
  const parent = new Map(items.map((u) => [u.id, u.parent_id]));
  const out = new Set<string>();
  for (const id of ids) for (let p = parent.get(id); p && !out.has(p); p = parent.get(p)) out.add(p);
  return out;
}

export const missingLead = (u: OrgUnitNode) => !u.archived && u.kind !== "supplier" && !u.manager_id;

/**
 * Le unità da evidenziare: quelle senza responsabile, se è questo che si guarda, altrimenti quelle trovate con la ricerca.
 * Nominato l'ultimo responsabile il pulsante sparisce: da lì vale di nuovo la ricerca.
 */
export function highlighted(items: OrgUnitNode[], onlyMissing: boolean, found: Set<string>): Set<string> {
  const missing = onlyMissing ? items.filter(missingLead).map((u) => u.id) : [];
  return missing.length > 0 ? new Set(missing) : found;
}

/** Unità che contengono il testo nel nome, nel codice o nel responsabile. */
export function matching(items: OrgUnitNode[], text: string): OrgUnitNode[] {
  const query = text.trim().toLowerCase();
  if (query.length < 2) return [];
  return items.filter(
    (u) => u.kind !== "supplier" && [u.name, u.code, u.manager_name].some((s) => s?.toLowerCase().includes(query)),
  );
}
