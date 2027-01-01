import type { TransitionView } from "../api";
import type { Transition } from "../api/goBackApi";

/** Il passaggio in avanti per primo (e principale); gli altri restano nell'ordine del processo. */
export function primaryFirst(ts: TransitionView[]): TransitionView[] {
  const i = ts.findIndex((t) => t.forward);
  return i > 0 ? [ts[i], ...ts.slice(0, i), ...ts.slice(i + 1)] : ts;
}

/** I controlli di un passaggio che non lo fermano: dicono che cosa manca o che cosa succede. */
export const stepWarnings = <G extends object>(step: { gates?: G[] }): G[] =>
  (step.gates ?? []).filter((g) => (g as { warning?: boolean }).warning);

/** Il passaggio si conferma prima: è importante (avvio, chiusura, annullamento) o ha qualcosa da dire. */
export const needsConfirm = (step: { confirm?: string; gates?: object[] }): boolean =>
  !!step.confirm || stepWarnings(step).length > 0;

/**
 * Da una scorciatoia (ricerca rapida, vista di crisi) il passaggio non parte subito: si conferma, o serve una motivazione.
 * Nei rischi si conferma sempre.
 */
export const asksFirst = (
  step: { confirm?: string; gates?: object[]; comment_required?: boolean },
  type: string,
): boolean => needsConfirm(step) || !!step.comment_required || type === "risk";

/** Il passaggio che annulla, se il processo lo permette adesso e non chiede una motivazione (quella si scrive nella scheda). */
export const cancelStep = (ts: Transition[]): Transition | undefined =>
  ts.find(
    (x) =>
      (x.confirm === "cancel" || x.to === "Annullato" || x.label === "Annulla") &&
      x.blocked.length === 0 &&
      !x.comment_required,
  );
