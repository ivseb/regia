// «Quattro occhi» (docs/quattro-occhi.md): chi ha la delega prepara una modifica sensibile, un secondo
// responsabile la trova nel «Da fare», guarda cosa cambia e la approva. Chi l'ha preparata non può approvarla.
// Si usano due responsabili dei rischi (rischi@ e rischi2@) e la politica di accettazione dei rischi,
// salvata con le stesse regole di prima: la modifica è sensibile ma non cambia i dati degli altri test.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, mostraTutteDaFare } from "../fixtures";

type Rules = { when: Record<string, unknown>; steps: unknown[] }[];

test("una responsabile prepara, l'altra la trova nel Da fare e approva", async ({ page, playwright, baseURL }) => {
  const prima = await apiAs(playwright, baseURL!, "rischi");
  const cfg = await call<{ policy: { rules: Rules } }>(prima.req, "GET", "/api/v1/risk-config");
  test.skip(!cfg.policy?.rules?.length, "nessuna politica di accettazione dei rischi nei dati demo");

  // La modifica sensibile non entra in vigore: risposta 202 con la proposta.
  const r = await prima.req.put("/api/v1/risk-config/acceptance-policy", { data: { rules: cfg.policy.rules } });
  expect(r.status()).toBe(202);
  const { proposal_id: id } = (await r.json()) as { proposed: boolean; proposal_id: string };
  expect(id).toBeTruthy();

  try {
    // Chi l'ha preparata la vede, ma non può approvarla; può ritirarla.
    await login(page, "rischi");
    await page.goto(`/configurazione/modifiche/${id}`);
    await expect(page.getByRole("heading", { name: /Chi accetta i rischi/ }).first()).toBeVisible();
    await expect(page.getByTestId("modifica-stato")).toContainText("In attesa di approvazione");
    await expect(page.getByTestId("modifica-approva")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Ritira" })).toBeVisible();
    // La riga sulla pagina dell'oggetto.
    await page.goto("/rischi?tab=configurazione");
    await expect(page.getByTestId("proposta-in-attesa").first()).toContainText("in attesa di approvazione");

    // L'altra responsabile: la proposta è nel suo «Da fare».
    await login(page, "rischi2");
    await page.goto("/da-fare");
    await mostraTutteDaFare(page);
    const sezione = page.locator("#da-fare-configurazione");
    await expect(sezione).toContainText("Modifiche da approvare");
    await expect(sezione.getByTestId("dafare-modifica").first()).toContainText("Chi accetta i rischi");
    await sezione.getByRole("link", { name: "Guarda e decidi" }).first().click();
    await expect(page).toHaveURL(new RegExp(`/configurazione/modifiche/${id}`));
    await expect(page.getByTestId("modifica-pagina")).toContainText("Cosa cambia");
    await expectNoHorizontalScroll(page);

    // Il rifiuto chiede una motivazione; poi approva.
    await page.getByTestId("modifica-rifiuta").click();
    await expect(page.getByTestId("modifica-rifiuta-conferma")).toBeDisabled();
    await page.getByRole("button", { name: "Annulla" }).click();
    await page.getByTestId("modifica-approva").click();
    await expect(page.getByTestId("modifica-stato")).toContainText("Approvata");
    await page.goto("/da-fare");
    await mostraTutteDaFare(page);
    await expect(page.locator("#da-fare-configurazione")).toHaveCount(0);
  } finally {
    // Se qualcosa è andato storto la proposta in attesa si ritira, per non lasciare tracce.
    await prima.req.post(`/api/v1/config-proposals/${id}/withdraw`);
  }
});

test.describe("telefono", () => {
  test.use({ viewport: { width: 375, height: 812 }, isMobile: true, hasTouch: true });

  test("375 px: l'elenco delle modifiche e l'elenco delle cose sensibili non scorrono in orizzontale", async ({
    page,
  }) => {
    await login(page, "admin");
    await page.goto("/configurazione/modifiche");
    await expect(page.getByTestId("modifiche-pagina")).toBeVisible();
    await expect(page.getByTestId("sensibile-approval_policy")).toBeEnabled();
    await expectNoHorizontalScroll(page);
  });
});

test("solo l'amministratore cambia l'elenco di cosa passa dai quattro occhi", async ({ page }) => {
  await login(page, "rischi");
  await page.goto("/configurazione/modifiche");
  await expect(page.getByTestId("modifiche-sensibili")).toContainText("Solo l'amministratore");
  await expect(page.getByTestId("sensibile-risk_matrix")).toBeDisabled();
  await expect(page.getByTestId("sensibili-salva")).toHaveCount(0);
});
