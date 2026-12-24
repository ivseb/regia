import type { FactInfo } from "../../api";
import type { CondGroups } from "../../configHub/groups";

/**
 * I valori scritti a mano che il dato non può avere: la riga non sarà mai vera e chi configura non se ne
 * accorge, perché si salva e si pubblica lo stesso. Solo per i dati con un elenco di valori noto; gli altri
 * modi di scrivere un valore che il server riconosce («critica» per «critical») vanno bene.
 */
export function unknownValues(
  groups: CondGroups,
  facts: FactInfo[],
  extra?: Record<string, string[]>,
): { fact: string; value: string; known: string[] }[] {
  const out: { fact: string; value: string; known: string[] }[] = [];
  for (const g of groups)
    for (const r of g) {
      if (r.op !== "is" && r.op !== "isnot") continue;
      const info = facts.find((f) => f.key === r.fact);
      if (info?.openValues) continue;
      const known = [...(info?.values ?? []), ...(extra?.[r.fact] ?? [])];
      if (known.length === 0) continue;
      const low = new Set([...known, ...(info?.aliases ?? [])].map((k) => k.toLowerCase()));
      for (const v of r.values)
        if (v.trim() && !low.has(v.trim().toLowerCase())) out.push({ fact: r.fact, value: v.trim(), known });
    }
  return out;
}
