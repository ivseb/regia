// La ricerca di «Il mio lavoro»: guarda anche il nome della fase nella lingua di chi legge, che è quello a schermo.
type StateName = (name: string) => string;

export function matchesTerm(
  term: string,
  state: string,
  stateName: StateName,
  ...texts: (string | null | undefined)[]
): boolean {
  return [...texts, state, stateName(state)].join(" ").toLocaleLowerCase().includes(term.trim().toLocaleLowerCase());
}
