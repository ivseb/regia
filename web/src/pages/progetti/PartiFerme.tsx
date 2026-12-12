// Parti ferme a un cancello di fase (giro demand → progetto). La testata diceva solo «cancello da chiedere»: chi
// coordina non capiva che era quello a tenere ferme le parti. Qui, in un punto solo, quante parti aspettano, per
// quale fase, e dove si chiede l'approvazione. Compare a progetto in esecuzione: prima, a fermare le parti è l'avvio
// del progetto.
import { useQuery } from "@tanstack/react-query";
import { heldKey, progettiFermeApi } from "../../progettiFermeApi";
import { useT } from "../../i18n/react";

/** onPlan: apre il piano, dove il cancello si chiede; assente se il piano è già la scheda aperta. */
export function PartiFerme({ refKey, onPlan }: { refKey: string; onPlan?: () => void }) {
  const t = useT();
  const q = useQuery({ queryKey: heldKey(refKey), queryFn: () => progettiFermeApi.held(refKey), retry: false, staleTime: 15_000 });
  const d = q.data;
  if (!d || !d.running || d.held === 0) return null;
  // Cancello già in approvazione: non c'è niente da fare, resta una riga discreta (decisione del 12/12/2026).
  if (d.status === "pending") {
    return (
      <p role="status" className="m-0 flex max-w-3xl flex-wrap items-baseline gap-x-2 text-[12.5px] text-muted" data-testid="parti-ferme" data-quiet="true">
        <span>{t("progetti.ferme.quiet", { count: d.held, phase: d.phase })}</span>
        {onPlan && (
          <button type="button" className="touch-44 text-[12.5px] text-accent underline" onClick={onPlan} data-testid="parti-ferme-piano">
            {t("progetti.ferme.plan")}
          </button>
        )}
      </p>
    );
  }
  const why = d.status === "rejected" ? t("progetti.ferme.rejected") : t("progetti.ferme.open");
  // Da chiedere (o da chiedere di nuovo) e chi guarda pianifica: il pulsante dice cosa fare. Altrimenti si guarda il piano.
  const ask = d.can_ask;
  return (
    <div role="status" className="flex max-w-3xl flex-wrap items-center gap-x-4 gap-y-2 border-l-[3px] border-hair px-3 py-2" data-testid="parti-ferme">
      <span className="flex min-w-0 flex-1 basis-60 flex-col">
        <span className="font-semibold">{t("progetti.ferme.title", { count: d.held, phase: d.phase })}</span>
        <span className="text-[12.5px] text-muted">
          {why}
          {d.accepted > 0 && ` ${t("progetti.ferme.accepted", { count: d.accepted })}`}
        </span>
      </span>
      {onPlan && (
        <button type="button" className={`btn touch-44 ${ask ? "btn-primary" : ""}`} onClick={onPlan} data-testid="parti-ferme-piano">
          {ask ? t("progetti.ferme.ask") : t("progetti.ferme.plan")}
        </button>
      )}
    </div>
  );
}
