/**
 * Quanto pesa un lavoro assegnato fra le cose da fare: dalla prima priorità dell'elenco (20) all'ultima (5). Chi non ha
 * una priorità sta poco sotto la metà.
 */
export const workImpact = (urgency: number | null | undefined): number => (urgency == null ? 8 : 5 + 15 * urgency);
