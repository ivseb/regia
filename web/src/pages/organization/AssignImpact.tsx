// Cosa cambia con l'incarico, prima di salvare: lo calcola il server sull'ambito scelto, con la visibilità di chi
// assegna. Un incarico che non apre nulla di nuovo lo dice, così non si assegna un ruolo inutile.
import type { AssignmentCheck } from "../../api/separationApi";
import { useT } from "../../i18n/react";

export function AssignImpact({
  impact,
  unit,
  onlyHere,
}: {
  onlyHere: boolean;
  impact: AssignmentCheck["impact"];
  unit: string;
}) {
  const t = useT();
  const parts = [
    t(onlyHere ? "assignments.impact.here" : "assignments.impact.elements", { count: impact.elements, unit }),
  ];
  if (impact.new_read > 0) parts.push(t("assignments.impact.newRead", { count: impact.new_read }));
  if (impact.new_write > 0) parts.push(t("assignments.impact.newWrite", { count: impact.new_write }));
  if (impact.people !== 1) parts.push(t("assignments.impact.people", { count: impact.people }));
  const nothing = impact.elements > 0 && impact.new_read === 0 && impact.new_write === 0 && impact.people > 0;
  return (
    <p className="m-0 text-sm sm:col-span-2" role="status" data-testid="incarico-impatto">
      {parts.join(" · ")}
      {nothing && <span className="text-muted"> · {t("assignments.impact.nothingNew")}</span>}
      <span className="block text-xs text-muted">{t("assignments.impact.estimate")}</span>
    </p>
  );
}
