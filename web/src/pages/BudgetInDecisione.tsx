// Le righe del budget per chi lo decide (verifica di usabilità, G6; internal/api/approvazioni_budget.go):
// lo sponsor non ha il permesso della finanza, ma vede le voci della versione in decisione e cosa cambia
// rispetto alla precedente.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call, type Budget } from "../api";
import { ErrorNote, Loading } from "../ui";
import { moneyExact } from "../money";
import { useT } from "../i18n/react";
import { centsToInput, fmtMonth, parseMoney, versionLabel } from "./finance-ui";

type BudgetReview = {
  /** Chi guarda decide l'ultimo passo e può indicare un importo approvato più basso (G9). */
  can_set_amount?: boolean;
  budget: Budget & { approved_target_cents?: number | null; presented_cents?: number | null };
  previous: Budget | null;
  changes: { category: string; before_cents: number; after_cents: number }[];
};

const budgetOfStep = (stepId: string) =>
  call<BudgetReview>("GET", `/approvals/steps/${encodeURIComponent(stepId)}/budget`);

const setApprovedAmount = (stepId: string, cents: number | null) =>
  call<{ presented_cents: number; approved_cents: number | null }>(
    "PUT",
    `/approvals/steps/${encodeURIComponent(stepId)}/approved-amount`,
    { approved_cents: cents },
  );

/** «Importo approvato» (G9): chi chiude la catena può approvare meno del presentato, prima di decidere. */
function ImportoApprovato({ stepId, review }: { stepId: string; review: BudgetReview }) {
  const t = useT();
  const qc = useQueryClient();
  const presented = review.budget.total_cents;
  const target = review.budget.approved_target_cents ?? null;
  const [text, setText] = useState(target != null ? centsToInput(target) : "");
  const [msg, setMsg] = useState("");
  const save = useMutation({
    mutationFn: (cents: number | null) => setApprovedAmount(stepId, cents),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["approval-budget", stepId] }),
  });
  const submit = (clear: boolean) => {
    setMsg("");
    if (clear || text.trim() === "") {
      setText("");
      save.mutate(null);
      return;
    }
    const cents = parseMoney(text);
    if (cents == null || cents <= 0) return setMsg(t("budget.importo.invalid"));
    if (cents > presented) return setMsg(t("budget.importo.tooHigh", { presented: moneyExact(presented) }));
    save.mutate(cents);
  };
  const inputId = `importo-${stepId}`;
  return (
    <div className="flex flex-col gap-1.5 border-t border-hair pt-2" data-testid="importo-approvato">
      <label htmlFor={inputId} className="text-[12.5px] font-semibold">
        {t("budget.importo.label")}
      </label>
      <div className="flex flex-wrap items-center gap-2">
        <input
          id={inputId}
          inputMode="decimal"
          className="w-40 border border-rule bg-bg px-2 py-1 text-right font-mono max-md:min-h-11"
          value={text}
          placeholder={centsToInput(presented)}
          aria-describedby={`${inputId}-h`}
          onChange={(e) => setText(e.target.value)}
        />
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

export function BudgetInDecisione({ stepId, defaultOpen = false }: { stepId: string; defaultOpen?: boolean }) {
  const t = useT();
  const [open, setOpen] = useState(defaultOpen);
  const q = useQuery({
    queryKey: ["approval-budget", stepId],
    queryFn: () => budgetOfStep(stepId),
    enabled: open,
    staleTime: 30_000,
  });
  return (
    <div className="flex flex-col gap-2" data-testid="budget-in-decisione">
      <button
        type="button"
        className="self-start text-[12.5px] font-semibold text-accent underline"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {open ? t("budgetDecisione.hide") : t("budgetDecisione.show")}
      </button>
      {open && q.isPending && <Loading className="text-muted" />}
      {open && q.error && <ErrorNote error={q.error} />}
      {open && q.data && (
        <div className="flex flex-col gap-2 text-[13px]">
          <table className="w-full border-collapse">
            <caption className="sr-only">
              {t("budgetDecisione.caption", { version: versionLabel(q.data.budget.version, q.data.budget.kind) })}
            </caption>
            <thead>
              <tr className="text-left text-[12px] text-muted">
                <th className="border-b border-hair py-1 font-normal">{t("budgetDecisione.category")}</th>
                <th className="hidden border-b border-hair py-1 font-normal sm:table-cell">
                  {t("budgetDecisione.period")}
                </th>
                <th className="border-b border-hair py-1 text-right font-normal">{t("budgetDecisione.amount")}</th>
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
              <tr>
                <td className="py-1 font-semibold">{t("budgetDecisione.total")}</td>
                <td className="hidden sm:table-cell" />
                <td className="py-1 text-right font-semibold tabular">{moneyExact(q.data.budget.total_cents)}</td>
              </tr>
            </tbody>
          </table>
          {q.data.previous ? (
            <div className="flex flex-col gap-1">
              <span className="font-semibold">
                {t("budgetDecisione.vsPrevious", {
                  version: versionLabel(q.data.previous.version, q.data.previous.kind),
                  before: moneyExact(q.data.previous.total_cents),
                  after: moneyExact(q.data.budget.total_cents),
                })}
              </span>
              {q.data.changes.length === 0 ? (
                <span className="text-muted">{t("budgetDecisione.noChanges")}</span>
              ) : (
                <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
                  {q.data.changes.map((c) => (
                    <li key={c.category}>
                      {t("budgetDecisione.change", {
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
            <span className="text-muted">{t("budgetDecisione.first")}</span>
          )}
          {q.data.budget.note && (
            <p className="m-0 text-muted">{t("budgetDecisione.note", { note: q.data.budget.note })}</p>
          )}
          {q.data.can_set_amount && (
            <ImportoApprovato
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
