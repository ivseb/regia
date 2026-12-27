import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { financeApi, type BudgetOverrun, type CostEntry, type FinOverview } from "../../api";
import { useT } from "../../i18n/react";
import { MoneyInput } from "../../components/MoneyInput";
import { Select } from "../../components/select";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { amountText, moneyExact, parseAmount } from "../../lib/money";
import { COST_TYPES, ElementPick } from "../budget/ElementPick";
import { costEffect, orderName, documentNumber } from "./cost-effect";
import { Field, today, useInvalidate } from "./finance-parts";

// Registra o corregge una fattura, una spesa o un ordine. Una fattura che salda un ordine chiede solo importo, data e
// numero: il resto è già sull'ordine. L'effetto sui soldi del lavoro si legge mentre si scrive.

export type CostKind = "invoice" | "order";

function initial(ov: FinOverview, orders: CostEntry[], entry?: CostEntry, work?: string) {
  if (entry)
    return {
      order: entry.order_id ?? "",
      element: entry.element_key || entry.element_id,
      category: entry.cost_category_id,
      amount: amountText(entry.amount_cents),
      date: entry.entry_date,
      number: documentNumber(entry.source_ref),
      supplier: entry.supplier ?? "",
      description: entry.description,
      currency: entry.currency,
      capitalizable: entry.capitalizable,
    };
  return {
    // Un ordine solo aperto è quasi sempre quello giusto; con più ordini sceglie la persona.
    order: orders.length === 1 ? orders[0].id : "",
    element: work ?? "",
    category: (ov.categories.find((c) => c.code === "CONS") ?? ov.categories.find((c) => c.active))?.id ?? "",
    amount: "",
    date: today(),
    number: "",
    supplier: "",
    description: "",
    currency: ov.settings.base_currency,
    capitalizable: false,
  };
}

