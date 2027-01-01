// Le righe del budget per chi lo decide (internal/api/finance/budget_approvals.go):
// lo sponsor non ha il permesso della finanza, ma vede le voci della versione in decisione e cosa cambia
// rispetto alla precedente.
import { MoneyInput } from "../../components/MoneyInput";
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { Budget } from "../../api";
import { setApprovedAmount, type BudgetReview } from "../../api/budgetDecisionApi";
import { ErrorNote } from "../../components/ui";
import { amountText, moneyExact, parseAmount } from "../../lib/money";
import { useT } from "../../i18n/react";
import { fmtMonth, versionLabel } from "../../components/finance-ui";
import { SigningFacts } from "./SigningFacts";
import { laterTotals } from "./sheet-model";

/** Si firma tutto, anche ciò che resta promesso per gli anni dopo. */
const totalOf = (b: Budget) => b.total_cents + b.later_cents;

/** «Importo approvato»: chi chiude la catena può approvare meno del presentato, prima di decidere. */
function ApprovedAmount({ stepId, review }: { stepId: string; review: BudgetReview }) {
  const t = useT();
  const qc = useQueryClient();
  const presented = totalOf(review.budget);
  const target = review.budget.approved_target_cents ?? null;
  const [text, setText] = useState(target != null ? amountText(target) : "");
  const [reason, setReason] = useState(review.budget.reduction_reason ?? "");
  const [msg, setMsg] = useState("");
  const save = useMutation({
    mutationFn: (cents: number | null) => setApprovedAmount(stepId, cents, cents == null ? "" : reason.trim()),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["approval-budget", stepId] }),
  });
  const submit = (clear: boolean) => {
    setMsg("");
    if (clear || text.trim() === "") {
      setText("");
      save.mutate(null);
      return;
    }
    const cents = parseAmount(text);
    if (cents == null || cents <= 0) return setMsg(t("budget.importo.invalid"));
    if (cents > presented) return setMsg(t("budget.importo.tooHigh", { presented: moneyExact(presented) }));
    if (cents < presented && !reason.trim()) return setMsg(t("budget.importo.reasonMissing"));
    save.mutate(cents);
  };
  // Il perché si chiede solo a chi approva davvero meno del presentato.
  const typed = text.trim() === "" ? null : parseAmount(text);
  const lower = typed != null && typed > 0 && typed < presented;
  const inputId = `importo-${stepId}`;
  return (
    <div className="flex flex-col gap-1.5 border-t border-hair pt-2" data-testid="importo-approvato">
      <label htmlFor={inputId} className="text-[12.5px] font-semibold">
        {t("budget.importo.label")}
      </label>
      <MoneyInput
        id={inputId}
        className="w-40 border border-rule bg-bg px-2 py-1 font-mono max-md:min-h-11"
        value={text}
        placeholder={amountText(presented)}
        aria-describedby={`${inputId}-h`}
        onValue={setText}
      />
      {lower && (
        <label className="flex flex-col gap-1 text-[12.5px] font-semibold">
          {t("budget.importo.reason")}
          <textarea
            className="w-full max-w-xl border border-rule bg-bg px-2 py-1 text-[13px] font-normal"
            rows={2}
            maxLength={2000}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
        </label>
      )}
      <div className="flex flex-wrap items-center gap-3">
        <button
          type="button"
          className="touch-44 text-[12.5px] font-semibold text-accent underline"
          disabled={save.isPending}
          onClick={() => submit(false)}
        >
          {t("budget.importo.save")}
        </button>
        {target != null && (
          <button
            type="button"
            className="touch-44 text-[12.5px] text-muted underline"
            disabled={save.isPending}
            onClick={() => submit(true)}
          >
            {t("budget.importo.clear")}
          </button>
        )}
      </div>
      <p id={`${inputId}-h`} className="m-0 text-[12px] text-muted">
        {t("budget.importo.help")}
      </p>
      {msg && (
        <p role="alert" className="m-0 text-danger">
          {msg}
        </p>
      )}
      {save.error && <ErrorNote error={save.error} />}
      <p className="m-0 font-semibold" data-testid="importo-esito" aria-live="polite">
        {target != null
          ? t("budget.importo.set", { approved: moneyExact(target), presented: moneyExact(presented) })
          : t("budget.importo.same", { presented: moneyExact(presented) })}
      </p>
    </div>
  );
}

