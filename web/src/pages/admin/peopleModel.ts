// Che cosa può fare una persona, detto a parole. Funzioni pure.
import type { AdminMember } from "../../api/adminApi";
import type { DutyCoverage } from "../../lib/whoDoesWhat";

/** Valore del filtro dei gruppi per chi non è in nessun gruppo. */
export const NO_GROUP = "none";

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
