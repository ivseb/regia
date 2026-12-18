// L'effetto di un aggiornamento proposto sulle vulnerabilità: il confronto che la pipeline del
// repository infrastrutturale ha calcolato tra l'immagine che gira e quella proposta. Senza
// confronto (impact assente) non mostra niente.
import type { TPImpact, TPSplit } from "../../devsecopsApi";
import { tr } from "../../i18n/core";
import { ago } from "../../ui";

const somma = (s: TPSplit) => s.critical + s.high + s.other;

/** «8 critiche, 40 alte»: solo le gravità che pesano. */
function perGravita(s: TPSplit): string {
  return [
    s.critical > 0 ? tr("applicazione.terzeparti.impatto.critiche", { count: s.critical }) : "",
    s.high > 0 ? tr("applicazione.terzeparti.impatto.alte", { count: s.high }) : "",
  ]
    .filter(Boolean)
    .join(", ");
}

export function ImpattoAggiornamento({ impact }: { impact?: TPImpact | null }) {
  if (!impact) return null;
  const chiuse = somma(impact.closes);
  const nuove = somma(impact.adds);
  const restano = somma(impact.remains);
  const elenco = perGravita(impact.closes);
  const quando = ago(impact.analyzed_at);
  return (
    <p className="m-0 flex flex-col gap-0.5 text-[12.5px]" data-testid="impatto-aggiornamento">
      <span>
        {chiuse > 0
          ? tr("applicazione.terzeparti.impatto.chiude", {
              count: chiuse,
              dettaglio: elenco ? tr("applicazione.terzeparti.impatto.dettaglio", { elenco }) : "",
            })
          : tr("applicazione.terzeparti.impatto.non_chiude")}{" "}
        {nuove > 0
          ? tr("applicazione.terzeparti.impatto.compaiono", { count: nuove })
          : tr("applicazione.terzeparti.impatto.nessuna_nuova")}
        {", "}
        {tr("applicazione.terzeparti.impatto.restano", { count: restano })}.
      </span>
      <span className="text-muted">
        {impact.target
          ? tr("applicazione.terzeparti.impatto.analizzata", { target: impact.target, quando })
          : tr("applicazione.terzeparti.impatto.analizzata_senza_immagine", { quando })}
      </span>
    </p>
  );
}
