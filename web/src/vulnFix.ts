// Regole pure delle correzioni giudicate (DevSecOps, passo 3; pages/vulnerabilita/Correzioni.tsx):
// a che punto è la firma, i motivi del verdetto in ordine di peso, la copertura persa, i
// controlli del correttore e la tabella della politica compilata tutta.
// Niente import: le prove (web/test/vulnFix.test.ts) le usano così come sono.

export type Livello = "green" | "yellow" | "red";

const RANK: Record<string, number> = { green: 0, yellow: 1, red: 2 };

/** Il peso di un livello: verde 0, giallo 1, rosso 2; un livello sconosciuto o vuoto vale -1. */
export function pesoLivello(l: string | null | undefined): number {
  return RANK[l ?? ""] ?? -1;
}

export type Firma =
  | { kind: "none" } // verde: non serve
  | { kind: "pending"; done: number; needed: number }
  | { kind: "rejected" }
  | { kind: "signed" };

/**
 * A che punto è la firma di una correzione: respinta, da firmare (con le firme raccolte e
 * quelle che servono), firmata (il livello firmato copre il verdetto) o non serve (verde).
 */
export function statoFirma(f: {
  approval: string;
  verdict: string;
  approved_level: string;
  approvals: number;
  approvals_needed: number;
}): Firma {
  if (f.approval === "rejected") return { kind: "rejected" };
  if (f.approval === "pending") {
    const needed = Math.max(1, f.approvals_needed || 1);
    return { kind: "pending", done: Math.min(Math.max(0, f.approvals || 0), needed), needed };
  }
  if (pesoLivello(f.verdict) > 0 && pesoLivello(f.approved_level) >= pesoLivello(f.verdict)) return { kind: "signed" };
  return { kind: "none" };
}

/**
 * I motivi del verdetto divisi in due: quelli che pesano (rossi poi gialli, nell'ordine del
 * server) e quelli solo informativi (verdi). Un livello sconosciuto vale come informativo.
 */
export function motiviInOrdine<T extends { level: string }>(
  reasons: T[] | null | undefined,
): { pesano: T[]; informativi: T[] } {
  const xs = reasons ?? [];
  const pesano = [...xs.filter((r) => r.level === "red"), ...xs.filter((r) => r.level === "yellow")];
  return { pesano, informativi: xs.filter((r) => r.level !== "red" && r.level !== "yellow") };
}

/** Punti di copertura persi (positivi) o guadagnati (negativi), a un decimale; null se manca un dato. */
export function copertura(before: number | null | undefined, after: number | null | undefined): number | null {
  if (before == null || after == null || !Number.isFinite(before) || !Number.isFinite(after)) return null;
  return Math.round((before - after) * 10) / 10;
}

export type Controllo = { name: string; before: string; after: string };

/**
 * I controlli del correttore così come arrivano (un elenco, oppure null): tiene solo le voci
 * con un nome e porta gli esiti mancanti a stringa vuota.
 */
export function controlli(raw: unknown): Controllo[] {
  if (!Array.isArray(raw)) return [];
  const out: Controllo[] = [];
  for (const x of raw) {
    if (!x || typeof x !== "object") continue;
    const o = x as Record<string, unknown>;
    if (typeof o.name !== "string" || !o.name) continue;
    out.push({
      name: o.name,
      before: typeof o.before === "string" ? o.before : "",
      after: typeof o.after === "string" ? o.after : "",
    });
  }
  return out;
}

/** Un controllo peggiorato: riusciva prima e non riesce dopo. */
export function peggiorato(c: Controllo): boolean {
  return c.before === "passed" && c.after === "failed";
}

/** Le caselle vuote o non valide della tabella strada × criticità (come «strada/criticità»). */
export function caselleMancanti(
  matrix: Record<string, Record<string, string>> | null | undefined,
  classes: string[],
  crits: string[],
): string[] {
  const out: string[] = [];
  for (const c of classes) {
    for (const k of crits) {
      if (pesoLivello(matrix?.[c]?.[k]) < 0) out.push(`${c}/${k}`);
    }
  }
  return out;
}
