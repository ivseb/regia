import { scopeHeader } from "./lib/scopeContext";
import type { ChangeEffects, Problem } from "./api";
import { askByAdminReason, BY_ADMIN_REASON, REASON_HEADER } from "./lib/byAdmin";
import { CORRECTION_REASON, askCorrection } from "./lib/correction";
import { errorText, tr } from "./i18n/core";
import { withoutField } from "./lib/errorDetail";

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public field?: string,
    public problems?: Problem[],
    // Errori della query: frammento sbagliato (indici UTF-16, come le stringhe JavaScript).
    public span?: { pos: number; end: number },
    // Valori variabili del messaggio (campo `params` del Problem), per la traduzione.
    public params?: Record<string, string | number>,
    // La modifica cambia altro e va confermata (code element.confirm_change): che cosa succede.
    public effects?: ChangeEffects,
  ) {
    // Fuori dall'italiano il messaggio è la traduzione del code; il detail del server resta come riserva.
    // Il nome tecnico del campo davanti al detail («state: …») non si mostra: resta in `field`.
    super(errorText(code, withoutField(message, field), params));
  }
}

/** Codifica un pezzo di percorso o un valore della query (identificativi, chiavi, testi). */
export const q = encodeURIComponent;

/**
 * Query string dai filtri: i valori assenti, vuoti o false non si mandano; true diventa `trueAs`
 * («true» per i filtri che il server legge come booleani, «1» per quelli che legge come flag).
 * Restituisce «?…» o la stringa vuota.
 */
export function queryString(f: Record<string, string | number | boolean | null | undefined>, trueAs = "true"): string {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) {
    if (v === undefined || v === null || v === "" || v === false) continue;
    p.set(k, v === true ? trueAs : String(v));
  }
  const s = p.toString();
  return s ? `?${s}` : "";
}

export async function call<T>(
  method: string,
  path: string,
  body?: unknown,
  reason?: string,
  signal?: AbortSignal,
): Promise<T> {
  // Una scheda in anteprima resta in sola lettura anche se un'altra scheda ne è uscita.
  if (
    typeof document !== "undefined" &&
    document.documentElement?.dataset?.preview === "on" &&
    !["GET", "HEAD", "OPTIONS"].includes(method) &&
    !(method === "DELETE" && path === "/admin/impersonation") &&
    !(method === "POST" && path === "/auth/logout")
  ) {
    throw new ApiError(403, "impersonation.read_only", tr("errors.impersonation.read_only"));
  }
  const form = typeof FormData !== "undefined" && body instanceof FormData;
  const headers: Record<string, string> = body === undefined || form ? {} : { "Content-Type": "application/json" };
  if (method === "GET" && scopeHeader()) headers["X-Regia-Scope"] = scopeHeader();
  if (reason) headers[REASON_HEADER] = encodeURIComponent(reason);
  const res = await fetch(`/api/v1${path}`, {
    method,
    credentials: "same-origin",
    signal,
    headers,
    body: form ? body : body === undefined ? undefined : JSON.stringify(body),
  });
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  // Azione d'ufficio senza motivazione (byAdmin.ts): il dialogo unico la chiede e la chiamata si ripete.
  if (res.status === 422 && data.code === BY_ADMIN_REASON && !reason) {
    const given = await askByAdminReason(String(data.params?.who ?? ""), data.params?.action);
    if (given) return call<T>(method, path, body, given, signal);
  }
  if (res.status === 422 && data.code === CORRECTION_REASON && !reason) {
    const given = await askCorrection(data.params, body);
    if (given) return call<T>(method, path, body, given, signal);
  }
  if (!res.ok)
    throw new ApiError(
      res.status,
      data.code ?? "unknown",
      data.detail ?? res.statusText,
      data.field,
      data.problems,
      typeof data.pos === "number" ? { pos: data.pos, end: data.end } : undefined,
      data.params,
      data.effects,
    );
  // Quattro occhi: la modifica sensibile non è stata applicata ma proposta (202). Il guscio lo dice a chi l'ha fatta.
  if (res.status === 202 && data.proposed === true)
    window.dispatchEvent(new CustomEvent("regia:proposed", { detail: data }));
  return data as T;
}
