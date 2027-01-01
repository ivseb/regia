// Le righe del budget per chi lo decide (internal/api/budget_approvals.go):
// lo sponsor non ha il permesso della finanza, ma vede le voci della versione in decisione e cosa cambia
// rispetto alla precedente.
import { MoneyInput } from "../../components/MoneyInput";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call, type Budget, type BudgetDecided } from "../../api";
import { ErrorNote, Loading } from "../../components/ui";
import { amountText, moneyExact, parseAmount } from "../../lib/money";
import { useT } from "../../i18n/react";
import { fmtMonth, versionLabel } from "../../components/finance-ui";
import type { SigningBasis } from "../../api/signingBasis";
import { SigningFacts } from "./SigningFacts";
import { laterTotals } from "./sheet-model";

type BudgetReview = {
  /** Chi guarda decide l'ultimo passo e può indicare un importo approvato più basso. */
  can_set_amount?: boolean;
  budget: Budget;
  previous: Budget | null;
  decided: BudgetDecided | null;
  /** Solo finché il budget aspetta una firma. */
  basis: SigningBasis | null;
  changes: { category: string; before_cents: number; after_cents: number }[];
};

/** Si firma tutto, anche ciò che resta promesso per gli anni dopo. */
const totalOf = (b: Budget) => b.total_cents + b.later_cents;

const budgetOfStep = (stepId: string) =>
  call<BudgetReview>("GET", `/approvals/steps/${encodeURIComponent(stepId)}/budget`);

const setApprovedAmount = (stepId: string, cents: number | null, reason: string) =>
  call<{ presented_cents: number; approved_cents: number | null }>(
    "PUT",
    `/approvals/steps/${encodeURIComponent(stepId)}/approved-amount`,
    { approved_cents: cents, reason },
  );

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

export function BudgetInDecision({ stepId, defaultOpen = false }: { stepId: string; defaultOpen?: boolean }) {
  const t = useT();
  const [open, setOpen] = useState(defaultOpen);
  const q = useQuery({
    queryKey: ["approval-budget", stepId],
    queryFn: () => budgetOfStep(stepId),
    staleTime: 30_000,
  });
  return (
    <div className="flex flex-col gap-2" data-testid="budget-in-decisione">
      {q.data?.basis && (
        <SigningFacts basis={q.data.basis} budget={q.data.budget} previous={q.data.previous} decided={q.data.decided} />
      )}
      <button
        type="button"
        className="self-start text-[12.5px] font-semibold text-accent underline"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {open ? t("budgetDecision.hide") : t("budgetDecision.show")}
      </button>
      {open && q.isPending && <Loading className="text-muted" />}
      {open && q.error && <ErrorNote error={q.error} />}
      {open && q.data && (
        <div className="flex flex-col gap-2 text-[13px]">
          <table className="w-full border-collapse">
            <caption className="sr-only">
              {t("budgetDecision.caption", { version: versionLabel(q.data.budget.version, q.data.budget.kind) })}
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
              {(q.data.budget.lines ?? []).map((l) => (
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
              {laterTotals(q.data.budget).map((y) => (
                <tr key={y.name}>
                  <td className="border-b border-hair py-1">{t("requestBudget.laterTotal", { year: y.name })}</td>
                  <td className="hidden border-b border-hair sm:table-cell" />
                  <td className="border-b border-hair py-1 text-right tabular">{moneyExact(y.cents)}</td>
                </tr>
              ))}
              <tr>
                <td className="py-1 font-semibold">{t("budgetDecision.total")}</td>
                <td className="hidden sm:table-cell" />
                <td className="py-1 text-right font-semibold tabular">{moneyExact(totalOf(q.data.budget))}</td>
              </tr>
            </tbody>
          </table>
          {q.data.budget.payer && <p className="m-0">{t("requestBudget.fromChosen", { area: q.data.budget.payer })}</p>}
          {q.data.previous ? (
            <div className="flex flex-col gap-1">
              <span className="font-semibold">
                {t("budgetDecision.vsPrevious", {
                  version: versionLabel(q.data.previous.version, q.data.previous.kind),
                  before: moneyExact(totalOf(q.data.previous)),
                  after: moneyExact(totalOf(q.data.budget)),
                })}
              </span>
              {q.data.changes.length === 0 ? (
                <span className="text-muted">{t("budgetDecision.noChanges")}</span>
              ) : (
                <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
                  {q.data.changes.map((c) => (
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
          {q.data.budget.note && !(q.data.basis && q.data.previous?.status === "approved") && (
            <p className="m-0 text-muted">{t("budgetDecision.note", { note: q.data.budget.note })}</p>
          )}
          {q.data.can_set_amount && (
            <ApprovedAmount
              key={`${stepId}-${q.data.budget.approved_target_cents ?? "x"}`}
              stepId={stepId}
              review={q.data}
            />
          )}
        </div>
      )}
    </div>
  );
}
