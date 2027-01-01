import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { previewTransfer } from "../../api/transferApi";
import { financeApi, type Budget, type BudgetLine, type FinOverview, type Transfer } from "../../api";
import type { DecisionRoute } from "../../api/projectsApi";
import { MoneyInput } from "../../components/MoneyInput";
import { ConfidentialEntry, fmtMonth } from "../../components/finance-ui";
import { Select } from "../../components/select";
import { ErrorNote, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { moneyExact, parseAmount } from "../../lib/money";
import { DecisionPath } from "../approvals/DecisionPath";
import { WithdrawApproval } from "../approvals/WithdrawApproval";
import { OpenApproval } from "../budget/BudgetChiDecide";
import { Field, Status, Table, Td, Th, useInvalidate } from "./finance-parts";

/** I soldi spostati tra le voci dei budget approvati di un lavoro, e il modulo per spostarne altri. */
export function LineMoves({ ov, fyID, budgets }: { ov: FinOverview; fyID: string; budgets: Budget[] }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [done, setDone] = useState<Transfer | null>(null);
  const list = useQuery({ queryKey: ["finance", "transfers", fyID], queryFn: () => financeApi.transfers(fyID) });
  const keys = new Set(budgets.filter((b) => !b.restricted).map((b) => b.element_key));
  const items = (list.data?.items ?? []).filter((m) => keys.has(m.from_element) || keys.has(m.to_element));
  const approved = budgets.find((b) => b.status === "approved" && b.kind !== "forecast" && !b.restricted);
  const canMove = ov.can_write && !!approved;
  if (!list.error && items.length === 0 && !canMove) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("budgetVersions.moves.title")}>
      {items.length > 0 && <SectionTitle>{t("budgetVersions.moves.title")}</SectionTitle>}
      <ErrorNote error={list.error} />
      {items.length > 0 && <MoveTable ov={ov} items={items} />}
      {done && (
        <p role="status" className="m-0 text-[13px] font-semibold text-ok">
          {done.status === "pending"
            ? t("budgetVersions.moves.sent")
            : t("budgetVersions.moves.done", { amount: moneyExact(done.amount_cents, ov.settings.base_currency) })}
        </p>
      )}
      {canMove && !open && (
        <button
          type="button"
          className="btn self-start"
          onClick={() => {
            setDone(null);
            setOpen(true);
          }}
        >
          {t("budgetVersions.moves.start")}
        </button>
      )}
      {canMove && open && (
        <MoveForm
          ov={ov}
          fyID={fyID}
          from={approved}
          onClose={() => setOpen(false)}
          onDone={(m) => {
            setDone(m);
            setOpen(false);
          }}
        />
      )}
    </section>
  );
}

function MoveTable({ ov, items }: { ov: FinOverview; items: Transfer[] }) {
  const t = useT();
  const invalidate = useInvalidate();
  const side = (restricted: boolean | undefined, key: string, category: string) => (
    <>
      {restricted ? <ConfidentialEntry /> : <span className="font-mono text-[12px] text-muted">{key}</span>} {category}
    </>
  );
  return (
    <Table
      cards
      head={
        <>
          <Th>{t("budgetVersions.moves.date")}</Th>
          <Th>{t("budgetVersions.moves.from")}</Th>
          <Th>{t("budgetVersions.moves.to")}</Th>
          <Th right>{t("budgetVersions.amount")}</Th>
          <Th>{t("budget.fin.stato")}</Th>
          <Th>{t("budgetVersions.moves.reason")}</Th>
        </>
      }
    >
      {items.map((m) => (
        <tr key={m.id} className="border-b border-hair">
          <Td>{date(m.created_at)}</Td>
          <Td>
            <span className="mr-1 text-muted md:hidden">{t("budgetVersions.moves.from")}</span>
            {side(m.from_restricted, m.from_element, m.from_category)}
          </Td>
          <Td>
            <span className="mr-1 text-muted md:hidden">{t("budgetVersions.moves.to")}</span>
            {side(m.to_restricted, m.to_element, m.to_category)}
          </Td>
          <Td right>{moneyExact(m.amount_cents, ov.settings.base_currency)}</Td>
          <Td>
            <Status s={m.status} />
            {m.decided_by && <span className="block text-[12px] text-muted">{m.decided_by}</span>}
            {ov.can_write && m.status === "pending" && m.approval_request_id && (
              <WithdrawApproval requestId={m.approval_request_id} kind="transfer" onDone={invalidate} short />
            )}
            {m.status === "pending" && m.approval_request_id && !m.from_restricted && (
              <OpenApproval elementKey={m.from_element} />
            )}
          </Td>
          <Td>
            <span className="block max-w-80 break-words">{m.reason}</span>
          </Td>
        </tr>
      ))}
    </Table>
  );
}

/** Chi deve dire di sì, per nome: «PMO (Ada Neri, Ugo Bo)». */
const whoDecides = (r: DecisionRoute) =>
  r.entries
    .map((e) => (e.kind !== "member" && e.names.length ? `${e.label} (${e.names.join(", ")})` : e.label))
    .join(", ");

