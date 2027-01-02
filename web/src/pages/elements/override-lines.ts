// Chi amministra forza passaggi che spettano ad altri. Con più passaggi di ruoli diversi una riga sotto ogni pulsante
// diventa un muro di avvisi: si dicono tutti in una riga sola, sotto la fila.

type Forced = { label: string; roles?: string };

/** I passaggi raccolti per il ruolo a cui spettano, nell'ordine in cui si vedono. */
export function byRole(list: Forced[]): { roles: string; labels: string[] }[] {
  const out: { roles: string; labels: string[] }[] = [];
  for (const x of list) {
    const roles = x.roles ?? "";
    const same = out.find((g) => g.roles === roles);
    if (same) same.labels.push(x.label);
    else out.push({ roles, labels: [x.label] });
  }
  return out;
}
