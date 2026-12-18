// Budget a tranche, a mano: con la scelta dell'organizzazione accesa (Configurazione → Progetti) il budget
// approvato di un progetto lo sblocca un importo alla volta chi governa il budget; le quote delle parti stanno
// dentro ciò che è sbloccato. Chi coordina vede il blocco «Budget sbloccato» ma non sblocca, e legge l'errore
// della quota accanto al campo. Si prova in un'organizzazione creata apposta, così le altre prove non cambiano
// comportamento; a 1400 e a 375 px senza scorrimento orizzontale.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login, uniq } from "../fixtures";

type Item = { id: string; key: string };
type Finance = { fiscal_years: { id: string; status: string }[]; categories: { id: string }[] };

/** Un budget approvato di 10.000 € sul progetto: chi governa il budget lo invia, lo sponsor del progetto lo approva. */
async function budgetDelProgetto(req: APIRequestContext, sponsor: APIRequestContext, key: string) {
  const ov = await call<Finance>(req, "GET", "/api/v1/finance/overview");
  const year = 9000 + Math.floor(Math.random() * 900);
  const fy =
    ov.fiscal_years.find((f) => f.status === "open")?.id ??
    (
      await call<{ id: string }>(req, "POST", "/api/v1/finance/fiscal-years", {
        name: `E2E ${year}`,
        start_date: `${year}-01-01`,
        end_date: `${year}-12-31`,
      })
    ).id;
  const cat =
    ov.categories[0]?.id ??
    (await call<{ id: string }>(req, "POST", "/api/v1/finance/categories", { name: "Servizi", nature: "opex" })).id;
  const b = await call<{ id: string }>(req, "POST", "/api/v1/finance/budgets", {
    element: key,
    fiscal_year_id: fy,
    note: "Budget della prova delle tranche",
    lines: [{ cost_category_id: cat, amount_cents: 1_000_000 }],
  });
  const sent = await call<{ status: string }>(req, "POST", `/api/v1/finance/budgets/${b.id}/submit`);
  if (sent.status !== "approved") {
    const d = await call<{
      approvals: { status: string; subject?: string; steps: { id: string; can_decide: boolean }[] }[];
    }>(sponsor, "GET", `/api/v1/elements/${key}`);
    const step = d.approvals
      .find((r) => r.status === "pending" && r.subject === "budget")
      ?.steps.find((x) => x.can_decide);
    expect(step, `passo del budget di ${key} per lo sponsor`).toBeTruthy();
    await call(sponsor, "POST", `/api/v1/approvals/steps/${step!.id}/decision`, { decision: "approved" });
  }
  expect(
    (await call<{ status: string }>(req, "GET", `/api/v1/finance/budgets/${b.id}`)).status,
    `budget di ${key}`,
  ).toBe("approved");
}

