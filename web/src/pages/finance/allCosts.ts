// Le voci di costo che servono tutte insieme: il server le dà a pagine, e un ordine o una fattura lasciati fuori
// farebbero sembrare incompleto ciò che i totali contano.
import type { CostEntry, CostFilter, CostPage } from "../../api";

type Read = (filter: CostFilter, cursor?: string) => Promise<CostPage>;

const PAGE = 200;
// Gli ordini stanno nell'indirizzo della richiesta, che ha una lunghezza massima.
const ORDERS_PER_CALL = 50;

export async function allCosts(read: Read, filter: CostFilter): Promise<CostEntry[]> {
  const items: CostEntry[] = [];
  let cursor: string | undefined;
  do {
    const page = await read({ ...filter, limit: PAGE }, cursor);
    items.push(...page.items);
    cursor = page.next;
  } while (cursor);
  return items;
}

/** Le fatture degli ordini indicati. */
export async function invoicesOf(read: Read, orders: string[]): Promise<CostEntry[]> {
  const items: CostEntry[] = [];
  for (let i = 0; i < orders.length; i += ORDERS_PER_CALL)
    items.push(...(await allCosts(read, { orders: orders.slice(i, i + ORDERS_PER_CALL).join(",") })));
  return items;
}
