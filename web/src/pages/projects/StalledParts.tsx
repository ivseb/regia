// Parti ferme a un cancello di fase (giro demand → progetto). La testata diceva solo «cancello da chiedere»: chi
// coordina non capiva che era quello a tenere ferme le parti. Qui, in un punto solo, quante parti aspettano, per
// quale fase, e dove si chiede l'approvazione. Compare a progetto in esecuzione: prima, a fermare le parti è l'avvio
// del progetto.
import { useQuery } from "@tanstack/react-query";
import { heldKey, stalledProjectsApi, type HeldParts } from "../../api/stalledProjectsApi";
import { useT } from "../../i18n/react";
import { usePiano } from "./AreasWork";
import { AutoGateText } from "./AutoGate";
import { currentPhase } from "./currentStage";

export function useStalledParts(refKey: string, project: boolean) {
  const { data } = useQuery({
    queryKey: heldKey(refKey),
    queryFn: () => stalledProjectsApi.held(refKey),
    enabled: project,
    retry: false,
    staleTime: 15_000,
  });
  return project && data?.running && data.held > 0 ? data : undefined;
}

/** onPlan apre il piano, senza inviare la richiesta a nome di chi guarda. */
export function StalledParts({ refKey, data: d, onPlan }: { refKey: string; data: HeldParts; onPlan?: () => void }) {
  const t = useT();
  const { data } = usePiano(refKey);
  const phase = currentPhase(data?.phases ?? []);
  const who =
    phase?.name === d.phase && phase.gate_status === d.status
      ? phase.gate_body || phase.gate_sponsors?.join(", ")
      : undefined;
  // Cancello già in approvazione: non c'è niente da fare, resta una riga discreta (decisione del 12/12/2026).
  if (d.status === "pending") {
    return (
      <p
        role="status"
        className="m-0 flex max-w-3xl flex-wrap items-baseline gap-x-2 text-[12.5px] text-muted"
        data-testid="parti-ferme"
        data-quiet="true"
      >
        <span>{t("projects.ferme.quiet", { count: d.held, phase: d.phase })}</span>
        {onPlan && (
          <button
            type="button"
            className="touch-44 text-[12.5px] text-accent underline"
            onClick={onPlan}
            data-testid="parti-ferme-piano"
          >
            {t("projects.ferme.plan")}
          </button>
        )}
      </p>
    );
  }
  // Un cancello senza firma non si chiede: si dice che cosa manca, con i collegamenti ai documenti.
  const alone = d.automatic ? data?.phases.find((p) => p.auto_gate && p.name === d.phase) : undefined;
  return (
    <div role="status" className="ux-callout ux-wait max-w-4xl" data-testid="parti-ferme">
      <div className="min-w-0 flex-1">
        <div className="ux-signal">
          {d.automatic
            ? t("projects.autoGate.held", { phase: d.phase })
            : d.status === "rejected"
              ? t("ux.rejected")
              : t("ux.open")}
        </div>
        <strong className="mt-1 block text-[18px] leading-tight">{t("ux.parts", { count: d.held })}</strong>
        {(!d.automatic || d.accepted > 0) && (
          <p className="mt-1 mb-0 text-[14px] leading-normal">
            {d.accepted === d.held
              ? t("ux.accepted") + " "
              : d.accepted > 0 && t("projects.ferme.accepted", { count: d.accepted }) + " "}
            {!d.automatic && (who ? t("ux.by", { phase: d.phase, who }) : t("ux.why", { phase: d.phase }))}
          </p>
        )}
        {alone && (
          <div className="mt-1 text-[14px] leading-normal">
            <AutoGateText phase={alone} />
          </div>
        )}
      </div>
      {onPlan && (
        <button
          type="button"
          className={`btn touch-44 ${d.can_ask ? "btn-primary" : ""}`}
          onClick={onPlan}
          data-testid="parti-ferme-piano"
        >
          {d.can_ask ? t("ux.ask") : t("projects.ferme.plan")}
          <span aria-hidden="true">→</span>
        </button>
      )}
    </div>
  );
}
