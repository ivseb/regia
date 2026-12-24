import type { OrgUnitNode } from "../../api";
import type { AdviceArea } from "../../api/reviewsApi";
import { useT } from "../../i18n/react";
import { missingLead } from "./orgTree";

/** Che cosa manca all'organigramma: si vede solo se manca qualcosa. */
export function OrgTodo({
  items,
  areas,
  onlyMissing,
  onMissing,
  onAdvice,
}: {
  items: OrgUnitNode[];
  areas: AdviceArea[];
  onlyMissing: boolean;
  onMissing: () => void;
  onAdvice?: () => void;
}) {
  const t = useT();
  const leads = items.filter(missingLead).length;
  const advice = areas.filter((a) => a.needed && !a.unit_id).length;
  return (
    <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-[13px]">
      {(leads > 0 || (advice > 0 && onAdvice)) && (
        <strong className="text-[13px]">{t("organization.chart.todo")}</strong>
      )}
      {leads > 0 && (
        <button
          type="button"
          aria-pressed={onlyMissing}
          className="touch-44 text-accent underline aria-pressed:font-semibold"
          onClick={onMissing}
        >
          {t("organization.chart.missingLeads", { count: leads })}
        </button>
      )}
      {onAdvice && areas.length > 0 && (
        <button type="button" className="touch-44 text-accent underline" onClick={onAdvice}>
          {advice > 0 ? t("organization.chart.missingAdvice", { count: advice }) : t("organization.advice.title")}
        </button>
      )}
    </div>
  );
}
