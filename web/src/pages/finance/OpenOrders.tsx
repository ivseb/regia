import { useQuery, useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { financeApi, type CostEntry, type CostPage, type FinOverview } from "../../api";
import { useT } from "../../i18n/react";
import { ConfidentialEntry } from "../../components/finance-ui";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { moneyExact } from "../../lib/money";
import { CostActions } from "./CostList";
import { CostForm } from "./CostForm";
import { orderName, documentNumber } from "./cost-effect";
import { Table, Td, Th, useInvalidate } from "./finance-parts";

// Gli ordini che aspettano ancora delle fatture, con quelle già arrivate sotto ciascuno.

export function OpenOrders({ ov, page }: { ov: FinOverview; page: CostPage }) {
  const t = useT();
  const cur = ov.settings.base_currency;
  const ids = page.items.map((o) => o.id).join(",");
  const invoices = useQuery({
    queryKey: ["finance", "costs", "of-orders", ids],
    queryFn: () => financeApi.costs({ orders: ids }),
  });
  const [editing, setEditing] = useState("");
  const row = (o: CostEntry) => {
    const mine = invoices.data?.items.filter((i) => i.order_id === o.id) ?? [];
    return [
      <tr key={o.id} className="border-t border-hair font-semibold">
        <Td>
          <span className="block break-words">{orderName(o)}</span>
          <span className="block text-[12px] font-normal text-muted">
            {o.restricted ? (
              <ConfidentialEntry />
            ) : (
              <Link to="/e/$key" params={{ key: o.element_key }} className="text-accent no-underline hover:underline">
                {o.element_title}
              </Link>
            )}
          </span>
        </Td>
        <Td right hide="hidden sm:table-cell">
          {moneyExact(o.amount_base_cents, cur)}
        </Td>
        <Td right hide="hidden sm:table-cell">
          {moneyExact(o.invoiced_base_cents, cur)}
        </Td>
        <Td right>{moneyExact(o.open_base_cents, cur)}</Td>
        <Td right className="font-normal">
          {ov.can_write && !o.restricted && (
            <span className="inline-flex flex-wrap justify-end gap-x-3 gap-y-1">
              <CloseOrder order={o} />
              <CostActions entry={o} onEdit={() => setEditing(editing === o.id ? "" : o.id)} />
            </span>
          )}
        </Td>
      </tr>,
      editing === o.id && (
        <tr key={`${o.id}-edit`}>
          <Td colSpan={5} className="pb-4">
            <CostForm ov={ov} kind="order" orders={[]} entry={o} onDone={() => setEditing("")} />
          </Td>
        </tr>
      ),
      ...mine.map((i) => (
        <tr key={i.id} className="text-[12.5px]">
          <Td className="pl-4!">
            {documentNumber(i.source_ref) || t("costs.invoice")}
            <span className="text-muted"> · {date(i.entry_date)}</span>
          </Td>
          <Td hide="hidden sm:table-cell" />
          <Td right hide="hidden sm:table-cell">
            {moneyExact(i.amount_base_cents, cur)}
          </Td>
          <Td right>
            <span className="sm:hidden">− {moneyExact(i.amount_base_cents, cur)}</span>
          </Td>
          <Td right>
            {ov.can_write && !i.restricted && (
              <CostActions entry={i} onEdit={() => setEditing(editing === i.id ? "" : i.id)} />
            )}
          </Td>
        </tr>
      )),
      ...mine
        .filter((i) => i.id === editing)
        .map((i) => (
          <tr key={`${i.id}-edit`}>
            <Td colSpan={5} className="pb-4">
              <CostForm ov={ov} kind="invoice" orders={page.items} entry={i} onDone={() => setEditing("")} />
            </Td>
          </tr>
        )),
    ];
  };
  return (
    <section className="flex max-w-5xl flex-col gap-2" data-testid="ordini-aperti">
      <SectionTitle>{t("costs.openOrders")}</SectionTitle>
      <ErrorNote error={invoices.error} />
      <Table
        head={
          <>
            <Th>{t("costs.order")}</Th>
            <Th right hide="hidden sm:table-cell">
              {t("costs.amount")}
            </Th>
            <Th right hide="hidden sm:table-cell">
              {t("costs.invoiced")}
            </Th>
            <Th right>{t("costs.stillToInvoice")}</Th>
            <Th />
          </>
        }
      >
        {page.items.flatMap(row)}
      </Table>
      {page.next && (
        <p className="m-0 text-[12.5px] text-muted">{t("costs.moreOrders", { count: page.items.length })}</p>
      )}
    </section>
  );
}

/** Chiude un ordine che non riceverà altre fatture: ciò che resta torna libero. Si può sempre riaprire. */
export function CloseOrder({ order }: { order: CostEntry }) {
  const t = useT();
  const invalidate = useInvalidate();
  const close = useMutation({
    mutationFn: () => financeApi.setOrderClosed(order.id, !order.order_closed),
    onSuccess: invalidate,
  });
  return (
    <button
      type="button"
      className="text-[12px] text-accent underline max-md:min-h-9"
      title={order.order_closed ? undefined : t("costs.closeHelp")}
      disabled={close.isPending}
      onClick={() => close.mutate()}
    >
      {t(order.order_closed ? "costs.reopen" : "costs.close")}
    </button>
  );
}
