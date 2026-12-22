// L'effetto di un aggiornamento proposto sulle vulnerabilità: il confronto che la pipeline del
// repository infrastrutturale ha calcolato tra l'immagine che gira e quella proposta. Senza
// confronto (impact assente) non mostra niente.
import type { TPImpact, TPSplit } from "../../api/devsecopsApi";
import { tr } from "../../i18n/core";
import { ago } from "../../components/ui";

const somma = (s: TPSplit) => s.critical + s.high + s.other;

/** «8 critiche, 40 alte»: solo le gravità che pesano. */
function perGravita(s: TPSplit): string {
  return [
    s.critical > 0 ? tr("application.terzeparti.impatto.critiche", { count: s.critical }) : "",
    s.high > 0 ? tr("application.terzeparti.impatto.high_pl", { count: s.high }) : "",
  ]
    .filter(Boolean)
    .join(", ");
}

export function UpdateImpact({ impact }: { impact?: TPImpact | null }) {
  if (!impact) return null;
  const chiuse = somma(impact.closes);
  const newF = somma(impact.adds);
  const stay = somma(impact.remains);
  const elenco = perGravita(impact.closes);
  const quando = ago(impact.analyzed_at);
  return (
    <p className="m-0 flex flex-col gap-0.5 text-[12.5px]" data-testid="impatto-aggiornamento">
      <span>
        {chiuse > 0
          ? tr("application.terzeparti.impatto.chiude", {
              count: chiuse,
              dettaglio: elenco ? tr("application.terzeparti.impatto.dettaglio", { elenco }) : "",
            })
          : tr("application.terzeparti.impatto.does_not_close")}{" "}
        {newF > 0
          ? tr("application.terzeparti.impatto.appear", { count: newF })
          : tr("application.terzeparti.impatto.none_new")}
        {", "}
        {tr("application.terzeparti.impatto.remain", { count: stay })}.
      </span>
      <span className="text-muted">
        {impact.target
          ? tr("application.terzeparti.impatto.analyzed", { target: impact.target, quando })
          : tr("application.terzeparti.impatto.analyzed_without_image", { quando })}
      </span>
    </p>
  );
}
