import type { SimulatePerson } from "../../api/impersonationApi";
import { tr, type Key } from "../../i18n/core";
import { bodyNameKey, profileNameKey } from "../todo/TodoRole";

type Body = { name: string; role: "chair" | "secretary" | "member" };

/**
 * I profili della persona in parole («Project manager, Team»). Chi siede in un organo ha il nome
 * dell'organo e il suo posto («Segretario di «Comitato investimenti»»), come in «Da fare».
 */
export function profileNames(profiles: string[], bodies: Body[]): string[] {
  return profiles.flatMap((p) => {
    if (p === "committee") return bodies.map((b) => tr(bodyNameKey(b.role), { body: b.name }));
    const k = profileNameKey(p);
    return k ? [tr(k)] : [];
  });
}

/** Il nome di un profilo senza la persona, per il filtro («Organi» per chi siede in un organo). */
export function profileLabel(profile: string): string | null {
  if (profile === "committee") return tr("impersonate.card.bodies");
  const k = profileNameKey(profile);
  return k ? tr(k) : null;
}

export function typeLabel(type: string): string {
  const known = ["standard", "requester", "service", "supplier"];
  return known.includes(type) ? tr(`impersonate.type.${type}` as Key) : type;
}

/** Una riga di ciò che la persona è: i profili, o il tipo di accesso per chi non ne ha. */
export function summary(p: SimulatePerson): string {
  const names = profileNames(p.profiles, p.bodies);
  if (p.supplier) return tr("impersonate.summary.supplier", { supplier: p.supplier });
  return names.length > 0 ? names.join(", ") : typeLabel(p.member_type);
}