export function CostForm({
  ov,
  kind,
  orders,
  work,
  entry,
  onDone,
}: {
  ov: FinOverview;
  kind: CostKind;
  orders: CostEntry[];
  work?: string;
  /** La voce da correggere; senza, se ne registra una nuova. */
  entry?: CostEntry;
  onDone?: () => void;
}) {
  const t = useT();
  const invalidate = useInvalidate();
  const [f, setF] = useState(() => initial(ov, orders, entry, work));
  const [touched, setTouched] = useState(false);
  const [saved, setSaved] = useState<{ text: string; overrun: BudgetOverrun | null } | null>(null);
  const set = (p: Partial<typeof f>) => {
    setF((x) => ({ ...x, ...p }));
    setSaved(null);
  };
  // Gli ordini arrivano dopo il modulo: finché la persona non ha scelto, vale la proposta.
  const orderId = kind === "order" ? "" : touched || entry ? f.order : orders.length === 1 ? orders[0].id : f.order;
  const order = orders.find((o) => o.id === orderId);
  const linked = order ?? (entry && orderId && orderId === entry.order_id ? entry : undefined);
  const save = useSingleSubmission({
    mutationFn: () => {
      const body = {
        ...(orderId ? {} : { element: f.element }),
        cost_category_id: orderId && !entry ? undefined : f.category,
        order_id: orderId || null,
        source: kind === "order" ? "purchase_order" : f.number.trim() || orderId ? "invoice" : "manual",
        entry_date: f.date,
        amount_cents: parseAmount(f.amount) ?? 0,
        currency: f.currency,
        description: f.description,
        supplier: f.supplier.trim() || null,
        source_ref: f.number.trim() || null,
        capitalizable: f.capitalizable,
      };
      return entry ? financeApi.updateCost(entry.id, body) : financeApi.createCost(body);
    },
    onSuccess: (c) => {
      invalidate();
      if (entry && !c.budget_overrun) return onDone?.();
      setTouched(false);
      if (!entry) setF(initial(ov, orders, undefined, work));
      setSaved({
        text: t(entry ? "costs.changed" : kind === "order" ? "costs.saved.order" : "costs.saved.invoice", {
          amount: moneyExact(c.amount_cents, c.currency),
          work: c.element_title || t("projects.restricted"),
        }),
        overrun: c.budget_overrun ?? null,
      });
    },
  });
  return (
    <form
      className="flex flex-col gap-3"
      aria-label={t(entry ? "costs.change" : `costs.do.${kind}`)}
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {kind === "invoice" && (orders.length > 0 || !!entry?.order_id) && (
          <Field label={t("costs.whichOrder")}>
            <Select
              className="field"
              value={orderId}
              onChange={(e) => {
                setTouched(true);
                set({ order: e.target.value });
              }}
            >
              {orders.map((o) => (
                <option key={o.id} value={o.id}>
                  {orderName(o)}
                </option>
              ))}
              {linked && !order && (
                <option value={orderId}>
                  {[documentNumber(linked.order_ref), linked.order_supplier].filter(Boolean).join(" ")}
                </option>
              )}
              <option value="">{t("costs.noOrderOption")}</option>
            </Select>
          </Field>
        )}
        {!orderId && (
          <>
            <Field label={t("costs.work")}>
              <ElementPick
                types={COST_TYPES}
                required
                value={f.element}
                onChange={(v) => set({ element: v })}
                aria-label={t("costs.work")}
              />
            </Field>
            <Field label={t("costs.supplier")}>
              <input className="field" value={f.supplier} onChange={(e) => set({ supplier: e.target.value })} />
            </Field>
          </>
        )}
        <Field label={t("costs.amount")}>
          <MoneyInput required value={f.amount} onValue={(text) => set({ amount: text })} />
        </Field>
        <Field label={t("costs.date")}>
          <input
            className="field"
            type="date"
            required
            value={f.date}
            onChange={(e) => set({ date: e.target.value })}
          />
        </Field>
        <Field label={t(kind === "order" ? "costs.orderNumber" : "costs.invoiceNumber")}>
          <input className="field" value={f.number} onChange={(e) => set({ number: e.target.value })} />
        </Field>
        {(!orderId || !!entry) && (
          <Field label={t("costs.category")}>
            <Select className="field" value={f.category} onChange={(e) => set({ category: e.target.value })}>
              {ov.categories
                .filter((c) => c.active || c.id === f.category)
                .map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
            </Select>
          </Field>
        )}
      </div>
      <details
        className="group"
        open={!!entry && (!!entry.description || entry.currency !== ov.settings.base_currency)}
      >
        <summary className="cursor-pointer text-[12.5px] text-accent underline max-md:min-h-11">
          {t("costs.more")}
        </summary>
        <div className="grid gap-3 pt-3 sm:grid-cols-2 lg:grid-cols-3">
          <Field label={t("costs.description")}>
            <input className="field" value={f.description} onChange={(e) => set({ description: e.target.value })} />
          </Field>
          <Field label={t("costs.currency")}>
            <input
              className="field uppercase"
              maxLength={3}
              value={f.currency}
              onChange={(e) => set({ currency: e.target.value.toUpperCase() })}
            />
          </Field>
          <label className="flex items-center gap-2 self-end pb-2">
            <input
              type="checkbox"
              checked={f.capitalizable}
              onChange={(e) => set({ capitalizable: e.target.checked })}
            />
            {t("costs.capitalizable")}
          </label>
        </div>
      </details>
      <Effect
        ov={ov}
        kind={kind}
        order={order}
        element={order ? order.element_key || order.element_id : f.element}
        amount={parseAmount(f.amount)}
        currency={f.currency}
        date={f.date}
        entry={entry}
      />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {t(entry ? "costs.saveChange" : "costs.save")}
        </button>
        {entry && (
          <button type="button" className="btn" onClick={onDone}>
            {t("common.cancel")}
          </button>
        )}
      </div>
      <ErrorNote error={save.error} />
      {saved && (
        <div role="status" className="flex flex-col gap-1 text-[13px]">
          <p className="m-0 font-semibold">{saved.text}</p>
          {saved.overrun && (
            <p className="m-0 font-semibold text-danger" data-testid="voce-sforamento">
              {t("costs.overrun", {
                key: saved.overrun.element_key || t("projects.restricted"),
                over: moneyExact(saved.overrun.over_cents, saved.overrun.currency),
                approved: moneyExact(saved.overrun.approved_cents, saved.overrun.currency),
              })}
            </p>
          )}
        </div>
      )}
    </form>
  );
}

/** Che cosa succede ai soldi del lavoro se si registra questa voce. */
function Effect(p: {
  ov: FinOverview;
  kind: CostKind;
  order?: CostEntry;
  element: string;
  amount: number | null;
  currency: string;
  date: string;
  entry?: CostEntry;
}) {
  const t = useT();
  const base = p.ov.settings.base_currency;
  const year = p.ov.fiscal_years.find((y) => y.start_date <= p.date && y.end_date >= p.date);
  const known = p.amount != null && p.amount !== 0 && p.currency === base && !!p.element && !p.entry;
  const money = useQuery({
    queryKey: ["finance", "works", year?.id ?? "", p.element],
    queryFn: () => financeApi.works(year!.id, p.element),
    enabled: known && !!year && !p.order?.restricted,
    retry: false,
  });
  const work = money.data?.works[0];
  const e = known ? costEffect(p.amount!, work, p.order) : null;
  return (
    <p className="m-0 min-h-5 text-[13px]" aria-live="polite" data-testid="costi-effetto">
      {e && (
        <span
          className={
            e.tone === "bad" ? "font-semibold text-danger" : e.tone === "warn" ? "font-semibold text-flag" : ""
          }
        >
          {t(`costs.effect.${e.key}`, {
            work: work?.element_title || p.order?.element_title || "",
            amount: moneyExact(p.amount, base),
            from: moneyExact(e.from, base),
            to: moneyExact(e.to, base),
            by: moneyExact(e.by, base),
          })}
        </span>
      )}
    </p>
  );
}
