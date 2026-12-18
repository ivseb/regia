// I prefissi trasversali rimangono in app. Qui vanno solo gruppi usati dalle rispettive
// pagine lazy. Il generatore applica lo stesso criterio a tutte le lingue.
export function packFor(key: string) {
  if (
    /^(auth|marchio|common|altro\.select|errors\.(auth|internal|db|request|kind))\./.test(key) ||
    /^(errors\.(network|unknown|internal|validation|detailSuffix)|accordatura\.c\.login\.dimenticata)$/.test(key)
  )
    return "public";
  if (/^(altro\.(github|gitlab|gitea)|configurazione\.webhooks)\./.test(key)) return "integrations";
  if (key.startsWith("governance.privacy.")) return "privacy";
  if (key.startsWith("altro.import.")) return "imports";
  if (key.startsWith("knowledge.editor.")) return "editor";
  return "app";
}

export type Pack = ReturnType<typeof packFor>;
