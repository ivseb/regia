// Il budget nella Sintesi della richiesta (internal/api/demand/summary_budget.go):
// i numeri della decisione affiancati e, per chi amministra il processo, il controllo «serve il budget
// approvato» da accendere, spegnere o cambiare.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { tabApi, type BudgetCheck, type SumDecision } from "../../api/summaryApi";
import { ErrorNote, euro } from "../../components/ui";
import { useT } from "../../i18n/react";
import { lookup } from "../../i18n/core";
import { Collapsible } from "../../components/Collapsible";

export const budgetStateName = (s: string | undefined) => (s && lookup(`budgetCheck.state.${s}`)) || s || "";

/** Stima, importo già approvato e budget affiancati: chi decide vede se i numeri tornano. */
export function DecisionNumbers({ d }: { d: SumDecision }) {
  const t = useT();
  if (d.estimate_cents == null && d.approved_cents == null && d.budget_cents == null) return null;
  const over = d.estimate_cents != null && d.approved_cents != null && d.estimate_cents > d.approved_cents;
  return (
    <span className="flex flex-wrap gap-x-3 text-[12.5px] text-muted" data-testid="decisione-numeri">
      <span>{t("budgetCheck.num.estimate", { amount: d.estimate_cents != null ? euro(d.estimate_cents) : "—" })}</span>
      {d.approved_cents != null && (
        <span className={over ? "font-semibold text-flag" : ""}>
          {t("budgetCheck.num.approved", { amount: euro(d.approved_cents) })}
        </span>
      )}
      <span className={d.budget_state && d.budget_state !== "approved" ? "font-semibold text-flag" : ""}>
        {d.budget_cents != null
          ? t("budgetCheck.num.budget", { amount: euro(d.budget_cents), state: budgetStateName(d.budget_state) })
          : t("budgetCheck.num.noBudget")}
      </span>
    </span>
  );
}

/** Il controllo del budget nel processo della richiesta, per chi lo configura. */
export function BudgetCheckBlock({ check, refKey }: { check: BudgetCheck; refKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const [mode, setMode] = useState(check.mode);
  const save = useMutation({
    mutationFn: () => tabApi.setBudgetCheck(refKey, mode),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["element", refKey] });
    },
  });
  const steps = check.steps.map((s) => `«${s}»`).join(", ");
  return (
    // È configurazione del processo, non della richiesta: chiuso, si apre per cambiarlo.
    <Collapsible title={t("budgetCheck.title")} testId="controllo-budget">
      <p className="m-0 text-[12.5px] text-muted">
        {check.mode === "off"
          ? t("budgetCheck.offerOff", { process: check.process_name, steps })
          : t("budgetCheck.offerOn", { process: check.process_name, steps })}
      </p>
      <fieldset className="m-0 flex flex-col gap-1 border-0 p-0" disabled={check.draft || save.isPending}>
        <legend className="sr-only">{t("budgetCheck.title")}</legend>
        {(["strict", "soft", "off"] as const).map((m) => (
          <label key={m} className="flex items-start gap-2 text-[13px]">
            <input
              type="radio"
              name={`controllo-budget-${refKey}`}
              className="mt-1"
              checked={mode === m}
              onChange={() => setMode(m)}
            />
            <span>{t(`budgetCheck.mode.${m}`)}</span>
          </label>
        ))}
      </fieldset>
      {check.draft ? (
        <p className="m-0 text-[12.5px] text-flag">{t("budgetCheck.draft")}</p>
      ) : (
        mode !== check.mode && (
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              className="btn btn-primary touch-44"
              disabled={save.isPending}
              onClick={() => save.mutate()}
            >
              {t("budgetCheck.save")}
            </button>
            <span className="text-[12.5px] text-muted">{t("budgetCheck.saveHint")}</span>
          </div>
        )
      )}
      {save.isSuccess && mode === save.data?.mode && (
        <p role="status" className="m-0 text-[12.5px] text-ok">
          {t("budgetCheck.saved")}
        </p>
      )}
      <ErrorNote error={save.error} />
    </Collapsible>
  );
}
