// Che cosa succede archiviando un'unità o togliendone una persona: le frasi delle conferme, senza interfaccia.
import type { OrgMember, OrgUnitNode, UnitContents } from "../../api";
import { tr } from "../../i18n/core.ts";

/** Perché l'unità non si può archiviare, se si sa già: ha unità attive sotto. */
export function archiveBlock(c: UnitContents): string {
  return c.children.length === 0
    ? ""
    : tr("organization.unitEffects.archive.blocked", { count: c.children.length, names: c.children.join(", ") });
}

export function archiveUnitEffects(
  unit: Pick<OrgUnitNode, "members" | "manager_name">,
  c: UnitContents,
  money: (cents: number) => string,
): string[] {
  const out: string[] = [];
  if (unit.members > 0) out.push(tr("organization.unitEffects.archive.people", { count: unit.members }));
  if (unit.manager_name) out.push(tr("organization.unitEffects.archive.manager", { name: unit.manager_name }));
  if (c.open_work > 0) out.push(tr("organization.unitEffects.archive.work", { count: c.open_work }));
  for (const b of c.budgets)
    out.push(tr("organization.unitEffects.archive.budget", { amount: money(b.amount_cents), period: b.period }));
  out.push(tr("organization.unitEffects.archive.restore"));
  return out;
}

/** Togliere chi guida l'unità la lascia senza responsabile; per gli altri non c'è niente da sapere prima. */
export function removePersonEffects(unit: Pick<OrgUnitNode, "name">, m: Pick<OrgMember, "name" | "role">): string[] {
  return m.role === "manager" ? [tr("organization.unitEffects.remove.manager", { name: m.name, unit: unit.name })] : [];
}
