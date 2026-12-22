// Le schede di Configurazione → Vulnerabilità (pages/vulnerabilities/VulnerabilityConfig.tsx), qui a parte perché
// le usa anche il router (che carica la pagina solo quando serve).

/** Le schede, nell'ordine; la prima è quella che si apre senza scelta. */
export const SCHEDE_VULN = ["deadlines", "exceptions", "fixes", "actions", "renovate", "history"] as const;
export type VulnCard = (typeof SCHEDE_VULN)[number];
