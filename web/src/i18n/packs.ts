// I prefissi trasversali rimangono in app. Qui vanno solo gruppi usati dalle rispettive
// pagine lazy. Il generatore applica lo stesso criterio a tutte le lingue.
export function packFor(key: string) {
  if (
    /^(auth|brand|common|entityPicker|errors\.(auth|internal|db|request|kind))\./.test(key) ||
    /^errors\.(network|unknown|internal|validation|detailSuffix)$/.test(key)
  )
    return "public";
  // github.app e gitea.operazioni servono anche fuori dalle pagine delle integrazioni.
  if (/^(github\.(?!app\.)|gitlab\.|gitea\.(?!operazioni\.)|settings\.webhooks\.)/.test(key)) return "integrations";
  if (key.startsWith("governance.privacy.")) return "privacy";
  if (key.startsWith("import.") && !key.startsWith("import.ore.")) return "imports";
  if (key.startsWith("knowledge.editor.")) return "editor";
  return "app";
}

export type Pack = ReturnType<typeof packFor>;
