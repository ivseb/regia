// Le schede di Configurazione → Vulnerabilità (pages/VulnerabilityConfig.tsx), qui a parte perché
// le usa anche il router (che carica la pagina solo quando serve).

/** Le schede, nell'ordine; la prima è quella che si apre senza scelta. */
export const SCHEDE_VULN = ["scadenze", "eccezioni", "correzioni", "azioni", "renovate", "storico"] as const;
export type SchedaVuln = (typeof SCHEDE_VULN)[number];