const free = (l: BudgetLine) => l.effective_cents - l.pending_out_cents;

function useBudgetLines(id: string) {
  return useQuery({ queryKey: ["finance", "budget", id], queryFn: () => financeApi.budget(id), enabled: !!id });
}

function MoveForm({
  ov,
  fyID,
  from,
  onClose,
  onDone,
}: {
  ov: FinOverview;
  fyID: string;
  from: Budget;
  onClose: () => void;
  onDone: (m: Transfer) => void;
}) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const invalidate = useInvalidate();
  const [toBudget, setToBudget] = useState(from.id);
  const [fromLine, setFromLine] = useState("");
  const [toLine, setToLine] = useState("");
  const [amount, setAmount] = useState("");
  const [reason, setReason] = useState("");
  const all = useQuery({
    queryKey: ["finance", "budgets", fyID, ""],
    queryFn: () => financeApi.budgets({ fiscal_year: fyID }),
  });
  const others = (all.data?.items ?? []).filter(
    (b) => b.status === "approved" && b.kind !== "forecast" && !b.restricted && b.id !== from.id,
  );
  const source = useBudgetLines(from.id);
  const target = useBudgetLines(toBudget);
  const line = source.data?.lines?.find((l) => l.id === fromLine);
  const cents = parseAmount(amount) ?? 0;
  const tooMuch = !!line && cents > free(line);
  const route = useQuery({
    queryKey: ["finance", "transfer-preview", fromLine, cents],
    enabled: !!fromLine && cents > 0 && !tooMuch,
    queryFn: () =>
      previewTransfer({
        from_line_id: fromLine,
        amount_cents: cents,
      }),
  });
  const needsYes = !!route.data?.entries.length;
  const create = useSingleSubmission({
    mutationFn: () =>
      financeApi.createTransfer({ from_line_id: fromLine, to_line_id: toLine, amount_cents: cents, reason }),
    onSuccess: (m) => {
      invalidate();
      onDone(m);
    },
  });
  const options = (b: Budget | undefined, withFree: boolean) =>
    b?.lines
      ?.filter((l) => withFree || l.id !== fromLine)
      .map((l) => (
        <option key={l.id} value={l.id}>
          {l.category}
          {l.period ? `, ${fmtMonth(l.period)}` : ""}
          {withFree ? ` (${t("budgetVersions.moves.left", { amount: moneyExact(free(l), cur) })})` : ""}
        </option>
      ));
  return (
    <form
      className="flex max-w-3xl flex-col gap-3 border-t border-hair pt-3"
      aria-label={t("budgetVersions.moves.start")}
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <div className="grid gap-3 sm:grid-cols-2">
        <Field label={t("budgetVersions.moves.fromLine")}>
          <Select
            className="field"
            required
            value={fromLine}
            onChange={(e) => {
              setFromLine(e.target.value);
              if (e.target.value === toLine) setToLine("");
            }}
          >
            <option value="">—</option>
            {options(source.data, true)}
          </Select>
        </Field>
        <Field label={t("budgetVersions.moves.howMuch")}>
          <MoneyInput required value={amount} onValue={setAmount} />
        </Field>
        {others.length > 0 && (
          <Field label={t("budgetVersions.moves.toWork")}>
            <Select
              className="field"
              value={toBudget}
              onChange={(e) => {
                setToBudget(e.target.value);
                setToLine("");
              }}
            >
              <option value={from.id}>{t("budgetVersions.moves.thisOne")}</option>
              {others.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.element_title} ({b.element_key})
                </option>
              ))}
            </Select>
          </Field>
        )}
        <Field label={t("budgetVersions.moves.toLine")}>
          <Select className="field" required value={toLine} onChange={(e) => setToLine(e.target.value)}>
            <option value="">—</option>
            {options(target.data, false)}
          </Select>
        </Field>
      </div>
      <Field label={t("budgetVersions.moves.reason")}>
        <input className="field" required value={reason} onChange={(e) => setReason(e.target.value)} />
      </Field>
      {tooMuch ? (
        <p role="alert" className="m-0 text-[13px] font-semibold text-danger">
          {t("budgetVersions.moves.tooMuch", { amount: moneyExact(free(line), cur) })}
        </p>
      ) : needsYes && route.data ? (
        route.data.gap ? (
          <DecisionPath route={route.data} />
        ) : (
          <p className="m-0 text-[13px]">{t("budgetVersions.moves.after", { who: whoDecides(route.data) })}</p>
        )
      ) : (
        route.isSuccess && <p className="m-0 text-[13px] text-muted">{t("budgetVersions.moves.now")}</p>
      )}
      <div className="flex flex-wrap gap-2">
        <button
          className="btn btn-primary"
          disabled={create.isPending || !fromLine || !toLine || cents <= 0 || tooMuch || !reason.trim()}
        >
          {t(needsYes ? "budgetVersions.moves.ask" : "budgetVersions.moves.go")}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {t("common.cancel")}
        </button>
      </div>
      <ErrorNote error={create.error ?? source.error ?? target.error} />
    </form>
  );
}
