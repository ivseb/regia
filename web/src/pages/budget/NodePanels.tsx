// Dentro un'area aperta: la storia dei suoi importi, che cosa succede a fine periodo e la nota.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { budgetApi, type AllocationNode, type BudgetPeriod, type EndPolicy } from "../../api";
import { fmtDateTime } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { OptionSelect } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { Field, mny, signed } from "./budget-ui";

/** Storia del nodo: ogni variazione è un movimento immutabile. */
export function History({ node, cur }: { node: AllocationNode; cur: string }) {
  const t = useT();
  const q = useQuery({ queryKey: ["budget", "movements", node.id], queryFn: () => budgetApi.movements(node.id) });
  if (q.isPending) return <Loading rows={2} />;
  return (
    <div className="flex flex-col gap-2">
      <ErrorNote error={q.error} />
      {q.data && q.data.items.length === 0 && <p className="m-0 text-muted">{t("budget.history.empty")}</p>}
      {q.data && q.data.items.length > 0 && (
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-[12.5px] tabular">
            <caption className="sr-only">{t("budget.history.caption", { name: node.label })}</caption>
            <thead>
              <tr className="label text-left">
                <th scope="col" className="border-b-2 border-rule py-1 pr-2">
                  {t("budget.history.when")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-2 py-1">
                  {t("budget.history.kind")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-2 py-1 text-right">
                  {t("budget.history.amount")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-2 py-1 text-right">
                  {t("budget.history.balance")}
                </th>
                <th scope="col" className="hidden border-b-2 border-rule px-2 py-1 sm:table-cell">
                  {t("budget.history.reason")}
                </th>
              </tr>
            </thead>
            <tbody>
              {[...q.data.items].reverse().map((m) => (
                <tr key={m.id} className="border-b border-hair align-top">
                  <td className="py-1 pr-2 whitespace-nowrap">
                    {fmtDateTime(m.created_at)}
                    {m.created_by && <span className="block text-[11px] text-muted">{m.created_by}</span>}
                  </td>
                  <td className="px-2 py-1">
                    {t(`budget.mov.${m.kind}`)}
                    {m.counterpart && <span className="block text-[11px] text-muted">{m.counterpart}</span>}
                  </td>
                  <td className={`px-2 py-1 text-right font-mono ${m.amount_cents < 0 ? "text-danger" : ""}`}>
                    {signed(m.amount_cents, cur)}
                  </td>
                  <td className="px-2 py-1 text-right font-mono">{mny(m.balance_cents, cur)}</td>
                  <td className="hidden px-2 py-1 text-muted sm:table-cell">{m.reason}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

/** Dettagli del nodo: politica di fine periodo, nota, archiviazione. */
export function NodeDetails({
  node,
  period,
  canFinance,
  onDone,
}: {
  node: AllocationNode;
  period: BudgetPeriod;
  canFinance: boolean;
  onDone: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [policy, setPolicy] = useState<string>(node.end_policy ?? "");
  const [note, setNote] = useState(node.note ?? "");
  const save = useMutation({
    mutationFn: () =>
      budgetApi.patchNode(node.id, { note, ...(canFinance ? { end_policy: policy as EndPolicy | "" } : {}) }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["budget"] });
      onDone();
    },
  });
  const archive = useMutation({
    mutationFn: () => budgetApi.patchNode(node.id, { archived: !node.archived }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["budget"] });
      onDone();
    },
  });
  return (
    <form
      className="grid gap-3 sm:grid-cols-2 lg:grid-cols-[14rem_minmax(0,1fr)_auto] lg:items-end"
      aria-label={t("budget.node.heading", { name: node.label })}
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      {canFinance && (
        <Field label={t("budget.node.policy")}>
          <OptionSelect
            value={policy}
            onChange={setPolicy}
            noneLabel={t("budget.node.policyTenant")}
            options={(["return", "carry", "lapse"] as const).map((p) => ({ value: p, label: t(`budget.policy.${p}`) }))}
          />
        </Field>
      )}
      <Field label={t("budget.node.note")}>
        <input className="field" value={note} onChange={(e) => setNote(e.target.value)} />
      </Field>
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {t("budget.node.save")}
        </button>
        {node.kind !== "root" && period.status !== "closed" && (
          <button
            type="button"
            className="btn btn-danger"
            disabled={archive.isPending}
            onClick={() => archive.mutate()}
          >
            {node.archived ? t("budget.node.restore") : t("budget.node.archive")}
          </button>
        )}
      </div>
      <p className="m-0 text-[12px] text-muted sm:col-span-2 lg:col-span-3">{t("budget.node.archiveHelp")}</p>
      <div className="sm:col-span-2 lg:col-span-3">
        <ErrorNote error={save.error ?? archive.error} />
      </div>
    </form>
  );
}
