/** Giorni interi passati da `iso` a oggi; una data futura conta zero. */
export function daysSince(iso: string): number {
  return Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 86_400_000));
}
