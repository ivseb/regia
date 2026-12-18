// Il motivo di un passaggio bloccato scritto una volta sola (verifica di usabilità): il motore lo scrive
// già con la fase d'arrivo («per passare a «Triage» compila: Classificazione»), e il nome del pulsante
// davanti lo ripeterebbe («Prendi in carico: per passare a…»). Provato da `pnpm test` (web/test/blocco.test.ts).

/** Vero se il motivo cita la fase d'arrivo tra le virgolette basse («Triage»). */
export function namesPhase(message: string, phase: string): boolean {
  return phase !== "" && message.toLowerCase().includes(`«${phase.toLowerCase()}»`);
}

/** La prima lettera maiuscola: il motivo del motore comincia in minuscolo perché di solito segue un «:». */
export function sentence(s: string): string {
  return s ? s.charAt(0).toLocaleUpperCase() + s.slice(1) : s;
}

/** I blocchi che la testata della scheda mostra già sotto i pulsanti: altrove non si ripetono. */
export function withoutBlocked<A extends { kind: string; remedy?: { kind: string } | null }>(
  items: A[],
): { rest: A[]; blocked: boolean } {
  const rest = items.filter((a) => a.kind !== "blocked");
  // Un passaggio che aspetta solo il progetto nato dalla richiesta non «manca di qualcosa»: lo dice «Cosa faccio adesso».
  return { rest, blocked: items.some((a) => a.kind === "blocked" && a.remedy?.kind !== "project") };
}

/** Vero se il passaggio è fermo soltanto perché aspetta il progetto nato dalla richiesta (rimedio «project»). */
export function waitsOnlyProject(t: { blocked: string[]; can_override?: boolean; gates: unknown }): boolean {
  if (t.blocked.length === 0 || t.can_override) return false;
  const failed = (t.gates as { passed: boolean; warning?: boolean; remedy?: { kind: string } | null }[]).filter(
    (g) => !g.passed && !g.warning,
  );
  return failed.length === t.blocked.length && failed.every((g) => g.remedy?.kind === "project");
}
