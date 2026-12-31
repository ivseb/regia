import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { budgetSheetApi, type RequestSheet } from "../../api/budgetSheetApi";
import { OptionSelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { BudgetSheetForm } from "./BudgetSheetForm";
import { Field } from "./budget-ui";
import { NoAreaNote, NoYearNote } from "./SheetNotes";
import { budgetLines, laterTotals } from "./sheet-model";

/** Il budget di un lavoro in un anno; senza anno, quello del suo ultimo budget o quello in corso. */
export function useBudgetSheet(refKey: string, year: string, enabled = true) {
  return useQuery({
    queryKey: ["finance", "sheet", refKey, year],
    queryFn: () => budgetSheetApi.get(refKey, year || undefined),
    placeholderData: (previous) => previous,
    enabled,
  });
}

/** Chi guarda non può scrivere il budget e non c'è ancora niente da leggere. */
export const nothingToRead = (s: RequestSheet) =>
  !!s.fiscal_year_id && !s.can_edit && !s.budget && s.released_cents == null;

/**
 * Il budget di una richiesta (o di un progetto nato senza richiesta) in un anno: si scrive qui, con i soldi dell'area sotto
 * gli occhi; mentre aspetta una decisione, o per chi non lo può scrivere, si legge.
 */
export function BudgetSheet({
  refKey,
  unit,
  project,
  onSaved,
}: {
  refKey: string;
  /** Il reparto da cui parte la richiesta: serve a dire perché paga quell'area. */
  unit?: string | null;
  project?: boolean;
  onSaved?: (sheet: RequestSheet) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [year, setYear] = useState("");
  const [revising, setRevising] = useState(false);
  const q = useBudgetSheet(refKey, year);
  if (q.error) return <ErrorNote error={q.error} />;
  const sheet = q.data;
  if (!sheet) return null;
  if (!sheet.fiscal_year_id) return <NoYearNote />;
  const { budget } = sheet;
  const approved = budget?.status === "approved";
  const writing = sheet.can_edit && (!budget || budget.status === "draft" || (approved && revising));
  // Scelto un anno a mano, che lì non ci sia niente è la risposta: resta anche il selettore.
  if (!year && nothingToRead(sheet)) return null;
  const done = (next?: RequestSheet) => {
    setRevising(false);
    if (next) {
      qc.setQueryData(["finance", "sheet", refKey, year], next);
      onSaved?.(next);
    }
    for (const k of ["finance", "budget", "ranking", "projects"]) void qc.invalidateQueries({ queryKey: [k] });
    void qc.invalidateQueries({ queryKey: ["element", refKey] });
  };
  return (
    <div className="flex flex-col gap-4" data-testid="budget-richiesta">
      <div className="flex flex-wrap items-end gap-3">
        <h3 className="m-0 text-[15px] font-bold">{t("requestBudget.budgetOf", { year: sheet.fiscal_year })}</h3>
        {sheet.years.length > 1 && (
          <Field label={t("requestBudget.year")} className="ml-auto">
            <OptionSelect
              value={sheet.fiscal_year_id}
              onChange={(v) => {
                setRevising(false);
                setYear(v);
              }}
              options={sheet.years.map((y) => ({ value: y.id, label: y.name }))}
            />
          </Field>
        )}
      </div>
      {sheet.released_cents != null && (
        <p className="m-0 text-[13.5px]" role="note">
          {t("requestBudget.released", { amount: moneyExact(sheet.released_cents, sheet.currency) })}
        </p>
      )}
      {writing ? (
        <BudgetSheetForm
          key={sheet.fiscal_year_id}
          refKey={refKey}
          sheet={sheet}
          unit={unit}
          project={project}
          onDone={done}
          onCancel={revising ? () => setRevising(false) : undefined}
        />
      ) : (
        <ReadSheet sheet={sheet} project={project} />
      )}
      {approved && sheet.can_edit && !revising && (
        <p className="m-0">
          <button type="button" className="btn" onClick={() => setRevising(true)}>
            {t("requestBudget.revise")}
          </button>
        </p>
      )}
    </div>
  );
}

/** Le voci e l'area che paga, senza campi. */
function ReadSheet({ sheet, project }: { sheet: RequestSheet; project?: boolean }) {
  const t = useT();
  const { budget, currency } = sheet;
  if (!budget)
    return sheet.released_cents == null ? (
      <p className="m-0 text-[13px] text-muted">{t("requestBudget.none")}</p>
    ) : null;
  const lines = budgetLines(budget, sheet.categories);
  const later = laterTotals(budget);
  const payer = budget.payer || sheet.areas.find((a) => a.id === sheet.area_id)?.name;
  return (
    <>
      <dl className="m-0 max-w-xl text-[14px] tabular">
        {lines.map((l) => (
          <div key={l.id} className="flex items-baseline justify-between gap-4 border-b border-hair py-1.5">
            <dt className="min-w-0 break-words">
              {l.name}
              {l.note && <span className="block text-[12.5px] text-muted">{l.note}</span>}
            </dt>
            <dd className="m-0 whitespace-nowrap">{moneyExact(l.cents, currency)}</dd>
          </div>
        ))}
        {later.map((y) => (
          <div key={y.name} className="flex items-baseline justify-between gap-4 border-b border-hair py-1.5">
            <dt>{t("requestBudget.laterTotal", { year: y.name })}</dt>
            <dd className="m-0 whitespace-nowrap">{moneyExact(y.cents, currency)}</dd>
          </div>
        ))}
        {lines.length + later.length > 1 && (
          <div className="flex items-baseline justify-between gap-4 py-1.5 font-bold">
            <dt>{t("requestBudget.total")}</dt>
            <dd className="m-0 whitespace-nowrap">{moneyExact(budget.total_cents + budget.later_cents, currency)}</dd>
          </div>
        )}
      </dl>
      {budget.status !== "approved" && sheet.approved_cents != null && (
        <p className="m-0 text-[13.5px]">
          {t("requestBudget.replaces", { amount: moneyExact(sheet.approved_cents, currency) })}
        </p>
      )}
      {payer ? (
        <p className="m-0 text-[13.5px]">{t("requestBudget.fromChosen", { area: payer })}</p>
      ) : (
        sheet.can_edit && <NoAreaNote sheet={sheet} project={project} />
      )}
    </>
  );
}
