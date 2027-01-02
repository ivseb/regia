import assert from "node:assert/strict";
import { test } from "node:test";
import type { CostEntry, CostFilter, CostPage } from "../src/api/index.ts";
import { allCosts, invoicesOf } from "../src/pages/finance/allCosts.ts";

const ids = (n: number, prefix: string) => Array.from({ length: n }, (_, i) => `${prefix}${i}`);

/** Un server con le sue pagine: il cursore è la posizione da cui riprendere. */
function server(entries: { id: string; order_id?: string }[]) {
  const asked: CostFilter[] = [];
  const read = async (f: CostFilter, cursor?: string): Promise<CostPage> => {
    asked.push(f);
    const wanted = f.orders?.split(",");
    const rows = wanted ? entries.filter((e) => wanted.includes(e.order_id ?? "")) : entries;
    const from = Number(cursor ?? 0);
    const to = from + (f.limit ?? 100);
    return { items: rows.slice(from, to) as CostEntry[], next: to < rows.length ? String(to) : undefined } as CostPage;
  };
  return { read, asked };
}

test("open orders are read to the last page", async () => {
  const s = server(ids(450, "o").map((id) => ({ id })));
  const got = await allCosts(s.read, { view: "open_orders" });
  assert.deepEqual(
    got.map((x) => x.id),
    ids(450, "o"),
  );
  assert.ok(s.asked.every((f) => f.view === "open_orders"));
});

test("every invoice of every order is read, a few orders per call", async () => {
  const orders = ids(120, "o");
  const invoices = orders.flatMap((o) => ids(5, `${o}-i`).map((id) => ({ id, order_id: o })));
  const s = server(invoices);
  const got = await invoicesOf(s.read, orders);
  assert.equal(new Set(got.map((x) => x.id)).size, 600);
  assert.ok(s.asked.every((f) => f.orders!.split(",").length <= 50));
  assert.deepEqual(await invoicesOf(s.read, []), []);
});
