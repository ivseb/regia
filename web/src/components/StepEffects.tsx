// «Che cosa succede» prima di un passaggio di fase: il tipo di passaggio, gli avvisi dei moduli e come si torna indietro. Lo
// stesso elenco nella scheda, in «Da fare», nella ricerca rapida e nella vista di crisi.
import type { ReactNode } from "react";
import type { GateResult } from "../api";
import type { ConfirmKind } from "../api/goBackApi";
import { useT } from "../i18n/react";
import { stepWarnings } from "../lib/transitions";

export function StepEffects<G extends GateResult>({
  step,
  itemKey,
  phase,
  remedy,
}: {
  step: { label: string; confirm?: ConfirmKind; gates?: G[] };
  itemKey: string;
  /** Il nome della fase di arrivo, nella lingua di chi legge. */
  phase: string;
  /** Il pulsante che porta a rimediare, dove c'è posto. */
  remedy?: (gate: G) => ReactNode;
}) {
  const t = useT();
  return (
    <ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-[13px]">
      {step.confirm && (
        <li>{t(`transitions.confirm.${step.confirm}`, { label: step.label, key: itemKey, to: phase })}</li>
      )}
      {stepWarnings(step).map((g) => (
        <li key={g.key}>
          {g.message} {remedy?.(g)}
        </li>
      ))}
      {step.confirm && <li className="text-muted">{t("transitions.undo")}</li>}
    </ul>
  );
}
