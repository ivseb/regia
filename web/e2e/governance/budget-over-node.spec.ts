// Simulazione Voltaria, B2: speso e impegnato oltre il budget approvato si vedono subito. Chi registra la voce
// legge l'avviso sotto il modulo, la richiesta lo mostra nel riquadro «Budget e costi», e sponsor e project
// manager ricevono la notifica.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, newRequest, scegli, uniq } from "../fixtures";
import { budgetApprovato } from "../budget";

test("una voce che porta speso e impegnato oltre il budget approvato lo dice a chi la registra e sulla richiesta", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const r = await newRequest(admin.req, uniq("Rinnovo casse"));
  await budgetApprovato(playwright, baseURL!, r.key); // 10.000 €

  await login(page, "admin");
  await page.goto("/finance?tab=costi");
  await page.getByRole("button", { name: "Nuova voce" }).click();
  const form = page.locator("form").filter({ hasText: "Nuova voce di costo" });
  await scegli(form.getByRole("combobox", { name: "Richiesta" }), new RegExp(r.key), { cerca: r.key });
  await form.getByLabel("Importo").fill("12500");
  await form.getByLabel("Descrizione").fill("Fornitura casse");
  await form.getByRole("button", { name: "Registra", exact: true }).click();
  const avviso = page.getByTestId("voce-sforamento");
  await expect(avviso).toContainText(r.key);
  await expect(avviso).toContainText(/2\.500/);
  await expect(avviso).toContainText("oltre il budget approvato");
  await page.screenshot({ path: test.info().outputPath("voce-sforamento.png"), fullPage: true });

  await page.goto(`/e/${r.key}?scheda=dettagli`);
  await expect(page.getByTestId("richiesta-sforamento")).toContainText(/superano il budget approvato di .*2\.500/);
  await page.setViewportSize({ width: 375, height: 800 });
  await expect(page.getByTestId("richiesta-sforamento")).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("richiesta-sforamento-375.png") });

  // Lo sponsor della richiesta è stato avvisato.
  const sp = await apiAs(playwright, baseURL!, "sponsor");
  const { items } = await call<{ items: { kind: string; payload: { event?: string; key?: string } }[] }>(
    sp.req,
    "GET",
    "/api/v1/notifications",
  );
  expect(
    items.some((n) => n.kind === "budget" && n.payload.event === "budget_overrun" && n.payload.key === r.key),
  ).toBe(true);
  await sp.req.dispose();
  await admin.req.dispose();
});
