// Etichetta dell'origine di una proposta dell'AI (ondata E): le proposte scritte da un assistente
// collegato con il server MCP (Claude Code, Claude Desktop, un IDE) si riconoscono da quelle del
// modello di Regia. Le altre non hanno etichetta.
import { useT } from "../i18n/react";

export function OriginBadge({ origin }: { origin?: string }) {
  const t = useT();
  if (origin !== "mcp") return null;
  return (
    <span
      className="border border-rule px-1.5 text-[12px] whitespace-nowrap text-muted"
      title={t("ai.origin.mcpTitle")}
      data-testid="origine-mcp"
    >
      {t("ai.origin.mcp")}
    </span>
  );
}
