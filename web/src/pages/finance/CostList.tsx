import { documentNumber } from "./cost-effect";
import { useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useInfiniteQuery, useMutation, useQueries, useQuery } from "@tanstack/react-query";
import { financeApi, type CostEntry, type CostFilter, type FinOverview } from "../../api";
import { fmtDate, fmtNumber } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { ConfidentialEntry, SOURCE_KEYS, money, sourceLabel } from "../../components/finance-ui";
import { Select } from "../../components/select";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { moneyExact } from "../../lib/money";
import { COST_TYPES, ElementPick } from "../budget/ElementPick";
import { allCosts } from "./allCosts";
import { CostForm } from "./CostForm";
import { ConfirmCostDelete, Field, Table, Td, Th, useInvalidate } from "./finance-parts";
import { CloseOrder } from "./OpenOrders";

// Le voci di costo in tabella: le spese senza un ordine nella scheda, e tutte quante nella ricerca.

/** Correggi ed elimina una voce registrata a mano o da file; quelle nate dalle ore si cambiano dalle ore. */
export function CostActions({ entry, onEdit }: { entry: CostEntry; onEdit: () => void }) {
  const t = useT();
  const invalidate = useInvalidate();
  const del = useMutation({ mutationFn: financeApi.deleteCost, onSuccess: invalidate });
  if (entry.source === "work_log" || entry.restricted) return null;
  return (
    <span className="inline-flex flex-wrap justify-end gap-x-3 gap-y-1">
      <button type="button" className="text-[12px] text-accent underline max-md:min-h-9" onClick={onEdit}>
        {t("costs.edit")}
      </button>
      <ConfirmCostDelete
        label={t("budget.fin.deleteEntryOf", { date: date(entry.entry_date) })}
        pending={del.isPending}
        onConfirm={() => del.mutate(entry.id)}
      />
      <ErrorNote error={del.error} />
    </span>
  );
}

const number = (c: CostEntry, none: string) => (c.source === "work_log" ? "" : documentNumber(c.source_ref, none));