export function BudgetInDecision({
  stepId,
  review,
  defaultOpen = false,
}: {
  stepId: string;
  review: BudgetReview;
  defaultOpen?: boolean;
}) {
  const t = useT();
  const [open, setOpen] = useState(defaultOpen);
  return (
    <div className="flex flex-col gap-2" data-testid="budget-in-decisione">
      {review.basis && (
        <SigningFacts basis={review.basis} budget={review.budget} previous={review.previous} decided={review.decided} />
      )}
      <button
        type="button"
        className="self-start text-[12.5px] font-semibold text-accent underline"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {open ? t("budgetDecision.hide") : t("budgetDecision.show")}
      </button>
      {open && (
        <div className="flex flex-col gap-2 text-[13px]">
          <table className="w-full border-collapse">
            <caption className="sr-only">
              {t("budgetDecision.caption", { version: versionLabel(review.budget.version, review.budget.kind) })}
            </caption>
            <thead>
              <tr className="text-left text-[12px] text-muted">
                <th className="border-b border-hair py-1 font-normal">{t("budgetDecision.category")}</th>
                <th className="hidden border-b border-hair py-1 font-normal sm:table-cell">
                  {t("budgetDecision.period")}
                </th>
                <th className="border-b border-hair py-1 text-right font-normal">{t("budgetDecision.amount")}</th>
              </tr>
            </thead>
            <tbody>
              {(review.budget.lines ?? []).map((l) => (
                <tr key={l.id}>
                  <td className="border-b border-hair py-1">
                    {l.category}
                    {l.org_unit ? <span className="text-muted"> · {l.org_unit}</span> : null}
                  </td>
                  <td className="hidden border-b border-hair py-1 text-muted sm:table-cell">
                    {l.period ? fmtMonth(l.period) : "—"}
                  </td>
                  <td className="border-b border-hair py-1 text-right tabular">{moneyExact(l.amount_cents)}</td>
                </tr>
              ))}
              {laterTotals(review.budget).map((y) => (
                <tr key={y.name}>
                  <td className="border-b border-hair py-1">{t("requestBudget.laterTotal", { year: y.name })}</td>
                  <td className="hidden border-b border-hair sm:table-cell" />
                  <td className="border-b border-hair py-1 text-right tabular">{moneyExact(y.cents)}</td>
                </tr>
              ))}
              <tr>
                <td className="py-1 font-semibold">{t("budgetDecision.total")}</td>
                <td className="hidden sm:table-cell" />
                <td className="py-1 text-right font-semibold tabular">{moneyExact(totalOf(review.budget))}</td>
              </tr>
            </tbody>
          </table>
          {review.budget.payer && <p className="m-0">{t("requestBudget.fromChosen", { area: review.budget.payer })}</p>}
          {review.previous ? (
            <div className="flex flex-col gap-1">
              <span className="font-semibold">
                {t("budgetDecision.vsPrevious", {
                  version: versionLabel(review.previous.version, review.previous.kind),
                  before: moneyExact(totalOf(review.previous)),
                  after: moneyExact(totalOf(review.budget)),
                })}
              </span>
              {review.changes.length === 0 ? (
                <span className="text-muted">{t("budgetDecision.noChanges")}</span>
              ) : (
                <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
                  {review.changes.map((c) => (
                    <li key={c.category}>
                      {t("budgetDecision.change", {
                        category: c.category,
                        before: moneyExact(c.before_cents),
                        after: moneyExact(c.after_cents),
                      })}
                    </li>
                  ))}
                </ul>
              )}
            </div>
          ) : (
            <span className="text-muted">{t("budgetDecision.first")}</span>
          )}
          {/* Di una nuova versione il perché si legge già in SigningFacts. */}
          {review.budget.note && !(review.basis && review.previous?.status === "approved") && (
            <p className="m-0 text-muted">{t("budgetDecision.note", { note: review.budget.note })}</p>
          )}
          {review.can_set_amount && (
            <ApprovedAmount
              key={`${stepId}-${review.budget.approved_target_cents ?? "x"}`}
              stepId={stepId}
              review={review}
            />
          )}
        </div>
      )}
    </div>
  );
}
