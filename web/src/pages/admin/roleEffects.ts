// Chi perde che cosa togliendo una persona da un gruppo, un incarico da un ruolo, o eliminando il ruolo: le frasi delle
// conferme, senza interfaccia.
import type { AdminGroup, AdminRole, Holder, RoleReach } from "../../api/adminApi";
import { tr } from "../../i18n/core.ts";

const names = (list: { name: string }[]) => list.map((x) => `«${x.name}»`).join(", ");

/** I ruoli che la persona ha grazie al gruppo. */
export function leaveGroupEffects(group: Pick<AdminGroup, "roles">, person: string): string[] {
  const roles = group.roles;
  return roles.length === 0
    ? []
    : [tr("settings.roleEffects.leaveGroup", { count: roles.length, name: person, roles: names(roles) })];
}

/** Togliere il ruolo a una persona, che può averlo ancora da un gruppo. */
export function unassignPersonEffects(role: Pick<AdminRole, "name" | "groups">, person: Holder, groups: AdminGroup[]) {
  const still = groups.filter(
    (g) => role.groups.some((h) => h.id === g.id) && g.members.some((m) => m.id === person.id),
  );
  return still.length === 0
    ? []
    : [tr("settings.roleEffects.stillFromGroup", { name: person.name, groups: names(still) })];
}

/** Togliere il ruolo a un gruppo: quante persone ne fanno parte e non ce l'hanno anche a nome loro. */
export function unassignGroupEffects(
  role: Pick<AdminRole, "name" | "members" | "groups">,
  groupId: string,
  groups: AdminGroup[],
) {
  const group = groups.find((g) => g.id === groupId);
  if (!group) return [];
  const others = groups.filter((g) => g.id !== groupId && role.groups.some((h) => h.id === g.id));
  const keep = new Set([...role.members, ...others.flatMap((g) => g.members)].map((m) => m.id));
  const losing = group.members.filter((m) => !keep.has(m.id)).length;
  return losing === 0 ? [] : [tr("settings.roleEffects.groupLoses", { count: losing, role: role.name })];
}

export function deleteRoleEffects(reach: RoleReach): string[] {
  const out = [
    reach.people === 0 ? tr("settings.roleEffects.nobody") : tr("settings.roleEffects.people", { count: reach.people }),
  ];
  if (reach.units.length > 0)
    out.push(
      tr("settings.roleEffects.units", {
        count: reach.units.length,
        names: names(reach.units.map((name) => ({ name }))),
      }),
    );
  return out;
}
