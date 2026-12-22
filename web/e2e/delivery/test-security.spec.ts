// Test di sicurezza pianificati (docs/security-testing.md): richiesta dalla pagina, lista di preparazione che nasce
// all'ingresso in preparazione, rilievi in blocco, anche a 375 px. Le regole (separazione dei compiti, verifica in
// blocco, gate, cadenza) le prova internal/itest/testmgmt_security_test.go.
import { test, expect } from "@playwright/test";
import { call, expectNoHorizontalScroll, login, networkStalled } from "../fixtures";

test("richiedo un pentest dalla pagina, preparo la lista e registro un rilievo", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/security/test");
  await expect(page.getByRole("heading", { name: "Test di sicurezza" }).first()).toBeVisible();
  await expect(page.getByRole("region", { name: "Scadenze" })).toBeVisible();

  // Il test si crea dall'API con un'applicazione di esempio; la pagina lo mostra nell'elenco.
  const apps = await call(page.request, "GET", "/api/v1/architecture/applications");
  const app = apps.items[0];
  const created = await call(page.request, "POST", "/api/v1/security-tests", {
    kind: "pentest",
    applications: [app.id],
    provider: "Fornitore e2e",
    window_from: "2027-03-01",
    window_to: "2027-03-05",
  });
  await page.goto("/security/test");
  await expect(page.getByRole("link", { name: created.key })).toBeVisible();
  await page.getByRole("link", { name: created.key }).click();
  await expect(page).toHaveURL(new RegExp(`/security/test/${created.key}`));
  await expect(page.getByRole("region", { name: "Il test" })).toContainText("Pentest");

  // All'ingresso in preparazione nasce la lista; l'avvio resta bloccato finché ci sono voci aperte.
  await call(page.request, "POST", `/api/v1/security-tests/${created.key}/transitions`, { to: "In preparazione" });
  await page.reload();
  const list = page.getByRole("region", { name: "Lista di preparazione" });
  await expect(list).toBeVisible();
  const boxes = list.getByRole("checkbox");
  expect(await boxes.count()).toBeGreaterThan(2);
  const blocked = await page.request.post(`/api/v1/security-tests/${created.key}/transitions`, {
    data: { to: "In esecuzione" },
  });
  expect(blocked.status()).toBe(422);
  for (let i = 0; i < (await boxes.count()); i++) {
    await boxes.nth(i).click();
    await expect(boxes.nth(i)).toBeChecked();
    await networkStalled(page);
  }
  await call(page.request, "POST", `/api/v1/security-tests/${created.key}/transitions`, { to: "In esecuzione" });

  // Rilievo in blocco dal form.
  await page.reload();
  const findings = page.getByRole("region", { name: "Rilievi" });
  await findings.getByLabel("Titolo").first().fill("Sessione non invalidata al logout");
  await findings.getByRole("button", { name: "Registra i rilievi" }).click();
  await expect(findings.getByText("Sessione non invalidata al logout")).toBeVisible();
});

test("a 375 px: elenco e scheda del test senza scorrimento orizzontale", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 800 });
  await login(page, "admin");
  await page.goto("/security/test");
  await expect(page.getByRole("heading", { name: "Test di sicurezza" }).first()).toBeVisible();
  await networkStalled(page);
  await expectNoHorizontalScroll(page);
  const list = await call(page.request, "GET", "/api/v1/security-tests");
  if (list.items.length > 0) {
    await page.goto(`/security/test/${list.items[0].key}`);
    await expect(page.getByRole("region", { name: "Il test" })).toBeVisible();
    await networkStalled(page);
    await expectNoHorizontalScroll(page);
  }
});
