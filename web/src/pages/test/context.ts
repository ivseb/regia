import type { Counts, CycleBrief, CycleView } from "../../api/testingApi";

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

/** Che cosa si consegna con il ciclo, senza progetto: «Ordini online 1.0.0 · CHG-12». */
export function deliveryOf(c: Pick<CycleBrief, "application" | "version" | "change_number">): string {
  return [[c.application?.title, c.version].filter(Boolean).join(" "), c.change_number].filter(Boolean).join(" · ");
}

/**
 * I legami da verificare di un ciclo. Il progetto manca solo se non si sa nemmeno in altro modo che cosa si consegna:
 * un change, oppure un'applicazione con la versione, bastano.
 */
export function missingLinks(
  c: Pick<CycleView, "kind" | "project" | "change_number" | "application" | "version">,
): ("kind" | "project" | "change")[] {
  const delivery = !!c.project || !!c.change_number || (!!c.application && !!c.version);
  const out: ("kind" | "project" | "change")[] = [];
  if (!c.kind) out.push("kind");
  if (!delivery) out.push("project");
  if (!c.change_number) out.push("change");
  return out;
}
