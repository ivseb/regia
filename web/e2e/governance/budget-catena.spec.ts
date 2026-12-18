// Una catena sola per budget e richiesta (G13): l'impostazione «Budget e richiesta si approvano» si vede nelle
// regole del budget, si salva e resta, a 1400 e a 375 px senza scorrimento orizzontale. Si prova in
// un'organizzazione creata apposta, così le altre prove non cambiano comportamento.
import { test, expect } from "@playwright/test";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";

test("l'impostazione «Budget e richiesta si approvano» si vede e si salva", async ({ page, playwright, baseURL }) => {
  const slug = `bcat-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await createTenant(req, uniq("Org catena"), slug);
  await req.dispose();

  await login(page, "admin", slug);
  // Un'organizzazione nuova approva insieme.
  expect((await call<{ approval_mode: string }>(page.request, "GET", "/api/v1/budget/settings")).approval_mode).toBe(
    "together",
  );

  await page.setViewportSize({ width: 1400, height: 900 });
  await page.goto("/finanza?tab=struttura");
  const campo = page.getByRole("combobox", { name: "Budget e richiesta si approvano" });
  await expect(campo).toBeVisible();
  await expect(campo).toContainText("Insieme");
  await expect(
    page.getByText("chi ha già approvato il budget non approva di nuovo la richiesta", { exact: false }),
  ).toBeVisible();
  await campo.scrollIntoViewIfNeeded();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("catena-1400.png"), fullPage: false });

  await scegli(campo, "Separatamente");
  await page.getByRole("button", { name: "Salva le impostazioni" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Salvato." })).toBeVisible();
  expect((await call<{ approval_mode: string }>(page.request, "GET", "/api/v1/budget/settings")).approval_mode).toBe(
    "separate",
  );

  // Dopo il ricaricamento resta «Separatamente»; a 375 px nessuno scorrimento orizzontale.
  await page.setViewportSize({ width: 375, height: 800 });
  await page.reload();
  const campo2 = page.getByRole("combobox", { name: "Budget e richiesta si approvano" });
  await expect(campo2).toContainText("Separatamente");
  await campo2.scrollIntoViewIfNeeded();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("catena-375.png"), fullPage: false });
});
