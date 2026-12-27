import { MoneyInput } from "../../components/MoneyInput";
import { DecisionPath } from "../approvals/DecisionPath";
import { call, financeApi, type Budget, type FinOverview } from "../../api";
import { Select } from "../../components/select";
import { useState, type FormEvent } from "react";
import { useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { ErrorNote, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { parseAmount } from "../../lib/money";
import { ConfidentialEntry, fmtMonth, money } from "../../components/finance-ui";
import { WithdrawApproval } from "../approvals/WithdrawApproval";
import { OpenApproval } from "../budget/BudgetChiDecide";
import { Field, Status, Table, Td, Th, useInvalidate } from "./finance-parts";

export function LineMoves({ ov, fyID, budgets }: { ov: FinOverview; fyID: string; budgets: Budget[] }) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const list = useQuery({ queryKey: ["finance", "transfers", fyID], queryFn: () => financeApi.transfers(fyID) });
  const approved = budgets.filter((b) => b.status === "approved" && b.kind !== "forecast" && !b.restricted);
  const [fromB, setFromB] = useState("");
  const [toB, setToB] = useState("");
  const [fromL, setFromL] = useState("");
  const [toL, setToL] = useState("");
  const [amount, setAmount] = useState("");
  const [reason, setReason] = useState("");
  const cents = parseAmount(amount) ?? 0;
  const route = useQuery({
    queryKey: ["finance", "transfer-preview", fromL, cents],
    enabled: !!fromL && cents > 0,
    queryFn: () =>
      call<import("../../api/projectsApi").DecisionRoute | null>("POST", "/finance/transfers/preview", {
        from_line_id: fromL,
        amount_cents: cents,
      }),
  });
  const fromD = useQuery({
    queryKey: ["finance", "budget", fromB],
    queryFn: () => financeApi.budget(fromB),
    enabled: !!fromB,
  });
  const toD = useQuery({ queryKey: ["finance", "budget", toB], queryFn: () => financeApi.budget(toB), enabled: !!toB });
  const invalidate = useInvalidate();
  const create = useSingleSubmission({
    mutationFn: () =>
      financeApi.createTransfer({
        from_line_id: fromL,
        to_line_id: toL,
        amount_cents: parseAmount(amount) ?? 0,
        reason,
      }),
    onSuccess: () => {
      invalidate();
      setAmount("");
      setReason("");
    },
  });
  const lineOpt = (b?: Budget) =>
    b?.lines?.map((l) => (
      <option key={l.id} value={l.id}>
        {l.category}
        {l.period ? ` · ${fmtMonth(l.period)}` : ""} ·{" "}
        {t("budget.fin.available", { amount: money(l.effective_cents - l.pending_out_cents, cur, true) })}
      </option>
    ));
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle>{t("budget.fin.trasferimenti")}</SectionTitle>
      <ErrorNote error={list.error} />
      <Table
        head={
          <>
            <Th>{t("budget.fin.data")}</Th>
            <Th>Da</Th>
            <Th>A</Th>
            <Th right>{t("budget.fin.importo")}</Th>
            <Th>{t("budget.fin.stato")}</Th>
            <Th hide="hidden md:table-cell">{t("budget.fin.motivazione")}</Th>
          </>
        }
        empty={list.data && list.data.items.length === 0 ? t("budget.fin.noTransfers") : undefined}
      >
        {list.data?.items.map((t) => (
          <tr key={t.id} className="border-b border-hair">
            <Td mono>{date(t.created_at)}</Td>
            <Td>
              {t.from_restricted ? (
                <ConfidentialEntry />
              ) : (
                <span className="font-mono text-accent">{t.from_element}</span>
              )}{" "}
              <span className="text-muted">{t.from_category}</span>
            </Td>
            <Td>
              {t.to_restricted ? <ConfidentialEntry /> : <span className="font-mono text-accent">{t.to_element}</span>}{" "}
              <span className="text-muted">{t.to_category}</span>
            </Td>
            <Td right mono>
              {money(t.amount_cents, cur, true)}
            </Td>
            <Td>
              <Status s={t.status} />
              {t.decided_by && <span className="block text-[11.5px] text-muted">{t.decided_by}</span>}
              {ov.can_write && t.status === "pending" && t.approval_request_id && (
                <WithdrawApproval requestId={t.approval_request_id} kind="transfer" onDone={invalidate} short />
              )}
              {t.status === "pending" && t.approval_request_id && !t.from_restricted && (
                <OpenApproval elementKey={t.from_element} />
              )}
            </Td>
            <Td hide="hidden md:table-cell">
              <span className="block max-w-80 break-words">{t.reason}</span>
            </Td>
          </tr>
        ))}
      </Table>
      {ov.can_write && approved.length > 0 && (
        <form
          className="grid gap-3 border-t border-hair pt-3 sm:grid-cols-2 lg:grid-cols-4 lg:items-end"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            create.mutate();
          }}
        >
          <Field label={t("budget.fin.daBudget")}>
            <Select
              className="field"
              required
              value={fromB}
              onChange={(e) => {
                setFromB(e.target.value);
                setFromL("");
              }}
            >
              <option value="">—</option>
              {approved.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.element_key} v{b.version}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t("budget.fin.sourceRow")}>
            <Select className="field" required value={fromL} onChange={(e) => setFromL(e.target.value)}>
              <option value="">—</option>
              {lineOpt(fromD.data)}
            </Select>
          </Field>
          <Field label={t("budget.fin.aBudget")}>
            <Select
              className="field"
              required
              value={toB}
              onChange={(e) => {
                setToB(e.target.value);
                setToL("");
              }}
            >
              <option value="">—</option>
              {approved.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.element_key} v{b.version}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t("budget.fin.targetRow")}>
            <Select className="field" required value={toL} onChange={(e) => setToL(e.target.value)}>
              <option value="">—</option>
              {lineOpt(toD.data)?.filter((o) => o.key !== fromL)}
            </Select>
          </Field>
          <Field label={t("budget.fin.amountLabel", { currency: cur })}>
            <MoneyInput required value={amount} onValue={setAmount} />
          </Field>
          <Field label={t("budget.fin.reasonRequiredInAudit")} wide>
            <input className="field" required value={reason} onChange={(e) => setReason(e.target.value)} />
          </Field>
          <button className="btn btn-primary justify-center" disabled={create.isPending || !reason.trim()}>
            {t("budget.fin.transferIt")}
          </button>
          <p className="m-0 text-[12px] text-muted sm:col-span-2 lg:col-span-4">
            {route.data ? (
              route.data.entries.length ? (
                <DecisionPath route={route.data} />
              ) : route.data.limit ? (
                t("projects.governance.threshold", { amount: (route.data.limit / 100).toLocaleString(), cur })
              ) : (
                t("projects.governance.noSign")
              )
            ) : (
              t("budget.fin.transferHelp")
            )}
          </p>
          <div className="sm:col-span-2 lg:col-span-4">
            <ErrorNote error={create.error} />
          </div>
        </form>
      )}
    </section>
  );
}
