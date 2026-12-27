import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { budgetApi, type AllocationNode, type BudgetPeriod, type OrgUnitNode } from "../../api";
import { MoneyInput } from "../../components/MoneyInput";
import { ErrorNote, useExitWarning } from "../../components/ui";
import { useT } from "../../i18n/react";
import { parseAmount } from "../../lib/money";
import { AreaTable } from "./AreaTable";
import type { AreasSaved } from "./DivideYear";
import { areaChanges, areaRows, areaSums, savedTexts, type AreaTexts } from "./areas-model";
import { Field, mny } from "./budget-ui";

/** Chi guida un'area: quanto ha ricevuto, la divisione tra i suoi reparti e la richiesta di altri soldi. */
export function MyArea({
  node,
  nodes,
  units,
  period,
  cur,
  onSaved,
}: {
  node: AllocationNode;
  nodes: AllocationNode[];
  units: OrgUnitNode[];
  period: BudgetPeriod;
  cur: string;
  onSaved: (r: AreasSaved) => void;
}) {
  const t = useT();
  const rows = areaRows(units, nodes, node.org_unit_id!);
  const divided = rows.some((r) => r.saved > 0);
  const [panel, setPanel] = useState<"divide" | "ask" | "">(divided || !rows.length ? "" : "divide");
  const open = period.status === "open";
  return (
    <section className="flex max-w-3xl flex-col gap-4" aria-label={node.label} data-testid="la-mia-area">
      <dl className="m-0 flex flex-wrap gap-x-10 gap-y-3">
        <div>
          <dt className="text-[12.5px]">{t("budgetAreas.mine.given", { year: period.name })}</dt>
          <dd className="m-0 text-[22px] font-bold tabular">{mny(node.allocated_cents, cur)}</dd>
        </div>
        {divided && panel !== "divide" && (
          <div>
            <dt className="text-[12.5px]">{t("budgetAreas.mine.left")}</dt>
            <dd className="m-0 text-[22px] font-bold tabular">
              {mny(node.allocated_cents - node.distributed_cents, cur)}
            </dd>
          </div>
        )}
      </dl>
      {open && (
        <p className="m-0 flex flex-wrap gap-2">
          {rows.length > 0 && panel !== "divide" && (
            <button type="button" className="btn" onClick={() => setPanel("divide")}>
              {t(divided ? "budgetAreas.mine.changeDivision" : "budgetAreas.mine.divide")}
            </button>
          )}
          {panel !== "ask" && (
            <button type="button" className="btn" onClick={() => setPanel("ask")}>
              {t("budgetAreas.mine.ask")}
            </button>
          )}
        </p>
      )}
      {open && panel === "ask" && <AskMoney node={node} onClose={() => setPanel("")} />}
      {open && panel === "divide" && (
        <DivideArea
          node={node}
          rows={rows}
          period={period}
          cur={cur}
          onSaved={(r) => {
            setPanel("");
            onSaved(r);
          }}
          onCancel={() => setPanel("")}
        />
      )}
    </section>
  );
}

function DivideArea({
  node,
  rows,
  period,
  cur,
  onSaved,
  onCancel,
}: {
  node: AllocationNode;
  rows: ReturnType<typeof areaRows>;
  period: BudgetPeriod;
  cur: string;
  onSaved: (r: AreasSaved) => void;
  onCancel: () => void;
}) {
  const t = useT();
  const [changed, setChanged] = useState<AreaTexts>({});
  const texts = { ...savedTexts(rows), ...changed };
  const sums = areaSums(rows, texts);
  const changes = areaChanges(rows, sums, null);
  const left = node.allocated_cents - sums.total;
  const areaOver = [...sums.left.values()].some((v) => v < 0);
  const free = useExitWarning(changes.length > 0);
  const save = useMutation({
    mutationFn: () => budgetApi.saveAreas(period.id, { areas: changes }),
    onSuccess: (r) => {
      free();
      onSaved({ ...r, assigned: true });
    },
  });
  return (
    <form
      className="flex flex-col gap-3"
      aria-label={t("budgetAreas.mine.divide")}
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <AreaTable
        rows={rows}
        texts={texts}
        onTexts={(x) => setChanged((c) => ({ ...c, ...x }))}
        sums={sums}
        natures={null}
        onNature={() => undefined}
        cur={cur}
        firstColumn={t("budgetAreas.col.unit")}
      />
      <p className="m-0" aria-live="polite">
        {t("budgetAreas.mine.left")}:{" "}
        <strong className={`tabular ${left < 0 ? "text-danger" : ""}`}>
          {left < 0 ? t("budgetAreas.tooMuch", { amount: mny(-left, cur) }) : mny(left, cur)}
        </strong>
        {areaOver && <span className="ml-3 font-semibold text-danger">{t("budgetAreas.foot.areaOver")}</span>}
      </p>
      <p className="m-0 text-[13px] text-muted">{t("budgetAreas.mine.help")}</p>
      <p className="m-0 flex flex-wrap gap-2">
        <button
          className="btn btn-primary"
          disabled={!changes.length || left < 0 || areaOver || sums.unreadable.length > 0 || save.isPending}
        >
          {t("budgetAreas.mine.assign")}
        </button>
        <button type="button" className="btn" onClick={onCancel}>
          {t("common.cancel")}
        </button>
      </p>
      <ErrorNote error={save.error} />
    </form>
  );
}

function AskMoney({ node, onClose }: { node: AllocationNode; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [amount, setAmount] = useState("");
  const [reason, setReason] = useState("");
  const ask = useMutation({
    mutationFn: () => budgetApi.askMoney(node.id, parseAmount(amount) ?? 0, reason),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["budget"] }),
  });
  if (ask.isSuccess)
    return (
      <p role="status" className="m-0 font-semibold text-ok">
        {t("budgetAreas.ask.sent")}
      </p>
    );
  return (
    <form
      className="flex flex-wrap items-end gap-3 border-l-2 border-accent bg-side/50 px-4 py-3"
      aria-label={t("budgetAreas.mine.ask")}
      onSubmit={(e) => {
        e.preventDefault();
        ask.mutate();
      }}
    >
      <Field label={t("budgetAreas.ask.amount")}>
        <MoneyInput className="w-40" required value={amount} onValue={setAmount} />
      </Field>
      <Field label={t("budgetAreas.ask.reason")} className="min-w-60 flex-1">
        <input className="field" required value={reason} onChange={(e) => setReason(e.target.value)} />
      </Field>
      <button className="btn btn-primary" disabled={ask.isPending || !(parseAmount(amount) ?? 0) || !reason.trim()}>
        {t("budgetAreas.ask.go")}
      </button>
      <button type="button" className="btn" onClick={onClose}>
        {t("common.cancel")}
      </button>
      <ErrorNote error={ask.error} />
    </form>
  );
}
