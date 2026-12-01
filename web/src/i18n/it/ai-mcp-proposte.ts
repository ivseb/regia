// Proposte scritte da un assistente collegato con il server MCP (ondata E): etichetta nella scheda
// e riga a parte nella resa delle proposte.
// Le chiavi iniziano con «ai.»: vedi docs/sviluppo/testi-e-lingue.md.
import type { Source } from "../types";

export default {
  "ai.origin.mcp": "Dall'assistente (MCP)",
  "ai.origin.mcpTitle": "Scritta dall'assistente collegato con il server MCP, non dal modello di Regia",
  "ai.origin.mcpOnly": "Proposte scritte da un assistente collegato con il server MCP: decidi tu quali creare.",
  "ai.yield.originMcp": "dall'assistente (MCP), senza costo",
} satisfies Source;
