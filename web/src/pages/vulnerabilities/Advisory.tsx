// L'avviso di una vulnerabilità: la descrizione (se lo scanner l'ha riportata) e il collegamento
// all'avviso originale. Sta nel dettaglio e in testa al modulo di triage, perché chi decide
// «ci riguarda?» deve poter leggere di cosa si tratta senza uscire da Regia.
import { tr } from "../../i18n/core";
import { avvisoDellaCVE, type ConAvviso } from "../../vulnRemedies";

export function Advisory({ items }: { items: ConAvviso[] }) {
  const a = avvisoDellaCVE(items);
  if (!a.description && a.urls.length === 0) return null;
  return (
    <div className="flex min-w-0 max-w-3xl flex-col gap-1 text-[12.5px]" data-testid="avviso">
      {a.description && <p className="m-0 whitespace-pre-line break-words">{a.description}</p>}
      {a.urls.length > 0 && (
        <span className="flex flex-wrap gap-x-3">
          {a.urls.map((u, i) => (
            <a key={u} href={u} target="_blank" rel="noopener noreferrer" className="break-all">
              {a.urls.length === 1 ? tr("remedies.avviso.leggi") : tr("remedies.avviso.leggi_n", { n: i + 1 })}
            </a>
          ))}
        </span>
      )}
      {!a.description && <span className="text-muted">{tr("remedies.avviso.senza_descrizione")}</span>}
    </div>
  );
}
