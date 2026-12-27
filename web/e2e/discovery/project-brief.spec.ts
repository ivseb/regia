import { test, expect } from "@playwright/test";
import { apiAs, call, login, uniq, expectNoHorizontalScroll, wholeCompany } from "../fixtures";

test("due responsabili, due titoli, stesso BR e revisioni concorrenti", async ({ playwright, baseURL }) => {
  const [a, b] = await Promise.all(["lead", "dm"].map((w) => apiAs(playwright, baseURL!, w)));
  const title = uniq("Indennizzo veloce");
  const sample = title.split(" ").at(-1);
  const sources = Array.from({ length: 16 }, (_, i) => ({
    id: i + 1,
    text: `Per ${sample} il rimborso ${i} deve verificare la copertura della garanzia ${sample} in fase ${i} di liquidazione dei sinistri.${i}`,
  }));
  const origin = "CAPEX-" + Date.now();
  const document = {
    title,
    origin,
    summary: "Liquidazione",
    phase: "Analisi",
    kind: "br",
    sources,
    requirements: [],
    systems: [],
    questions: [],
  };
  const data = { document, tenant: a.me.active_tenant!.tenant_id, mode: "save" };
  const path = "/api/v1/projects/brief";
  const submit = (req: typeof a.req, payload: unknown) => call(req, "POST", path, payload);
  const [first, other] = await Promise.all([
    submit(a.req, data),
    submit(b.req, { ...data, document: { ...document, title: uniq("Altra copia") } }),
  ]);
  expect([first.status, other.status].sort()).toEqual(["duplicate", "saved"]);
  expect(first.key).toBe(other.key);
  const owner = first.status === "saved" ? a : b;
  const key = first.key;
  const edited = {
    ...data,
    document: {
      ...document,
      title: uniq("Ridenominato"),
      sources: [{ id: 1, text: "Aggiornamento delle condizioni per la liquidazione" }, ...sources.slice(1)],
    },
  };
  const preview = await submit(a.req, edited);
  expect(preview).toMatchObject({ status: "review", key, match: "similar", revision: 1 });
  const changes = { ...edited, target: key, revision: 1 };
  const newer = {
    ...changes,
    document: {
      ...edited.document,
      sources: [{ id: 1, text: "Importo aggiornato per la seconda volta" }, ...sources.slice(1)],
    },
  };
  const results = await Promise.all([submit(owner.req, changes), submit(owner.req, newer)]);
  expect(results.map((x) => x.status).sort()).toEqual(["review", "saved"]);
  expect((await call(a.req, "GET", `/api/v1/projects/${key}/briefs`)).items).toHaveLength(2);
  expect((await submit(a.req, data)).status).toBe("duplicate");
  const older = await submit(b.req, {
    ...data,
    mode: "check",
    document: {
      ...document,
      title: "Cambio titolo",
      sources: [{ id: 1, text: "Un allegato completamente diverso dal documento di partenza." }],
    },
  });
  expect(older).toMatchObject({ status: "review", key, match: "origin" });
  const wrong = await a.req.post(path, { data: { ...data, tenant: "other" } });
  expect(wrong.status()).toBe(403);
  await Promise.all([a.req.dispose(), b.req.dispose()]);
});

test("importazione T0 e prova annullata nella pagina di progetto", async ({ page }) => {
  await login(page, "admin");
  const name = uniq("Nuove coperture");
  await page.goto("/projects/new");
  const box = page.getByTestId("brief");
  const btn = (name: string) => box.getByRole("button", { name, exact: true });
  await btn("Apri").click();
  const file = {
    name: "BR - " + name + ".txt",
    mimeType: "text/plain",
    buffer: Buffer.from(
      name + "\nLa polizza deve includere la copertura per eventi atmosferici sul canale agenti. " + name,
    ),
  };
  await box.locator('input[accept*="docx"]').setInputFiles(file);
  await expect(box.getByText("Progetto esistente, se noto")).toHaveCount(0);
  await box.getByRole("combobox", { name: "Fase di partenza dichiarata" }).click();
  await page.getByRole("option", { name: "Analisi", exact: true }).click();
  await box.getByRole("combobox", { name: "Origine della richiesta" }).click();
  await page.getByRole("option", { name: "Approvazione o riferimento esterno" }).click();
  await expect(btn("Verifica progetto e duplicati")).toBeDisabled();
  await box.getByLabel("Riferimento esterno").fill("Comitato " + name);
  await btn("Verifica progetto e duplicati").click();
  await expect(box.getByTestId("project-match")).toContainText("Nessuna corrispondenza");
  await box.getByText(/^Requisiti e criteri di accettazione/).click();
  await box.getByRole("checkbox", { name: /Crea requisito/ }).check();
  await box.getByRole("combobox", { name: /Chi verifica i requisiti/ }).click();
  await page
    .getByRole("option", { name: /sicurezza/i })
    .first()
    .click();
  await expect(btn("Prova senza salvare")).toBeDisabled();
  await wholeCompany(box);
  await btn("Prova senza salvare").click();
  await expect(box.getByText(/Prova riuscita/)).toBeVisible();
  await btn("Ripeti la verifica").click();
  await expect(box.getByTestId("project-match")).toContainText("Nessuna corrispondenza");
  await btn("Importa il progetto").click();
  await expect(box.getByTestId("project-match")).toContainText("Documento registrato");
  await box.getByRole("link", { name: /Apri il progetto/ }).click();
  await expect(page.getByText("Documenti importati", { exact: true })).toBeVisible();
  await btn("Apri").click();
  await box.locator('input[accept*="docx"]').setInputFiles({ ...file, name: "copia.txt" });
  await btn("Verifica progetto e duplicati").click();
  await expect(box.getByTestId("project-match")).toContainText("Documento già importato");
  await page.setViewportSize({ width: 390, height: 840 });
  await expectNoHorizontalScroll(page);
});
