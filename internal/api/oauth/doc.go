// Package oauth serve OAuth per le app collegate (MCP): registrazione del client, autorizzazione con consenso e
// scambio dei token (/api/v1/auth/oauth), i consensi della persona (/api/v1/me/oauth-grants) e le
// impostazioni (/api/v1/ai/mcp-oauth, /api/v1/platform/oauth). Le rotte del protocollo sono pubbliche
// per necessità, quelle di configurazione passano da tenant.admin o dall'amministratore di
// piattaforma. La logica è in internal/platform/auth.
package oauth
