import type { Counts } from "../../api/testingApi";

/** Suggerimento di lettura. Non cambia né il testo originale del caso né il suo esito. */
export function stepsToRecheck(environment: string, steps: { position: number; action: string; expected: string }[]) {
  const name = environment.trim().toLowerCase();
  const other = /^(production|prod|produzione)$/.test(name)
    ? /\b(?:in collaudo|in staging|in preproduzione|ambiente di test|test environment|staging environment|in uat)\b/i
    : /^(test|uat|staging|collaudo|preprod|preproduzione)$/.test(name)
      ? /\b(?:in produzione|in production|production environment)\b/i
      : null;
  return other ? steps.filter((s) => other.test(s.action) || other.test(s.expected)).map((s) => s.position) : [];
}

/** Percentuale eseguita sul totale senza i non applicabili (come il gate). */
export function executedPct(c: Counts): number | null {
  const base = c.planned - c.na;
  if (base <= 0) return null;
  return Math.floor(((c.passed + c.failed) * 100) / base);
}
