// Modello di partenza «Persona sola / home lab»: da «Inizia da qui» a una board kanban pronta, in un passo.
// Non si applica al tenant demo condiviso: il test crea un'organizzazione nuova e ci passa.
import { test, expect } from "@playwright/test";
import { call, login } from "../fixtures";

test("persona sola: un passo da «Inizia da qui» alla board con Attività e Idea", async ({ page }) => {
  await login(page, "admin");
  const id = Date.now().toString(36) + Math.floor(Math.random() * 1e4).toString(36);
  const slug = `persona-${id}`;
  const created = await page.request.post("/api/v1/platform/tenants", { data: { name: `Home lab ${id}`, slug } });
  expect(created.ok(), `creazione organizzazione: ${created.status()}`).toBeTruthy();
  const me = await call(page.request, "GET", "/api/v1/me");
  const t = me.tenants.find((x: { slug: string }) => x.slug === slug);
  expect(t, "organizzazione creata").toBeTruthy();
  const sw = await page.request.post("/api/v1/me/tenant", { data: { tenant_id: t.tenant_id } });
  expect(sw.ok()).toBeTruthy();

  // «Inizia da qui»: «Solo il lavoro di un team», con la chiave della board (unica nell'organizzazione) e il nome del team.
  await page.goto("/settings/setup");
  await page.getByTestId("avvio-scelta-team").check();
  const campi = page.getByTestId("persona-campi");
  const chiave = `E${id
    .replace(/[^a-z0-9]/g, "")
    .toUpperCase()
    .slice(0, 8)}`;
  await campi.getByRole("textbox", { name: "Chiave della board" }).fill(chiave);
  await page.getByRole("button", { name: "Vedi che cosa si prepara" }).click();
  const anteprima = page.getByTestId("modello-anteprima");
  // Chi lavora da solo vede solo il lavoro: niente comitati, uffici o approvazioni.
  await expect(anteprima.getByTestId("racconto-work")).toContainText("Fatto");
  await expect(anteprima.getByTestId("racconto-request")).toHaveCount(0);
  await expect(anteprima.getByTestId("racconto-todo")).not.toContainText("comitat");
  await expect(page.getByRole("combobox", { name: "Mostra il lavoro di" })).toHaveCount(0);
  await expect(anteprima).toContainText("Attività");
  await expect(anteprima).toContainText("Idea");
  await expect(anteprima).toContainText("Home lab");
  await expect(anteprima).toContainText(`${chiave} · Kanban`);
  await page.getByTestId("avvio-applica").click();
  await expect(page.getByTestId("modello-applicato")).toBeVisible();

  // La board dello spazio: kanban senza sprint, tre colonne.
  await page.getByTestId("modello-apri-board").click();
  await expect(page).toHaveURL(new RegExp(`space=${chiave}`));
  await expect(page.getByRole("heading", { name: "Board", level: 1 })).toBeVisible();
  for (const column of ["Da fare", "In corso", "Fatto"]) {
    await expect(page.getByRole("group", { name: new RegExp(`^${column}: \\d+ element[io]$`) })).toBeVisible();
  }
  await expect(page.getByRole("group", { name: /^In revisione/ })).toHaveCount(0);

  // Una card di tipo Attività creata dalla board.
  await page.getByRole("button", { name: "Nuovo elemento" }).click();
  const dialog = page.getByRole("dialog");
  // Il tipo si sceglie dalle schede in cima al dialogo.
  await dialog.getByRole("radio", { name: "Attività" }).click();
  await dialog.getByRole("textbox", { name: /Titolo/ }).fill("Prima attività del laboratorio");
  await dialog.getByRole("button", { name: "Crea" }).click();
  const card = page.getByRole("article", { name: /Prima attività del laboratorio$/ });
  await expect(card).toBeVisible();
  await expect(page.getByRole("group", { name: "Da fare: 1 elemento" })).toBeVisible();

  // Anche Idea va sulla board; Story ed Epic (archiviati) e i Punti (tolti) non si propongono.
  await page.getByRole("button", { name: "Nuovo elemento" }).click();
  const d2 = page.getByRole("dialog");
  await expect(d2.getByRole("radio", { name: "Story" })).toHaveCount(0);
  await expect(d2.getByRole("radio", { name: "Epic" })).toHaveCount(0);
  await d2.getByRole("radio", { name: "Idea" }).click();
  await expect(d2.getByRole("textbox", { name: /Punti/ })).toHaveCount(0);
  await d2.getByRole("textbox", { name: /Titolo/ }).fill("Prima idea del laboratorio");
  await d2.getByRole("button", { name: "Crea" }).click();
  await expect(page.getByRole("article", { name: /Prima idea del laboratorio$/ })).toBeVisible();
  await expect(page.getByRole("group", { name: "Da fare: 2 elementi" })).toBeVisible();

  // Riapplicarlo non duplica niente (via API: anteprima senza oggetti nuovi).
  const dopo = await call(
    page.request,
    "GET",
    `/api/v1/setup/models/solo_person?board_key=${chiave}&team_name=${encodeURIComponent("Home lab")}`,
  );
  expect(dopo.new).toBe(0);
});