export function CostTable({
  ov,
  filter,
  title,
  totals = false,
  hideEmpty = false,
}: {
  ov: FinOverview;
  filter: CostFilter;
  title?: string;
  totals?: boolean;
  /** Senza voci la sezione non si mostra. */
  hideEmpty?: boolean;
}) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const [editing, setEditing] = useState("");
  const list = useInfiniteQuery({
    queryKey: ["finance", "costs", filter],
    queryFn: ({ pageParam }) => financeApi.costs(filter, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (p) => p.next,
  });
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  const orders = useQuery({
    queryKey: ["finance", "costs", "open-orders", ""],
    queryFn: () => allCosts(financeApi.costs, { view: "open_orders" }),
    enabled: !!editing,
  });
  const head = list.data?.pages[0];
  const uncovered = useUncovered(ov, items);
  if (hideEmpty && !list.error && items.length === 0) return null;
  return (
    <section className="flex max-w-5xl flex-col gap-3" aria-label={title}>
      {title && (
        <SectionTitle
          aside={
            head && <span className="tabular text-[13px] font-semibold">{moneyExact(head.actual_base_cents, cur)}</span>
          }
        >
          {title}
        </SectionTitle>
      )}
      {totals && head && items.length > 0 && (
        <dl className="ux-money m-0">
          {(
            [
              [t("costs.entries"), fmtNumber(head.count)],
              [t("costs.spent"), moneyExact(head.actual_base_cents, cur)],
              [t("costs.ordered"), moneyExact(head.committed_base_cents, cur)],
            ] as const
          ).map(([k, v]) => (
            <div key={k} className="flex flex-col">
              <dt className="label text-muted">{k}</dt>
              <dd className="m-0 text-[17px] tabular">{v}</dd>
            </div>
          ))}
        </dl>
      )}
      <ErrorNote error={list.error} />
      <Table
        head={
          <>
            <Th>{t("costs.date")}</Th>
            <Th>{t("costs.work")}</Th>
            <Th hide="hidden md:table-cell">{t("costs.category")}</Th>
            <Th right>{t("costs.amount")}</Th>
            <Th />
          </>
        }
        empty={list.data && items.length === 0 ? t("budget.fin.noEntries") : undefined}
      >
        {items.flatMap((c) => [
          <tr key={c.id} className="border-b border-hair">
            <Td className="whitespace-nowrap">
              {fmtDate(c.entry_date, { day: "2-digit", month: "2-digit", year: "2-digit" })}
            </Td>
            <Td>
              {c.restricted ? (
                <ConfidentialEntry />
              ) : (
                <Link to="/e/$key" params={{ key: c.element_key }} className="text-accent no-underline hover:underline">
                  {c.element_title}
                </Link>
              )}
              {uncovered(c) && <strong className="ml-2 text-[12px] text-danger">{t("costs.noBudget")}</strong>}
              <span className="block text-[12px] text-muted">
                {[
                  c.kind === "committed" ? t(c.order_closed ? "costs.orderClosed" : "costs.order") : "",
                  c.member ? `${c.member}, ${fmtNumber(c.hours)} ${t("budget.fin.hoursUnit")}` : "",
                  c.supplier,
                  number(c, t("budget.fin.noNumber")),
                  c.order_ref ? t("costs.ofOrder", { number: documentNumber(c.order_ref) }) : "",
                  c.description,
                  c.capitalizable ? t("budget.fin.capitalizableLower") : "",
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </span>
            </Td>
            <Td hide="hidden md:table-cell">{c.category}</Td>
            <Td right className="whitespace-nowrap">
              {moneyExact(c.amount_base_cents, cur)}
              {c.currency !== cur && (
                <span className="block text-[12px] text-muted">{money(c.amount_cents, c.currency, true)}</span>
              )}
              {c.kind === "committed" && c.open_base_cents !== c.amount_base_cents && (
                <span className="block text-[12px] text-muted">
                  {t("costs.openOf", { amount: moneyExact(c.open_base_cents, cur) })}
                </span>
              )}
            </Td>
            <Td right>
              {ov.can_write && !c.restricted && (
                <span className="inline-flex flex-wrap justify-end gap-x-3 gap-y-1">
                  {c.kind === "committed" && c.order_closed && <CloseOrder order={c} />}
                  <CostActions entry={c} onEdit={() => setEditing(editing === c.id ? "" : c.id)} />
                </span>
              )}
            </Td>
          </tr>,
          editing === c.id && (c.kind === "committed" || orders.data) && (
            <tr key={`${c.id}-edit`}>
              <Td colSpan={5} className="pb-4">
                <CostForm
                  ov={ov}
                  kind={c.kind === "committed" ? "order" : "invoice"}
                  orders={orders.data ?? []}
                  entry={c}
                  onDone={() => setEditing("")}
                />
              </Td>
            </tr>
          ),
        ])}
      </Table>
      {list.hasNextPage && (
        <button className="btn self-start" disabled={list.isFetchingNextPage} onClick={() => list.fetchNextPage()}>
          {t("budget.fin.otherEntries")}
        </button>
      )}
    </section>
  );
}

/** Dice se una voce pesa su un lavoro che nel suo esercizio non ha un budget approvato. */
function useUncovered(ov: FinOverview, items: CostEntry[]) {
  const yearOf = (c: CostEntry) =>
    ov.fiscal_years.find((y) => y.start_date <= c.entry_date && y.end_date >= c.entry_date)?.id;
  const years = [...new Set(items.map(yearOf).filter((id) => id !== undefined))];
  const works = useQueries({
    queries: years.map((id) => ({ queryKey: ["finance", "works", id], queryFn: () => financeApi.works(id) })),
  });
  return (c: CostEntry) => {
    const year = works[years.indexOf(yearOf(c) ?? "")]?.data;
    const work = year?.works.find((w) => c.element_key && [w.element_key, w.budget_key].includes(c.element_key));
    return !!work && work.approved_cents === 0;
  };
}

/** Tutte le voci, con i filtri. */
export function CostSearch({ ov, richiesta }: { ov: FinOverview; richiesta?: string }) {
  const t = useT();
  const [draft, setDraft] = useState<CostFilter>({ element: richiesta });
  const [filter, setFilter] = useState<CostFilter>({ element: richiesta });
  useEffect(() => {
    setDraft((d) => ({ ...d, element: richiesta }));
    setFilter((f) => ({ ...f, element: richiesta }));
  }, [richiesta]);
  const set = (k: keyof CostFilter, v: string) => setDraft({ ...draft, [k]: v || undefined });
  return (
    <>
      <form
        className="grid max-w-5xl grid-cols-2 gap-2 sm:grid-cols-4 sm:items-end"
        onSubmit={(e) => {
          e.preventDefault();
          setFilter(draft);
        }}
        aria-label={t("budget.fin.filtri")}
      >
        <Field label={t("costs.work")}>
          <ElementPick
            types={COST_TYPES}
            noneLabel="—"
            value={draft.element ?? ""}
            onChange={(v) => set("element", v)}
            aria-label={t("costs.work")}
          />
        </Field>
        <Field label={t("costs.category")}>
          <Select className="field" value={draft.category ?? ""} onChange={(e) => set("category", e.target.value)}>
            <option value="">{t("budget.fin.tutte")}</option>
            {ov.categories.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t("costs.kind")}>
          <Select className="field" value={draft.kind ?? ""} onChange={(e) => set("kind", e.target.value)}>
            <option value="">{t("costs.kindAll")}</option>
            <option value="actual">{t("costs.kindSpent")}</option>
            <option value="committed">{t("costs.kindOrders")}</option>
          </Select>
        </Field>
        <Field label={t("costs.origin")}>
          <Select className="field" value={draft.source ?? ""} onChange={(e) => set("source", e.target.value)}>
            <option value="">{t("budget.fin.tutte")}</option>
            {SOURCE_KEYS.map((k) => (
              <option key={k} value={k}>
                {sourceLabel(k)}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t("budget.fin.dal")}>
          <input className="field" type="date" value={draft.from ?? ""} onChange={(e) => set("from", e.target.value)} />
        </Field>
        <Field label={t("budget.fin.to")}>
          <input className="field" type="date" value={draft.to ?? ""} onChange={(e) => set("to", e.target.value)} />
        </Field>
        <Field label={t("budget.fin.testo")}>
          <input
            className="field"
            placeholder={t("budget.fin.supplierDescriptionNumber")}
            value={draft.q ?? ""}
            onChange={(e) => set("q", e.target.value)}
          />
        </Field>
        <button className="btn btn-primary justify-center">{t("budget.fin.applyFilter")}</button>
      </form>
      <CostTable ov={ov} filter={filter} totals />
    </>
  );
}
