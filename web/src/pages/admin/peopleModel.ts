// Che cosa può fare una persona, detto a parole, e i filtri dell'elenco delle persone. Funzioni pure.
import type { AdminMember } from "../../api/adminApi";
import type { DutyCoverage } from "../../lib/whoDoesWhat";

/** Valore del filtro dei gruppi per chi non è in nessun gruppo. */
export const NO_GROUP = "none";

/** `system`: i gruppi che comprendono tutti, che per «in nessun gruppo» non contano. */
export type PeopleFilter = { status: string; units: Set<string> | null; group: string; system: Set<string> };

export function matchesFilter(m: AdminMember, f: PeopleFilter): boolean {
  if (f.status && m.status !== f.status) return false;
  if (f.units && !m.units.some((u) => f.units!.has(u.id))) return false;
  if (f.group === NO_GROUP) return !m.groups.some((g) => !f.system.has(g.id));
  return !f.group || m.groups.some((g) => g.id === f.group);
}

/** Chi fa che cosa, per persona: le chiavi delle attività dei moduli accesi. */
export function dutiesByMember(items: DutyCoverage[]): Map<string, string[]> {
  const out = new Map<string, string[]>();
  for (const d of items) if (d.enabled) for (const h of d.holders) out.set(h.id, [...(out.get(h.id) ?? []), d.key]);
  return out;
}

/** Da dove arriva ciò che una persona può fare: i gruppi che le danno un ruolo e se ne ha di dati a lei. */
export function sourcesOf(m: AdminMember): { groups: string[]; direct: boolean } {
  const groups = [...new Set(m.roles.map((r) => r.via_group).filter((g): g is string => !!g))];
  return { groups, direct: m.roles.some((r) => !r.via_group) };
}
