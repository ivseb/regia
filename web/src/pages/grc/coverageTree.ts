import type { CoverageItem } from "../../api/grcApi";

const TO_FIX = new Set<string>(["no_control", "no_evidence", "partial"]);

/** Le voci del catalogo da mostrare. Con «solo da sistemare» un titolo resta solo se sotto ha qualcosa da sistemare. */
export function coverageShown(items: CoverageItem[], onlyToFix: boolean): CoverageItem[] {
  if (!onlyToFix) return items;
  const byRef = new Map(items.map((it) => [it.ref, it]));
  const keep = new Set<string>();
  for (const it of items) {
    if (!it.assessable || !TO_FIX.has(it.status)) continue;
    // Si risale fino alla radice; una voce già tenuta ha già i suoi titoli, e chiude anche un giro di genitori sbagliato.
    for (let up: CoverageItem | undefined = it; up && !keep.has(up.id); up = byRef.get(up.parent)) keep.add(up.id);
  }
  return items.filter((it) => keep.has(it.id));
}
