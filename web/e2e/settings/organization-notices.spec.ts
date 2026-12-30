// Avvisi dell'organizzazione (docs/org-notices.md): il responsabile di un solo processo scrive
// una regola «quando una richiesta entra in una fase, avvisa un gruppo» dalla scheda Avvisi del processo,
// la ritrova nella pagina d'insieme, la modifica e la cancella; le preferenze personali mostrano che in app
// l'avviso è sempre; chi non è responsabile non può scriverla.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";

test("il responsabile di un processo scrive, modifica e cancella una regola di avviso", async ({
  page,
  playwright,
  baseURL,
}) => {
  const adm = await apiAs(playwright, baseURL!, "admin");
  const proc = await call<{ type: string }>(adm.req, "GET", "/api/v1/processes/demand_standard");
  const nome = uniq("Processo avvisi");
  const key = nome.toLowerCase().replace(/[^a-z0-9]+/g, "_");
  await call(adm.req, "POST", "/api/v1/processes", { key, name: nome, type: proc.type, copy_from: "demand_standard" });
  const gruppo = uniq("Gruppo avvisi");
  const g = await call<{ id: string }>(adm.req, "POST", "/api/v1/admin/groups", { name: gruppo });
  const lead = await apiAs(playwright, baseURL!, "lead");
  const leadMe = await call<{ active_tenant: { member_id: string } }>(lead.req, "GET", "/api/v1/me");
  const owner = await call<{ id: string }>(adm.req, "POST", "/api/v1/config-owners", {
    area: "processes",
    kind: "process",
    key,
    member_id: leadMe.active_tenant.member_id,
  });
  try {
    // Chi non è responsabile non vede né scrive le regole.
    const sponsor = await apiAs(playwright, baseURL!, "sponsor");
    expect((await sponsor.req.get("/api/v1/org-notification-rules")).status()).toBe(403);

    // La scheda Avvisi del processo.
    await login(page, "lead");
    await page.goto(`/processes/${key}`);
    await page.getByRole("tab", { name: "Avvisi", exact: true }).click();
    const scheda = page.getByTestId("avvisi-processo");
    await expect(scheda.getByRole("status")).toContainText("Nessuna regola di avviso");
    await scheda.getByTestId("avvisi-nuova").click();
    const modulo = page.getByTestId("avvisi-modulo");
    // Senza fase e senza destinatario non si salva.
    await expect(modulo.getByRole("button", { name: "Crea la regola" })).toBeDisabled();
    await scegli(modulo.getByRole("combobox", { name: "Fase", exact: true }), "Approvazione");
    await modulo.getByTestId("avvisi-aggiungi-destinatario").click();
    await scegli(modulo.getByRole("combobox", { name: "Destinatario 1", exact: true }), gruppo, { cerca: gruppo });
    // Il server di prova non ha l'SMTP: l'email non si può scegliere e lo dice.
    await expect(modulo.getByText("Questo server non invia email")).toBeVisible();
    await expect(modulo.getByText("In app: sempre")).toBeVisible();
    await modulo.getByRole("button", { name: "Crea la regola" }).click();

    const regola = scheda.getByTestId("avvisi-regola");
    await expect(regola).toHaveCount(1);
    await expect(regola).toContainText(
      `Quando un elemento di ${nome} entra in Approvazione, avvisa il gruppo ${gruppo} in app.`,
    );
    // «Ultime modifiche qui» del processo la mostra.
    await expect(page.getByTestId("ultime-modifiche")).toContainText("Regola di avviso creata");

    // Modifica: un testo breve.
    await regola.getByRole("button", { name: /^Modifica la regola/ }).click();
    await page.getByTestId("avvisi-modulo").getByLabel("Testo breve (facoltativo)").fill("Da guardare entro domani");
    await page.getByTestId("avvisi-modulo").getByRole("button", { name: "Salva la regola" }).click();
    await expect(scheda.getByTestId("avvisi-regola")).toContainText("Testo dell'avviso: «Da guardare entro domani»");
    await expect(page.getByTestId("ultime-modifiche")).toContainText("Regola di avviso modificata");

    // Spegnere e riaccendere.
    await scheda.getByTestId("avvisi-regola").getByRole("button", { name: "Spegni" }).click();
    await expect(scheda.getByTestId("avvisi-regola")).toContainText("Spenta");
    await scheda.getByTestId("avvisi-regola").getByRole("button", { name: "Riattiva" }).click();
    await expect(scheda.getByTestId("avvisi-regola")).toContainText("Attiva");

    // La pagina d'insieme mostra la regola, con la sua frase.
    await page.goto("/settings/notices");
    await expect(page.getByRole("heading", { name: "Avvisi dell'organizzazione", level: 1 })).toBeVisible();
    const together = page.getByTestId("avvisi-regola").filter({ hasText: nome });
    await expect(together).toHaveCount(1);
    await expect(together).toContainText(`avvisa il gruppo ${gruppo}`);
    await expect(page.getByTestId("ultime-modifiche").first()).toBeVisible();
    // Dall'indice delle impostazioni e dalla domanda «Cosa vuoi fare?».
    await page.goto("/settings");
    // «Altre N domande» c'è solo con più di sei domande: prima si aspetta che la sezione ci sia.
    await expect(page.getByRole("region", { name: "Cosa vuoi fare?" })).toBeVisible();
    if (await page.getByTestId("cosa-fare-altre").isVisible()) await page.getByTestId("cosa-fare-altre").click();
    await expect(page.getByRole("link", { name: "Avvisare un gruppo quando si entra in una fase" })).toBeVisible();
    await expect(page.getByRole("link", { name: /^Apri Avvisi dell'organizzazione/ })).toBeVisible();

    // Telefono a 375 px: niente scorrimento orizzontale, nella pagina d'insieme, nel modulo e nella scheda del processo.
    await page.setViewportSize({ width: 375, height: 800 });
    await page.goto("/settings/notices");
    await expect(page.getByTestId("avvisi-regola").filter({ hasText: nome })).toBeVisible();
    await expectNoHorizontalScroll(page);
    await page
      .getByTestId("avvisi-regola")
      .filter({ hasText: nome })
      .getByRole("button", { name: /^Modifica la regola/ })
      .click();
    await expect(page.getByTestId("avvisi-modulo")).toBeVisible();
    await expectNoHorizontalScroll(page);
    await page.goto(`/processes/${key}`);
    await page.getByRole("tab", { name: "Avvisi", exact: true }).click();
    await expect(page.getByTestId("avvisi-processo")).toBeVisible();
    await expectNoHorizontalScroll(page);
    await page.setViewportSize({ width: 1400, height: 900 });

    // Le preferenze: in app l'avviso dell'organizzazione è sempre, l'email si sceglie.
    await page.goto("/profile#notifications");
    await page.getByRole("button", { name: /^Per conoscenza: / }).click();
    await expect(page.getByTestId("preferenze-obbligatorio")).toContainText(
      "In app: sempre (lo decide l'organizzazione)",
    );

    // Cancellare chiede conferma.
    await page.goto(`/processes/${key}`);
    await page.getByRole("tab", { name: "Avvisi", exact: true }).click();
    const riga = page.getByTestId("avvisi-processo").getByTestId("avvisi-regola");
    await riga.getByRole("button", { name: "Cancella", exact: true }).click();
    await riga.getByRole("button", { name: "Cancellare la regola?", exact: true }).click();
    await expect(page.getByTestId("avvisi-processo").getByRole("status")).toContainText("Nessuna regola di avviso");
    await expect(page.getByTestId("ultime-modifiche")).toContainText("Regola di avviso cancellata");
  } finally {
    await adm.req.delete(`/api/v1/config-owners/${owner.id}`);
    await adm.req.delete(`/api/v1/admin/groups/${g.id}`);
  }
});
