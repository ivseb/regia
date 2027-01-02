type Branches = { application_ref: string | null; application: string | null; name: string };
type Updates = { application_ref: string | null; service: string };

/**
 * Le applicazioni tra cui scegliere in Sviluppo: quelle con rami aperti e quelle con aggiornamenti proposti o
 * immagini da rifare, perché il menu vale per tutte e due le viste.
 */
export function developmentApps(branches: readonly Branches[], updates: readonly Updates[]): [string, string][] {
  const names = new Map<string, string>();
  for (const u of updates) if (u.application_ref) names.set(u.application_ref, u.service);
  for (const s of branches) if (s.application_ref) names.set(s.application_ref, s.application ?? s.name);
  return [...names].sort((a, b) => a[1].localeCompare(b[1]));
}
