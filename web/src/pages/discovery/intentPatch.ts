import type { Head } from "./model";

export type Words = { title: string; goal: string };

/**
 * Che cosa mandare: solo ciò che è cambiato da quando si è aperto il modulo. Una proposta di Regia ancora com'è si manda lo
 * stesso, perché salvandola la persona la fa sua.
 */
export function intentPatch(words: Words, base: Words, now: Head): Partial<Words> {
  const own = (value: string, before: string, current: string, by: string) =>
    value && (value !== before || (by === "ai" && value === current)) ? value : undefined;
  return {
    title: own(words.title.trim(), base.title, now.title, now.title_by),
    goal: own(words.goal.trim(), base.goal, now.goal, now.goal_by),
  };
}
