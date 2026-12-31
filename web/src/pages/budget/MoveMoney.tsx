import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { budgetApi, type AllocationNode } from "../../api";
import { MoneyInput } from "../../components/MoneyInput";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { parseAmount } from "../../lib/money";
import { Field, mny } from "./budget-ui";
import { useDecider } from "./TransferRules";

const free = (n: AllocationNode) =>
  Math.max(0, Math.min(n.reserve_cents, n.residual_cents) - n.pending_cents - n.promised_cents);

/** Il nodo più vicino che sta sopra a tutti e due (o è uno dei due). */
function common(a: AllocationNode, b: AllocationNode, nodes: AllocationNode[]): AllocationNode | undefined {
  const byId = new Map(nodes.map((n) => [n.id, n]));
  const chain = new Set<string>();
  for (let n: AllocationNode | undefined = a; n; n = n.parent_id ? byId.get(n.parent_id) : undefined) chain.add(n.id);
  for (let n: AllocationNode | undefined = b; n; n = n.parent_id ? byId.get(n.parent_id) : undefined)
    if (chain.has(n.id)) return n;
  return undefined;
}

/** «Porta qui altri soldi»: da quale area, quanto, e mentre si scrive se vale subito o chi deve dire sì. */
export function MoveMoney({
  node: area,
  fund,
  nodes,
  cur,
  finance,
}: {
  node?: AllocationNode;
  /** Il fondo che riceve, al posto di un'area: può non avere ancora soldi in questo periodo. */
  fund?: { id: string; node_id: string };
  nodes: AllocationNode[];
  cur: string;
  finance: boolean;
}) {
  const t = useT();
  const qc = useQueryClient();
  const settings = useQuery({ queryKey: ["budget", "settings"], queryFn: budgetApi.settings });
  const decider = useDecider();
  const node = area ?? nodes.find((n) => n.id === fund?.node_id);
  const sources = nodes
    .filter((n) => n.id !== node?.id && !n.archived && !n.restricted && (n.kind !== "root" || finance))
    .sort((a, b) => Number(b.kind === "root") - Number(a.kind === "root"));
  const [fromId, setFrom] = useState("");
  const [amount, setAmount] = useState("");
  const [reason, setReason] = useState("");
  const from = sources.find((n) => n.id === fromId) ?? sources.find((n) => free(n) > 0) ?? sources[0];
  const move = useMutation({
    mutationFn: () =>
      budgetApi.requestTransfer({
        from_allocation_id: from.id,
        ...(node ? { to_allocation_id: node.id } : { to_fund_id: fund?.id }),
        amount_cents: parseAmount(amount) ?? 0,
        reason: reason.trim() || undefined,
      }),
    onSuccess: () => {
      setAmount("");
      setReason("");
      for (const k of ["budget", "finance", "ranking"]) qc.invalidateQueries({ queryKey: [k] });
    },
  });
  if (!from) return null;
  const name = (n: AllocationNode) => (n.kind === "root" ? t("budgetAreas.yr.unassigned") : n.label);
  const cents = parseAmount(amount);
  const threshold = settings.data?.transfer_threshold_cents ?? null;
  const over = cents != null && threshold != null && cents > threshold;
  const mine = finance || (node && common(from, node, nodes)?.can_allocate && settings.data?.free_allocation);
  const asks = over || !mine;
  const tooMuch = cents != null && cents > free(from);
  return (
    <form
      className="flex flex-col gap-2"
      aria-label={t("budgetAreas.move.title")}
      onSubmit={(e) => {
        e.preventDefault();
        move.mutate();
      }}
    >
      <h4 className="m-0 text-[14px] font-bold">{t("budgetAreas.move.title")}</h4>
      <div className="flex flex-wrap items-end gap-3">
        <Field label={t("budgetAreas.move.from")}>
          <Select className="field w-auto max-w-full" value={from.id} onChange={(e) => setFrom(e.target.value)}>
            {sources.map((n) => (
              <option key={n.id} value={n.id}>
                {t("budgetAreas.move.free", { area: name(n), amount: mny(free(n), cur) })}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t("budgetAreas.move.amount")}>
          <MoneyInput
            className="w-36"
            required
            value={amount}
            onValue={(v) => {
              setAmount(v);
              move.reset();
            }}
          />
        </Field>
        {asks && !!cents && !tooMuch && (
          <Field label={t("budgetAreas.move.reason")} className="min-w-48 flex-1">
            <input className="field" required value={reason} onChange={(e) => setReason(e.target.value)} />
          </Field>
        )}
        <button className="btn btn-primary" disabled={!cents || cents < 0 || tooMuch || move.isPending}>
          {t(asks && cents ? "budgetAreas.move.ask" : "budgetAreas.move.go")}
        </button>
      </div>
      <p className="m-0 min-h-5 text-[13px]" aria-live="polite">
        {move.data ? (
          <span className="font-semibold text-ok">
            {move.data.status === "approved"
              ? t("budgetAreas.move.done", { amount: mny(move.data.amount_cents, cur) })
              : t("budgetAreas.move.sent")}
          </span>
        ) : !cents ? null : tooMuch ? (
          <span className="text-danger">
            {t("budgetAreas.move.only", { area: name(from), amount: mny(free(from), cur) })}
          </span>
        ) : over ? (
          <span className="text-flag">
            {t("budgetAreas.move.overBody", { threshold: mny(threshold, cur), who: decider })}
          </span>
        ) : asks ? (
          <span className="text-flag">{t("budgetAreas.move.manager")}</span>
        ) : (
          <span className="text-ok">{t("budgetAreas.move.now")}</span>
        )}
      </p>
      <ErrorNote error={move.error} />
    </form>
  );
}
