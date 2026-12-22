// Azioni d'ufficio dell'amministratore (internal/engine/config/by_admin.go): quando il server risponde
// validation.by_admin_reason, chi amministra sta agendo al posto di qualcuno e serve una motivazione.
// La chiede un dialogo unico (UfficioDialog, montato nel guscio); la chiamata si ripete con
// l'intestazione X-Regia-Reason. Così ogni pagina la ottiene senza un campo proprio.

type Asker = (who: string, action?: string) => Promise<string | null>;
let asker: Asker | null = null;

/** Il guscio registra il dialogo; null lo toglie. */
export function setByAdminAsker(fn: Asker | null) {
  asker = fn;
}

/** Chiede la motivazione (null: chi agisce ha annullato, o nessun dialogo è montato). */
export function askByAdminReason(who: string, action?: string): Promise<string | null> {
  return asker ? asker(who, action) : Promise.resolve(null);
}

export const BY_ADMIN_REASON = "validation.by_admin_reason";
export const REASON_HEADER = "X-Regia-Reason";
