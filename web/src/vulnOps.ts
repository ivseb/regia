// Regole pure delle operazioni fuori produzione (DevSecOps, passo 4; pages/vulnerabilities/Operations.tsx
// e AllowedActions.tsx): il gruppo di uno stato, se e come mostrare il pulsante di un'azione,
// gli SHA da approvare, i limiti validi. Le chiamate all'API stanno in vulnOpsApi.ts.
// Niente import: le prove (web/test/vulnOps.test.ts) le usano così come sono.

export type OpKind =
  | "rescan"
  | "prepare_fix"
  | "renovate"
  | "rerun"
  | "rebuild_image"
  | "close_update"
  | "merge_update"
  | "prepare_release"
  | "remove_environment";
export type OpStatus = "checking" | "running" | "succeeded" | "failed" | "blocked" | "rejected";
export type OpGroup = "active" | "succeeded" | "failed" | "stopped";
/** Lo stato di un'azione per un servizio, come lo dice il server (GET …/ops/availability). */
export type OpAvailability = "ready" | "none" | "read_only" | "unapproved" | "blocked" | "forbidden" | "closed";
/** Lo stato di un'azione del catalogo. */
export type ActionState = "ready" | "read_only" | "unapproved" | "blocked" | "disabled";

export const OP_KINDS: OpKind[] = [
  "rescan",
  "prepare_fix",
  "renovate",
  "rerun",
  "rebuild_image",
  "close_update",
  "merge_update",
  "prepare_release",
  "remove_environment",
];

/** Il gruppo di uno stato, come i filtri della cronologia: in corso, riuscite, fallite, fermate. */
export function gruppoStato(s: string): OpGroup {
  if (s === "checking" || s === "running") return "active";
  if (s === "succeeded") return "succeeded";
  if (s === "failed") return "failed";
  return "stopped";
}

/** Il pulsante di un'azione: nascosto, spento con il motivo (una chiave di testo) o acceso. */
export type Pulsante =
  { show: false } | { show: true; enabled: true } | { show: true; enabled: false; reason: OpAvailability };

/**
 * Come mostrare il pulsante di un'azione per un servizio: con la vulnerabilità già chiusa (o uno
 * stato che non si conosce) non c'è; senza credenziale, senza approvazione, con il file cambiato
 * o senza permesso c'è ma è spento, con il motivo. Senza nessuna azione nel catalogo («none») sta
 * nascosto, a meno che il chiamante non chieda di mostrarlo spento (senzaAzioneSpento): la
 * correzione di una vulnerabilità deve dire perché non si può preparare e dove si sblocca.
 */
export function pulsante(state: string | null | undefined, opts: { senzaAzioneSpento?: boolean } = {}): Pulsante {
  switch (state) {
    case "ready":
      return { show: true, enabled: true };
    case "read_only":
    case "unapproved":
    case "blocked":
    case "forbidden":
      return { show: true, enabled: false, reason: state };
    case "none":
      return opts.senzaAzioneSpento ? { show: true, enabled: false, reason: "none" } : { show: false };
    default:
      return { show: false };
  }
}

/**
 * Dove si sblocca un pulsante spento: «prepara» (la pagina «Prepara le vulnerabilità», che dice per
 * applicazione cosa manca), «azioni» (la scheda delle azioni consentite, dove la sicurezza approva
 * il workflow) o nessun posto (il permesso lo decide il team o la sicurezza, non una pagina).
 */
export function doveSbloccare(reason: OpAvailability): "prepara" | "azioni" | null {
  switch (reason) {
    case "none":
    case "read_only":
      return "prepara";
    case "unapproved":
    case "blocked":
      return "azioni";
    default:
      return null;
  }
}

const PESO_AZIONE: Record<string, number> = { ready: 4, blocked: 3, unapproved: 2, read_only: 1 };

/**
 * Lo stato migliore fra le azioni attive di un tipo nel catalogo, per i pulsanti delle righe
 * (che non chiedono al server servizio per servizio): «none» se non ce n'è nessuna. Un'azione
 * «blocked» ha il file cambiato solo su alcuni servizi: il pulsante resta acceso e il controllo
 * vero lo fa il server al momento della richiesta.
 */
export function statoDelTipo(
  items: { kind: string; state: string; enabled: boolean }[] | null | undefined,
  kind: string,
): OpAvailability {
  let best = "";
  for (const a of items ?? []) {
    if (a.kind !== kind || !a.enabled) continue;
    if ((PESO_AZIONE[a.state] ?? 0) > (PESO_AZIONE[best] ?? 0)) best = a.state;
  }
  if (best === "blocked") return "ready";
  return (best || "none") as OpAvailability;
}

/** I primi 12 caratteri di uno SHA, per leggerlo; vuoto se manca. */
export function shaBreve(sha: string | null | undefined): string {
  return (sha ?? "").slice(0, 12);
}

/**
 * Gli SHA visti dalla verifica e non ancora approvati, con i servizi dove stanno, nell'ordine in
 * cui compaiono. I file con un errore di lettura non contano.
 */
export function daApprovare(
  files: { sha: string; service: string; error?: string }[] | null | undefined,
  approved: { sha: string }[] | null | undefined,
): { sha: string; services: string[] }[] {
  const ok = new Set((approved ?? []).map((a) => a.sha));
  const out: { sha: string; services: string[] }[] = [];
  for (const f of files ?? []) {
    if (!f.sha || f.error || ok.has(f.sha)) continue;
    const x = out.find((o) => o.sha === f.sha);
    if (x) x.services.push(f.service);
    else out.push({ sha: f.sha, services: [f.service] });
  }
  return out;
}

export type Limiti = { per_service_hour: number; per_tenant_hour: number; window_minutes: number };

/** I campi dei limiti fuori dall'intervallo consentito (come il server): vuoto se vanno bene. */
export function limitiNonValidi(l: Limiti): (keyof Limiti)[] {
  const out: (keyof Limiti)[] = [];
  const fuori = (v: number, min: number, max: number) => !Number.isInteger(v) || v < min || v > max;
  if (fuori(l.per_service_hour, 1, 1000)) out.push("per_service_hour");
  if (fuori(l.per_tenant_hour, 1, 10000)) out.push("per_tenant_hour");
  if (fuori(l.window_minutes, 0, 1440)) out.push("window_minutes");
  return out;
}

/** I dettagli tecnici di un'operazione da mostrare: solo le voci con un valore, nell'ordine dato. */
export function dettagli(op: Record<string, unknown>, keys: string[]): [string, string][] {
  const out: [string, string][] = [];
  for (const k of keys) {
    const v = op[k];
    if (v === null || v === undefined || v === "") continue;
    out.push([k, String(v)]);
  }
  return out;
}
