// I ruoli di sistema spiegati in una riga (seconda verifica per compiti, ondata B): chi assegna
// un ruolo a una persona deve capire a cosa serve senza aprire l'elenco dei permessi. I ruoli
// per le macchine (token API delle pipeline e dei collettori) stanno a parte: a una persona non
// servono. Le chiavi sono quelle di internal/platform/rbac.
import { lookup } from "../i18n/core";

/** Ruoli pensati per i token API, non per le persone. */
export const MACHINE_ROLES: readonly string[] = ["pipeline", "release_gate", "evidence_collector"];

export function isMachineRole(r: { key: string | null }): boolean {
  return !!r.key && MACHINE_ROLES.includes(r.key);
}

/** La riga che dice a cosa serve il ruolo: quella di sistema tradotta, altrimenti la descrizione del ruolo. */
export function roleDescription(r: { key: string | null; description: string }): string {
  return (r.key ? lookup(`ondata2.b.ruoli.desc.${r.key}`) : undefined) ?? r.description ?? "";
}
