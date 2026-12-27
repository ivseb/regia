import { financeApi, type Budget, type BudgetKind, type FinOverview } from "../../api";
import { useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { SubmitError } from "../approvals/SubmitError";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { BudgetSource } from "../budget/BudgetSource";
import { moneyExact } from "../../lib/money";
import { fmtMonth, versionLabel, money } from "../../components/finance-ui";
import { WithdrawApproval } from "../approvals/WithdrawApproval";
import { BudgetChiDecide } from "../budget/BudgetChiDecide";
import { Markdown } from "../../components/markdown";
import { Field, OutcomeTag, Status, Table, Td, Th, useInvalidate, type WithOutcome } from "./finance-parts";
import { type EditLine, toEdit, fromEdit, sourceLines } from "./budget-lines";
import { LinesEditor } from "./BudgetLines";

export function BudgetDetail({
  id,
  ov,
  unsent,
  onClose,
  onSelect,
}: {
  id: string;
  ov: FinOverview;
  unsent?: unknown;
  onClose: () => void;
  onSelect: (id: string) => void;
}) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const b = useQuery({ queryKey: ["finance", "budget", id], queryFn: () => financeApi.budget(id) });
  const [lines, setLines] = useState<EditLine[] | null>(null);
  const [note, setNote] = useState("");
  useEffect(() => {
    if (b.data) {
      setLines(b.data.lines?.map(toEdit) ?? []);
      setNote(b.data.note);
    }
  }, [b.data]);
  const invalidate = useInvalidate();
  const save = useMutation({
    mutationFn: () => financeApi.saveLines(id, (lines ?? []).map(fromEdit), note),
    onSuccess: invalidate,
  });
  const submit = useMutation({
    mutationFn: async () => {
      await financeApi.saveLines(id, (lines ?? []).map(fromEdit), note);
      return financeApi.submitBudget(id);
    },
    onSuccess: invalidate,
  });
  const del = useMutation({
    mutationFn: () => financeApi.deleteBudget(id),
    onSuccess: () => {
      invalidate();
      onClose();
    },
  });
  const derive = useSingleSubmission({
    mutationFn: (kind: BudgetKind) =>
      financeApi.createBudget({ element: b.data!.element_id, fiscal_year_id: b.data!.fiscal_year_id, kind }),
    onSuccess: (nb) => {
      invalidate();
      onSelect(nb.id);
    },
  });
  if (b.error) return <ErrorNote error={b.error} />;
  if (!b.data || !lines) return null;
  const d: Budget = b.data;
  return (
    <section
      aria-label={t("budget.fin.budgetDetail", { key: d.element_key, version: d.version })}
      className="flex flex-col gap-3 border-l-2 border-accent pl-4"
    >
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <h3 className="m-0 text-[17px] font-bold">
          <Link
            to="/e/$key"
            params={{ key: d.element_key }}
            className="font-mono text-accent no-underline hover:underline"
          >
            {d.element_key}
          </Link>{" "}
          {versionLabel(d.version, d.kind)}
        </h3>
        <Status s={d.status} />
        <OutcomeTag b={d as WithOutcome} />
        <button className="ml-auto text-[12px] text-muted underline hover:text-fg" onClick={onClose}>
          {t("budget.fin.close")}
        </button>
      </div>
      {d.decision_note && d.status === "draft" && (
        <div className="flex flex-col gap-0.5 border-l-2 border-danger pl-3 text-[13px]">
          <span className="font-semibold" data-testid="decision-note-head">
            {t(
              `budget.plafond.note.${(d as WithOutcome).last_outcome ?? (d.approval_status === "cancelled" ? "withdrawn" : "rejected")}`,
            )}
          </span>
          <Markdown text={d.decision_note} />
        </div>
      )}
      {(d as Budget & { presented_cents?: number | null }).presented_cents != null && d.status !== "draft" && (
        <p className="m-0 text-[13px] font-semibold" data-testid="budget-ridotto">
          {t("budget.importo.reduced", {
            presented: moneyExact((d as Budget & { presented_cents?: number | null }).presented_cents),
            approved: moneyExact(d.total_cents),
          })}
        </p>
      )}
      {d.status === "submitted" && (
        <div className="flex flex-col gap-2">
          <BudgetChiDecide elementKey={d.element_key} requestId={d.approval_request_id} onDone={invalidate} />
          {ov.can_write && d.approval_request_id && (
            <WithdrawApproval requestId={d.approval_request_id} kind="budget" onDone={invalidate} />
          )}
        </div>
      )}
      <BudgetSource
        cur={cur}
        canWrite={ov.can_write}
        kind={d.kind}
        budget={{ id: d.id, status: d.status }}
        lines={sourceLines(lines)}
      />
      {d.can_edit ? (
        <form
          className="flex flex-col gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <LinesEditor ov={ov} lines={lines} setLines={setLines} />
          <Field label={t("budget.fin.nota")}>
            <input className="field" value={note} onChange={(e) => setNote(e.target.value)} />
          </Field>
          <div className="flex flex-wrap gap-2">
            <button className="btn" disabled={save.isPending}>
              {t("budget.fin.saveTheDraft")}
            </button>
            <button
              type="button"
              className="btn btn-primary"
              disabled={submit.isPending || lines.length === 0}
              onClick={() => submit.mutate()}
            >
              {d.kind === "forecast" ? t("budget.fin.publishForecast") : t("budget.fin.sendApproval")}
            </button>
            <button type="button" className="btn btn-danger" disabled={del.isPending} onClick={() => del.mutate()}>
              {t("budget.fin.deleteDraft")}
            </button>
          </div>
        </form>
      ) : (
        <Table
          head={
            <>
              <Th>{t("budget.fin.categoria")}</Th>
              <Th hide="hidden sm:table-cell">{t("budget.fin.mese")}</Th>
              <Th hide="hidden md:table-cell">{t("budget.fin.fonte")}</Th>
              <Th right>{t("budget.fin.importo")}</Th>
              <Th right>{t("budget.fin.real")}</Th>
            </>
          }
        >
          {d.lines?.map((l) => (
            <tr key={l.id} className="border-b border-hair">
              <Td>
                {l.category} <span className="font-mono text-[10.5px] text-muted uppercase">{l.nature}</span>
              </Td>
              <Td hide="hidden sm:table-cell">{l.period ? fmtMonth(l.period) : t("budget.fin.wholeYear")}</Td>
              <Td hide="hidden md:table-cell">{l.funding_source ?? "—"}</Td>
              <Td right mono>
                {money(l.amount_cents, cur, true)}
              </Td>
              <Td right mono className={l.effective_cents !== l.amount_cents ? "font-semibold" : "text-muted"}>
                {money(l.effective_cents, cur, true)}
                {l.pending_out_cents > 0 && (
                  <span className="block text-[11px] font-normal text-accent">
                    −{money(l.pending_out_cents, cur, true)} {t("budget.fin.pendingLabel")}
                  </span>
                )}
              </Td>
            </tr>
          ))}
        </Table>
      )}
      {ov.can_write && d.status === "approved" && (
        <div className="flex flex-wrap gap-2">
          {d.kind !== "forecast" && (
            <button className="btn" disabled={derive.isPending} onClick={() => derive.mutate("revised")}>
              {t("budget.fin.newReview")}
            </button>
          )}
          <button className="btn" disabled={derive.isPending} onClick={() => derive.mutate("forecast")}>
            {t("budget.fin.newForecastToFinish")}
          </button>
        </div>
      )}
      <SubmitError
        error={save.error ?? submit.error ?? del.error ?? derive.error ?? (submit.isIdle ? unsent : undefined)}
        elementKey={d.element_key}
      />
    </section>
  );
}
