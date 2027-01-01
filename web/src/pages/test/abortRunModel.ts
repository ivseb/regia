// Annullare un'esecuzione in corso: quanti esiti si perdono e quando il server non lo permette.
import type { RunView } from "../../api/testingApi.ts";

export function abortLosses(steps: Pick<RunView["steps"][number], "status" | "bug">[]): {
  recorded: number;
  total: number;
  /** Da un passo è nato un bug: l'esecuzione si può solo concludere. */
  hasBug: boolean;
} {
  return {
    recorded: steps.filter((s) => s.status !== "no_run").length,
    total: steps.length,
    hasBug: steps.some((s) => s.bug !== null),
  };
}
