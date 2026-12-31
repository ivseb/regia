import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { fundsApi, type ReleasePeriod, type ReleasePlan } from "../../api/fundsApi";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { fmtDayMonth } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { Field } from "./budget-ui";
import { useFundsChanged } from "./Funds";
import { nextPeriod, periodProblem } from "./release-periods-model";

/**
 * «Periodi di sblocco»: gli intervalli dell'anno in cui i progetti ricevono una rata. Si salvano appena si cambiano, perché non
 * dipendono dagli importi che si stanno scrivendo.
 */
export function ReleasePeriods({ plan, canManage }: { plan: ReleasePlan; canManage: boolean }) {
  const t = useT();
  const changed = useFundsChanged();
  const save = useMutation({
    mutationFn: (periods: ReleasePeriod[]) => fundsApi.savePeriods(plan.year_id, periods),
    onSuccess: changed,
  });
  const { periods, suggested, year } = plan;
  if (!periods.length && !canManage) return null;
  const next = nextPeriod(periods, plan);
  return (
    <section className="flex max-w-4xl flex-col gap-3" data-testid="periodi-sblocco">
      <SectionTitle>{t("budgetFunds.periods", { year })}</SectionTitle>
      <p className="m-0 max-w-[75ch] text-muted">
        {t(periods.length ? "budgetFunds.periods.help" : "budgetFunds.periods.none", { year })}
      </p>
      {periods.length > 0 && (
        <ol className="m-0 flex list-none flex-col gap-2 p-0">
          {periods.map((p, i) =>
            canManage ? (
              <PeriodRow
                key={`${p.starts_on}/${p.ends_on}`}
                n={i + 1}
                period={p}
                others={periods.filter((_, j) => j !== i)}
                plan={plan}
                busy={save.isPending}
                onSave={(x) => save.mutate(periods.map((o, j) => (j === i ? x : o)))}
                onRemove={() => save.mutate(periods.filter((_, j) => j !== i))}
              />
            ) : (
              <li key={p.starts_on}>
                {t("budgetFunds.periods.read", {
                  n: i + 1,
                  from: fmtDayMonth(p.starts_on),
                  to: fmtDayMonth(p.ends_on),
                })}
              </li>
            ),
          )}
        </ol>
      )}
      {canManage && (
        <div className="flex flex-wrap items-center gap-3">
          {next && (
            <button
              type="button"
              className="btn"
              disabled={save.isPending}
              onClick={() => save.mutate([...periods, next])}
            >
              {t("budgetFunds.periods.add")}
            </button>
          )}
          {suggested.length > 0 && (
            <button type="button" className="btn" disabled={save.isPending} onClick={() => save.mutate(suggested)}>
              {t("budgetFunds.periods.suggested")}
            </button>
          )}
          <span role="status" className="text-[13px] font-semibold text-ok">
            {save.isSuccess && !save.isPending ? t("budgetFunds.periods.saved") : ""}
          </span>
        </div>
      )}
      <ErrorNote error={save.error} />
    </section>
  );
}

/** Un periodo da scrivere: si salva quando si esce dalle sue date, se tornano. */
function PeriodRow({
  n,
  period,
  others,
  plan,
  busy,
  onSave,
  onRemove,
}: {
  n: number;
  period: ReleasePeriod;
  others: ReleasePeriod[];
  plan: ReleasePlan;
  busy: boolean;
  onSave: (p: ReleasePeriod) => void;
  onRemove: () => void;
}) {
  const t = useT();
  const [now, setNow] = useState(period);
  const problem = periodProblem(now, others, plan);
  const changed = now.starts_on !== period.starts_on || now.ends_on !== period.ends_on;
  const day = (field: keyof ReleasePeriod, label: string, name: string) => (
    <Field label={label}>
      <input
        type="date"
        className="field w-auto"
        aria-label={name}
        aria-invalid={!!problem}
        min={plan.start_date}
        max={plan.end_date}
        value={now[field]}
        onChange={(e) => setNow({ ...now, [field]: e.target.value })}
      />
    </Field>
  );
  return (
    <li
      className="flex flex-col gap-1 border-b border-hair pb-2"
      data-period={n}
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget) && changed && !problem) onSave(now);
      }}
      onKeyDown={(e) => {
        if (e.key !== "Enter" || !(e.target instanceof HTMLInputElement)) return;
        e.preventDefault(); // dentro la tabella degli importi Invio li salverebbe tutti
        if (changed && !problem) onSave(now);
      }}
    >
      <div className="flex flex-wrap items-end gap-3">
        <strong className="w-24 self-center">{t("budgetFunds.periods.nth", { n })}</strong>
        {day("starts_on", t("budgetFunds.periods.from"), t("budgetFunds.periods.fromOf", { n }))}
        {day("ends_on", t("budgetFunds.periods.to"), t("budgetFunds.periods.toOf", { n }))}
        <button
          type="button"
          className="min-h-9 text-accent underline max-md:min-h-11"
          aria-label={t("budgetFunds.periods.removeNth", { n })}
          disabled={busy}
          onClick={onRemove}
        >
          {t("budgetFunds.periods.remove")}
        </button>
      </div>
      {problem && (
        <p role="alert" className="m-0 text-[13px] text-danger">
          {t(`budgetFunds.periods.problem.${problem}`, { year: plan.year })}
        </p>
      )}
    </li>
  );
}