test("budget a tranche: la scelta in configurazione, chi governa il budget sblocca, la quota oltre lo sbloccato è rifiutata accanto al campo", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const slug = `tran-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  const plat = await apiAs(playwright, baseURL!, "admin");
  await createTenant(plat.req, uniq("Org tranche"), slug);
  await plat.req.dispose();

  // Chi amministra governa il budget; chi coordina il progetto (un editor con un ruolo sul progetto) no.
  const admin = await apiAs(playwright, baseURL!, "admin", slug);
  const roles = await call<{ items: { id: string; key: string | null }[] }>(admin.req, "GET", "/api/v1/admin/roles");
  await call(admin.req, "POST", "/api/v1/admin/members", {
    email: "lead@demo.test",
    display_name: "Paolo Riva",
    member_type: "standard",
    mode: "create",
    role_ids: [roles.items.find((r) => r.key === "editor")!.id],
    group_ids: [],
  });
  const lead = await apiAs(playwright, baseURL!, "lead", slug);
  const p = await call<Item>(admin.req, "POST", "/api/v1/projects", {
    title: uniq("Nuovo portale dei sinistri"),
    template: "agile",
    no_phases: true,
  });
  const wp = await call<Item>(admin.req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Area sinistri",
    delivery_mode: "waterfall",
  });
  await call(admin.req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Area clienti",
    delivery_mode: "waterfall",
  });
  await call(admin.req, "PUT", `/api/v1/elements/${p.key}/stakeholders/project_manager`, {
    reason: "prova",
    member_id: lead.me.active_tenant!.member_id,
  });
  await call(admin.req, "PUT", `/api/v1/elements/${p.key}/stakeholders/sponsor`, {
    reason: "prova",
    member_id: lead.me.active_tenant!.member_id,
  });
  await budgetDelProgetto(admin.req, lead.req, p.key);

  // --- Scelta spenta: nessun blocco, le quote stanno nel budget approvato come prima ------------------------
  await login(page, "admin", slug);
  await page.goto(`/e/${p.key}?scheda=wp`);
  await expect(page.getByTestId("parti-conti")).toContainText(/su 10\.000\s€ di budget approvato/);
  await expect(page.getByTestId("budget-sbloccato")).toHaveCount(0);

  // --- La scelta dell'organizzazione, con la frase che dice cosa cambia -------------------------------------
  await page.goto("/configurazione/progetti");
  const scelta = page.getByRole("switch", { name: /Budget a tranche/ });
  await expect(scelta).not.toBeChecked();
  await expect(
    page.getByText("chi governa il budget lo sblocca un importo alla volta", { exact: false }),
  ).toBeVisible();
  await scelta.check();
  await page.getByRole("button", { name: "Salva", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "Salvato" })).toBeVisible();
  expect(
    (await call<{ budget_tranches: boolean }>(page.request, "GET", "/api/v1/projects/settings")).budget_tranches,
  ).toBe(true);
  await page.setViewportSize({ width: 375, height: 800 });
  await scelta.scrollIntoViewIfNeeded();
  await expectNoHorizontalScroll(page);
  await page.setViewportSize({ width: 1400, height: 900 });

  // --- Chi coordina: vede il blocco, nessuna tranche, nessun modulo; la quota è rifiutata accanto al campo ---
  await login(page, "lead", slug);
  await page.goto(`/e/${p.key}?scheda=wp`);
  const blocco = page.getByTestId("budget-sbloccato");
  await expect(blocco).toContainText(/Sbloccati 0\s€ su 10\.000\s€ di budget approvato/);
  await expect(page.getByTestId("tranche-nessuna")).toBeVisible();
  await expect(page.getByTestId("tranche-modulo")).toHaveCount(0);
  await expect(blocco).toContainText("Le tranche le sblocca chi governa il budget");
  await page.goto(`/e/${wp.key}?scheda=conti`);
  const conti = page.getByTestId("parte-conti");
  const quota = conti.getByRole("spinbutton", { name: "Quota di budget" });
  await expect(conti).toContainText("dentro il budget sbloccato");
  await quota.fill("3000");
  await quota.blur();
  const errore = page.getByTestId("parte-quota-errore");
  await expect(errore).toContainText("sono sbloccati 0");
  await expect(errore).toContainText("chiedi a chi governa il budget di sbloccare un'altra tranche");
  await page.screenshot({ path: test.info().outputPath("quota-rifiutata-1400.png"), fullPage: false });

  // --- Chi governa il budget sblocca una tranche; oltre il budget approvato no -------------------------------
  await login(page, "admin", slug);
  await page.goto(`/e/${p.key}?scheda=wp`);
  const modulo = page.getByTestId("tranche-modulo");
  await modulo.getByLabel(/^Importo/).fill("4000");
  await modulo.getByLabel("Nota").fill("Avvio dei lavori");
  await modulo.getByRole("button", { name: "Sblocca" }).click();
  await expect(blocco).toContainText(/Sbloccati 4\.000\s€ su 10\.000\s€ di budget approvato/);
  const riga = page.getByTestId("tranche-elenco").getByRole("row", { name: /Avvio dei lavori/ });
  await expect(riga).toContainText(/4\.000\s€/);
  await expect(page.getByTestId("tranche-nessuna")).toHaveCount(0);
  await modulo.getByLabel(/^Importo/).fill("7000");
  await modulo.getByRole("button", { name: "Sblocca" }).click();
  await expect(modulo.getByRole("alert")).toContainText("restano da sbloccare 6.000");
  await blocco.scrollIntoViewIfNeeded();
  await page.screenshot({ path: test.info().outputPath("budget-sbloccato-1400.png"), fullPage: false });

  // --- Dentro lo sbloccato la quota passa; oltre, l'errore dice quanto è sbloccato ---------------------------
  await login(page, "lead", slug);
  await page.goto(`/e/${wp.key}?scheda=conti`);
  await quota.fill("3000");
  await Promise.all([
    page.waitForResponse((r) => r.url().includes("/plan-items/") && r.request().method() === "PUT" && r.ok()),
    quota.blur(),
  ]);
  await expect(conti.getByText("Resta")).toBeVisible();
  await expect(errore).toHaveCount(0);
  await quota.fill("5000");
  await quota.blur();
  await expect(errore).toContainText("sono sbloccati 4.000");
  await page.goto(`/e/${p.key}?scheda=wp`);
  await expect(page.getByTestId("parti-conti")).toContainText(
    /Quote assegnate: 3\.000\s€ su 4\.000\s€ di budget sbloccato \(10\.000\s€ approvati\)/,
  );
  await expect(blocco).toContainText(/Quote assegnate alle parti: 3\.000\s€\. Restano da assegnare 1\.000\s€/);
  const ov = await call<{ numbers: { budget: { approved_cents: number; unlocked_cents?: number } | null } }>(
    admin.req,
    "GET",
    `/api/v1/projects/${p.key}/overview`,
  );
  expect(ov.numbers.budget?.unlocked_cents).toBe(400_000);

  // --- A 375 px: il blocco di chi coordina e il modulo di chi governa il budget, senza scorrimento orizzontale
  await page.setViewportSize({ width: 375, height: 800 });
  await page.reload();
  await expect(blocco).toContainText("Avvio dei lavori");
  await blocco.scrollIntoViewIfNeeded();
  await expectNoHorizontalScroll(page);
  await login(page, "admin", slug);
  await page.reload();
  await expect(modulo).toBeVisible();
  await modulo.scrollIntoViewIfNeeded();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("budget-sbloccato-375.png"), fullPage: false });
  await page.goto(`/e/${wp.key}?scheda=conti`);
  await expect(conti).toBeVisible();
  await expectNoHorizontalScroll(page);

  await admin.req.dispose();
  await lead.req.dispose();
});
