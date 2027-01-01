import type { Preview } from "../../api/planScenarioApi";
import type { ProjectPlan } from "../../api/projectsApi";
import { useT } from "../../i18n/react";

// Le barre usano la stessa scala per tutte le righe dell’anteprima.
function timeline(lines: Preview["lines"]) {
  const starts = lines.map((l) => Date.parse(l.original_start ?? l.start));
  const origin = Math.min(...starts);
  const day = 86_400_000;
  const span = Math.max(...lines.map((l) => Date.parse(l.end))) + day - origin;
  return (start: string, end: string) => ({
    marginLeft: `${(100 * (Date.parse(start) - origin)) / span}%`,
    width: `${(100 * (Date.parse(end) - Date.parse(start) + day)) / span}%`,
  });
}

const range = (s: string, e: string) => (s === e ? s : s + " – " + e);

type Props = {
  plan: ProjectPlan;
  preview: Preview;
  delay: boolean;
  busy: boolean;
  compute: (confirm: string) => void;
};

export function ScenarioPreview({ plan, preview, delay, busy, compute }: Props) {
  const t = useT();
  const bar = timeline(preview.lines);
  return (
    <div className="flex flex-col gap-2 rounded border border-rule bg-bg p-3 text-[13px]" data-testid="plan-compare">
      <strong>{t("ai.plan.compare")}</strong>
      {preview.lines.map((l, i) => (
        <div key={i} className="flex flex-wrap items-baseline gap-x-4 gap-y-1 border-b border-hair pb-2">
          <b className="min-w-0 flex-[1_1_13rem]">{l.title}</b>
          {l.original_start && l.original_end && (
            <span className="text-muted">
              {t("ai.plan.old")} · {range(l.original_start, l.original_end)}
            </span>
          )}
          <span className="text-accent">
            {t("ai.plan.new")} · {range(l.start, l.end)}
          </span>
          <div aria-hidden="true" className="flex basis-full flex-col gap-0.5 overflow-hidden rounded-sm bg-side">
            {l.original_start && l.original_end && (
              <div className="h-1.5 min-w-0.5 rounded-sm bg-muted" style={bar(l.original_start, l.original_end)} />
            )}
            <div className="h-2 min-w-0.5 rounded-sm bg-accent" style={bar(l.start, l.end)} />
          </div>
          {l.overlap && <span className="basis-full text-flag">{t("ai.plan.overlap")}</span>}
        </div>
      ))}
      <b>
        {t("ai.plan.finish")} · {preview.finish}
        {plan.project.target && ` · ${t("ai.plan.target")} ${plan.project.target}`}
      </b>
      {preview.late > 0 && <span className="text-flag">{t("ai.plan.late", { n: preview.late })}</span>}
      {preview.outside && <span className="text-flag">{t("ai.plan.outside")}</span>}
      {!delay && (
        <span>{preview.capacity ? t("ai.plan.capacity", { n: preview.capacity }) : t("ai.plan.fallback")}</span>
      )}
      {plan.baseline && <span className="text-muted">{t("ai.plan.baseline")}</span>}
      <button
        type="button"
        className="btn btn-primary self-start"
        disabled={busy}
        onClick={() => compute(preview.fingerprint)}
      >
        {t("ai.plan.confirm")}
      </button>
    </div>
  );
}
