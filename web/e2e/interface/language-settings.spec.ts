// Lingua dell'interfaccia (passo 2), area configurazione: le pagine di
// configurazione e amministrazione si aprono in inglese (browser in inglese, nessuna scelta
// personale) e non lasciano parole italiane del prodotto. I nomi dei tipi, dei campi e dei
// processi sono dati dell'organizzazione e possono restare in italiano.
import { test, expect, type Page } from "@playwright/test";
import { call, login } from "../fixtures";

test.use({ locale: "en-US" });

// Parole dell'interfaccia (non dei dati) che in inglese non devono comparire.
// «Sicurezza operativa» è il nome di un ruolo, cioè un dato dell'organizzazione (in italiano nella demo).
const ITALIANO =
  /\b(Salva|Elimina|Archivia|Aggiungi|Cerca|Chiudi|Descrizione|Facoltativo|Facoltativa|Obbligatorio|Obbligatoria|Scegli|Duplica|Importa|Esporta|Nessuno|Nessun|Persone|Ruoli sugli oggetti|Sicurezza(?! operativa)|Avanzato|Anteprima|Crea il|Modifica|Passaggi|Regole|Proprietà|Gruppi)\b/;

async function englishPage(page: Page, path: string, titolo: string | RegExp) {
  await login(page, "admin");
  await page.goto(path);
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await expect(page.getByRole("heading", { name: titolo, level: 1 })).toBeVisible();
}

async function withoutItalian(page: Page) {
  const testo = await page.getByRole("main").innerText();
  const m = ITALIANO.exec(testo);
  const trovata = m?.[0] ?? null;
  expect(
    trovata,
    `parola italiana «${trovata}» in: …${testo.slice(Math.max(0, (m?.index ?? 0) - 80), (m?.index ?? 0) + 80)}…`,
  ).toBeNull();
}

test("processi: elenco ed editor in inglese", async ({ page }) => {
  await englishPage(page, "/processes", "Processes");
  await expect(page.getByRole("button", { name: "New process" })).toBeVisible();
  await expect(page.getByRole("columnheader", { name: "Priority" })).toBeVisible();
  await page.getByRole("button", { name: "New process" }).click();
  await expect(page.getByRole("region", { name: "New process" })).toBeVisible();
  await expect(page.getByText("From scratch")).toBeVisible();
  await expect(page.getByRole("button", { name: "Create and open the editor" })).toBeVisible();
  await withoutItalian(page);

  // L'editor visuale di un processo esistente: uno preciso del nucleo (il ciclo di vita dell'applicazione),
  // non il primo dell'elenco, che cambia con i moduli e porta nomi di fasi e passaggi che sono dati.
  const list = await call(page.request, "GET", "/api/v1/processes");
  const key = (list.items.find((p: { key: string }) => p.key === "application_standard") ?? list.items[0])
    .key as string;
  await page.goto(`/processes/${key}`);
  await expect(page.getByRole("button", { name: "+ Stage" })).toBeVisible();
  await expect(page.getByRole("complementary", { name: "Properties of the selected item" })).toBeVisible();
  await expect(page.getByText("Select a stage or a transition to edit it.")).toBeVisible();
  await expect(page.getByText("Issues", { exact: true }).first()).toBeVisible();
  await withoutItalian(page);
});

test("campi personalizzati in inglese", async ({ page }) => {
  await englishPage(page, "/settings/fields", "Custom fields");
  await expect(page.getByRole("button", { name: "New field" })).toBeVisible();
  await expect(page.getByPlaceholder("Search by name, key, or alias")).toBeVisible();
  await page.getByRole("button", { name: "New field" }).click();
  await expect(page.getByText("Set of values")).toHaveCount(0);
  await expect(page.getByText("Data type")).toBeVisible();
  await expect(page.getByText("Choose the type: each entry has an example.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Create the field" })).toBeVisible();
  await withoutItalian(page);
});

test("tipi di elemento in inglese", async ({ page }) => {
  await englishPage(page, "/settings/types", /Types|Item types/);
  await expect(page.getByRole("button", { name: "New type" })).toBeVisible();
  await expect(page.getByText("Every type has a name, an icon, and a color")).toBeVisible();
  await page.getByRole("button", { name: "New type" }).click();
  await expect(page.getByText("Where do you start?")).toBeVisible();
  await expect(page.getByRole("button", { name: "Continue" })).toBeVisible();
  await withoutItalian(page);
});

test("persone e accessi: schede e ruoli in inglese", async ({ page }) => {
  await englishPage(page, "/settings/people", "People and access");
  const org = page.getByRole("navigation", { name: "Organization" });
  await expect(page.getByRole("link", { name: "Members" })).toHaveAttribute("aria-current", "page");
  await org.getByRole("link", { name: "Roles", exact: true }).click();
  await expect(page.getByRole("link", { name: "Roles on items" })).toBeVisible();
  await expect(page.getByRole("button", { name: "New role" })).toBeVisible();
  await expect(page.getByText("System roles can't be edited")).toBeVisible();
  await withoutItalian(page);
  await org.getByRole("link", { name: "Corporate identity" }).click();
  await page.getByRole("link", { name: "Security" }).click();
  await expect(page.getByRole("heading", { name: "Two-factor authentication (MFA)" })).toBeVisible();
  await expect(page.getByText("Required for administrators")).toBeVisible();
});

test("moduli, registro di audit e webhook in inglese", async ({ page }) => {
  await englishPage(page, "/settings/modules", "Modules");
  await expect(page.getByText("Choose which parts of Regia your organization uses.")).toBeVisible();
  await withoutItalian(page);

  await page.goto("/settings/audit");
  await expect(page.getByRole("heading", { name: "Audit log", level: 1 })).toBeVisible();
  await expect(page.getByRole("button", { name: "Verify the chain" })).toBeVisible();
  await withoutItalian(page);

  await page.goto("/settings/webhooks");
  await expect(page.getByRole("heading", { name: "Webhooks", level: 1 })).toBeVisible();
  await expect(page.getByRole("button", { name: "New webhook" })).toBeVisible();
  await withoutItalian(page);
});

test("gestione dei test in inglese: configurazione, piano e cicli", async ({ page }) => {
  await englishPage(page, "/settings/test", "Test management");
  await expect(page.getByRole("region", { name: "Test tool" })).toBeVisible();
  await expect(page.getByRole("region", { name: "Automated tests from JUnit" })).toBeVisible();
  await withoutItalian(page);

  await page.goto("/test");
  await expect(page.getByRole("heading", { name: "Test plan", level: 1 })).toBeVisible();
  await expect(page.getByRole("button", { name: "New case" })).toBeVisible();
  await withoutItalian(page);

  await page.goto("/test/cycles");
  await expect(page.getByRole("heading", { name: "Test cycles", level: 1 })).toBeVisible();
  await withoutItalian(page);
});

test("revisione degli accessi in inglese", async ({ page }) => {
  await englishPage(page, "/settings/access-reviews", "Access review");
  await expect(page.getByRole("link", { name: "Application access" })).toBeVisible();
  await page.getByRole("button", { name: "New campaign" }).click();
  await expect(page.getByText("Roles granted to people")).toBeVisible();
  await expect(page.getByRole("button", { name: "Create draft" })).toBeVisible();
  await withoutItalian(page);
  await page.goto("/settings/access-reviews?tab=applications");
  await expect(page.getByText("Accounts", { exact: true }).first()).toBeVisible();
  await withoutItalian(page);
  await page.goto("/access-reviews");
  await expect(page.getByRole("heading", { name: "My access reviews", level: 1 })).toBeVisible();
  await withoutItalian(page);
});
