// Budget approvato per una richiesta, preparato via API: nel processo di partenza la richiesta entra in
// Approvazione solo con il budget approvato. La finanza (admin) prepara e
// invia una versione, lo sponsor (Marta Ferri, sponsor delle richieste di newRequest) la approva; oltre la soglia in
// cui basta lo sponsor i passi che restano li decide d'ufficio l'admin. Non spegne il controllo: lo soddisfa.
// `cents`: l'importo, 10.000 € se non si dice; chi firma poi la richiesta dipende da questi soldi, non dalla stima.
import { expect, type Page } from "@playwright/test";
import { apiAs, call, scegli } from "./fixtures";

type Overview = { fiscal_years: { id: string; status: string }[]; categories: { id: string; code: string }[] };

type Approvals = {
  approvals: { status: string; subject?: string; steps: { id: string; decision: string; can_decide: boolean }[] }[];
};

export async function budgetApprovato(
  playwright: Parameters<typeof apiAs>[0],
  baseURL: string,
  key: string,
  cents = 1_000_000,
) {
  const admin = await apiAs(playwright, baseURL, "admin");
  const ov = await call<Overview>(admin.req, "GET", "/api/v1/finance/overview");
  let fy = ov.fiscal_years.find((f) => f.status === "open")?.id;
  if (!fy) {
    const year = 9000 + Math.floor(Math.random() * 900);
    fy = (
      await call<{ id: string }>(admin.req, "POST", "/api/v1/finance/fiscal-years", {
        name: `E2E ${year}`,
        start_date: `${year}-01-01`,
        end_date: `${year}-12-31`,
      })
    ).id;
  }
  const cat = (ov.categories.find((c) => c.code === "CONS") ?? ov.categories[0]).id;
  const b = await call<{ id: string }>(admin.req, "POST", "/api/v1/finance/budgets", {
    element: key,
    fiscal_year_id: fy,
    note: "Budget dei test end-to-end",
    lines: [{ cost_category_id: cat, amount_cents: cents }],
  });
  const sent = await call<{ status: string }>(admin.req, "POST", `/api/v1/finance/budgets/${b.id}/submit`);
  if (sent.status !== "approved") {
    const sp = await apiAs(playwright, baseURL, "sponsor");
    const d = await call<Approvals>(sp.req, "GET", `/api/v1/elements/${key}`);
    const step = d.approvals
      .find((r) => r.status === "pending" && r.subject === "budget")
      ?.steps.find((s) => s.can_decide);
    expect(step, `passo del budget di ${key} per lo sponsor`).toBeTruthy();
    await call(sp.req, "POST", `/api/v1/approvals/steps/${step!.id}/decision`, { decision: "approved" });
    await sp.req.dispose();
    for (;;) {
      const left = (await call<Approvals>(admin.req, "GET", `/api/v1/elements/${key}`)).approvals
        .find((r) => r.status === "pending" && r.subject === "budget")
        ?.steps.find((s) => s.decision === "pending");
      if (!left) break;
      const r = await admin.req.post(`/api/v1/approvals/steps/${left.id}/decision`, {
        data: { decision: "approved" },
        headers: { "X-Regia-Reason": "Budget di prova" },
      });
      expect(r.ok(), await r.text()).toBe(true);
    }
  }
  const done = await call<{ status: string }>(admin.req, "GET", `/api/v1/finance/budgets/${b.id}`);
  expect(done.status, `budget di ${key}`).toBe("approved");
  await admin.req.dispose();
}

/** Il modulo del budget di una richiesta in un esercizio: se l'esercizio proposto è quello, è già aperto. */
export async function openNewBudget(page: Page, key: string, fyName: string) {
  await page.goto(`/finance?request=${key}`);
  await scegli(page.getByRole("combobox", { name: "Esercizio", exact: true }), new RegExp(fyName));
  const form = page.getByTestId("nuovo-budget");
  const start = page.getByRole("button", { name: "Nuovo budget" });
  await expect(form.or(start).first()).toBeVisible();
  if (await start.isVisible()) await start.click();
  await expect(form).toBeVisible();
}
