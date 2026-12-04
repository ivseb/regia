// Blocchi per fase dei campi (internal/engine/fields_blocchi.go): ogni campo ha un «modificabile fino a»
// (una fase); dopo è bloccato per tutti e si cambia solo riportando l'elemento indietro con «Correggi la
// fase». I dati dei moduli (stima, obbligo normativo, driver… della richiesta) hanno i loro blocchi,
// consigliati dal processo di partenza: alle organizzazioni nate prima arrivano come proposta.
import { ApiError, call } from "./api";

const q = encodeURIComponent;

/** Un blocco in vigore su un campo dell'elemento. */
export type FieldLock = {
  key: string;
  name: string;
  /** La fase in cui si trova l'elemento. */
  phase: string;
  /** La fase fino a cui il campo si modifica: quella in cui riportarlo. */
  until: string;
  /** Il blocco vale solo per chi ha aperto l'elemento. */
  requester?: boolean;
  /** Campo personalizzato (altrimenti un dato del modulo). */
  field?: boolean;
  /** Chi guarda amministra l'organizzazione: lo modifica lo stesso, d'ufficio (engine/ufficio.go). */
  by_admin?: boolean;
};

/** Il «modificabile fino a» di un campo o di un dato del tipo. */
export type TypeLockItem = {
  key: string;
  name: string;
  kind: "field" | "data";
  until: string;
  default?: string;
  requester?: boolean;
  problem?: string;
};

export type TypeLocks = {
  type: { key: string; name: string };
  phases: string[];
  mode: "" | "proposed" | "dismissed" | "configured";
  can_edit: boolean;
  items: TypeLockItem[];
  proposal: TypeLockItem[];
};

export const blocchiApi = {
  type: (typeKey: string) => call<TypeLocks>("GET", `/types/${q(typeKey)}/locks`),
  set: (typeKey: string, key: string, until: string) => call<TypeLocks>("PUT", `/types/${q(typeKey)}/locks/${q(key)}`, { until }),
  decide: (typeKey: string, accept: boolean) => call<TypeLocks>("POST", `/types/${q(typeKey)}/locks/proposal`, { accept }),
  element: (ref: string) => call<{ locks: Record<string, FieldLock>; proposal: TypeLockItem[] }>("GET", `/elements/${q(ref)}/locks`),
};

export const blocchiKeys = {
  type: (typeKey: string) => ["blocchi", typeKey] as const,
  element: (ref: string) => ["element", ref, "blocchi"] as const,
};

/** Il rifiuto del server per un campo bloccato, come blocco da mostrare (null se l'errore è un altro). */
export function lockFromError(err: unknown): (FieldLock & { elementKey?: string; remedy?: string }) | null {
  if (!(err instanceof ApiError) || (err.code !== "validation.field_locked" && err.code !== "validation.field_locked_requester")) return null;
  const p = err.params ?? {};
  return {
    key: err.field ?? "",
    name: String(p.field ?? ""),
    phase: String(p.phase ?? ""),
    until: String(p.until ?? ""),
    requester: err.code === "validation.field_locked_requester",
    elementKey: p.key != null ? String(p.key) : undefined,
    remedy: p.remedy != null ? String(p.remedy) : undefined,
  };
}
