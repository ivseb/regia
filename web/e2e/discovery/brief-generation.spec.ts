import { test, expect, type Page } from "@playwright/test";
import { expectNoHorizontalScroll, login, uniq, call } from "../fixtures";

const enabled = { enabled: true, features: { drafts: true, impacts: true }, budget: { state: "ok" } };
const example = {
  name: "Verbale.txt",
  mimeType: "text/plain",
  buffer: Buffer.from("Nuovo riepilogo incassi\nIl portale dovrà pubblicare il riepilogo degli incassi ogni mese."),
};
const pane = (page: Page) => page.getByTestId("brief");
async function open(page: Page) {
  await page.goto("/projects/new");
  const box = pane(page);
  await box.getByRole("button", { name: "Apri", exact: true }).click();
  await box.locator('input[accept*="docx"]').setInputFiles(example);
  await expect(box.getByTestId("project-import")).toBeVisible();
  return box;
}

test("un servizio disattivato non offre azioni e la verifica non trasmette estratti", async ({ page }) => {
  await login(page, "admin");
  let calls = 0;
  let status: object = { enabled: false };
  await page.route("**/api/v1/ai/status", (r) => r.fulfill({ json: status }));
  await page.route("**/api/v1/ai/brief", (r) => {
    calls++;
    return r.abort();
  });
  const box = await open(page);
  const generate = box.getByRole("button", { name: /Invia estratti/ });
  await expect(generate).toHaveCount(0);
  await expect(box.locator('input[accept=".json"],input[accept*="pdf"]')).toHaveCount(0);
  await expect(box.getByText(/modello locale/i)).toHaveCount(0);
  await expect(box.getByText(/Scegli anche le immagini/)).toHaveCount(0);
  status = { ...enabled, budget: { state: "blocked" } };
  await open(page);
  await expect(box.getByText(/Budget AI esaurito/)).toBeVisible();
  await expect(generate).toHaveCount(0);
  status = enabled;
  await open(page);
  await box.getByRole("checkbox", { name: /autorizzo/ }).check();
  // Simula lo spegnimento nell'istante del clic. Un aggiornamento dello stato
  // in background prima del clic non deve rimuovere il pulsante da questa prova.
  await page.route("**/api/v1/ai/status", async (r) => {
    const clicked = await page.evaluate(() => document.body.hasAttribute("data-brief-click"));
    return r.fulfill({ json: clicked ? { enabled: false } : enabled });
  });
  await generate.evaluate((button) =>
    button.addEventListener(
      "click",
      () => {
        document.body.setAttribute("data-brief-click", "1");
      },
      { capture: true, once: true },
    ),
  );
  await generate.click();
  await expect(box.getByRole("alert")).toContainText("Generazione non disponibile");
  await expect(generate).toHaveCount(0);
  expect(calls).toBe(0);
});

test("avanzamento, annullamento, scadenza, ripresa e conservazione delle scelte", async ({ page }) => {
  await login(page, "admin");
  await page.route("**/api/v1/ai/status", (r) => r.fulfill({ json: enabled }));
  let calls = 0;
  let release!: () => void;
  const wait = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/api/v1/ai/brief", async (r) => {
    const n = ++calls;
    expect(r.request().headers().accept).toBe("text/event-stream");
    if (n === 1) await wait;
    const event = (name: string, value: unknown) => `event: ${name}\ndata: ${JSON.stringify(value)}\n\n`;
    const head = event("step", { stage: "generating" }) + event("step", { stage: "heartbeat" });
    const tail =
      n === 2
        ? event("error", { status: 504, code: "ai.brief_timeout" })
        : n === 3
          ? ""
          : event("done", { answer: { title: "Proposta verificabile", summary: "Incassi", requirements: [] } });
    await r.fulfill({ contentType: "text/event-stream", body: head + tail });
  });
  const box = await open(page);
  const generate = box.getByRole("button", { name: /Invia estratti/ });
  const start = async () => {
    await box.getByRole("checkbox", { name: /autorizzo/ }).check();
    await generate.click();
  };
  const phase = box.getByRole("combobox", { name: "Fase di partenza dichiarata" });
  await phase.click();
  await page.getByRole("option", { name: "Analisi", exact: true }).click();
  await box.getByRole("combobox", { name: "Origine della richiesta" }).click();
  await page.getByRole("option", { name: "Approvazione o riferimento esterno" }).click();
  await box.getByLabel("Riferimento esterno").fill("Comitato 23");
  await start();
  await expect.poll(() => calls).toBe(1);
  await expect(box.getByRole("timer")).toContainText(/[1-9]/);
  await expect(generate).toHaveCount(0);
  await box.getByRole("button", { name: "Annulla generazione" }).click();
  release();
  await expect(box.getByRole("alert")).toContainText("Generazione annullata");
  await expect(generate).toBeDisabled();
  await start();
  await expect(box.getByRole("alert")).toContainText("Tempo massimo superato");
  await start();
  await expect(box.getByRole("alert")).toContainText("Connessione interrotta");
  expect(calls).toBe(3);
  await start();
  await expect(box.getByLabel("Titolo del progetto")).toHaveValue("Proposta verificabile");
  await expect(phase).toContainText("Analisi");
  await expect(box.getByLabel("Riferimento esterno")).toHaveValue("Comitato 23");
  await page.setViewportSize({ width: 390, height: 844 });
  await expectNoHorizontalScroll(page);
});

test("l’origine usa una richiesta visibile, verificata anche sul server", async ({ page }) => {
  const me = await login(page, "admin");
  const title = uniq("Controllo origine");
  const req = await call<{ id: string; key: string }>(page.request, "POST", "/api/v1/demand/requests", { title });
  const box = await open(page);
  await box.getByRole("combobox", { name: "Origine della richiesta" }).click();
  await page.getByRole("option", { name: "Demand in Regia" }).click();
  const check = box.getByRole("button", { name: "Verifica progetto e duplicati" });
  await expect(check).toBeDisabled();
  await box.getByRole("combobox", { name: "Richiesta di origine" }).click();
  await page
    .getByRole("option", { name: new RegExp(req.key) })
    .first()
    .click();
  const done = page.waitForResponse((r) => r.url().endsWith("/projects/brief"));
  await check.click();
  const response = await done;
  expect(response.status()).toBe(200);
  const payload = response.request().postDataJSON();
  expect(payload.request_id).toBe(req.id);
  expect(payload.document.origin).toBe("");
  const bad = await page.request.post("/api/v1/projects/brief", {
    data: { ...payload, request_id: me.active_tenant!.member_id },
  });
  expect(bad.status()).toBe(404);
});

test("il blocco del credito esterno non è il budget mensile e non fa reinviare gli estratti", async ({ page }) => {
  await login(page, "admin");
  let calls = 0;
  await page.route("**/api/v1/ai/status", (r) =>
    r.fulfill({ json: calls ? { ...enabled, features: {}, billing_paused: { drafts: true } } : enabled }),
  );
  await page.route("**/api/v1/ai/brief", (r) => {
    calls++;
    return r.fulfill({
      contentType: "text/event-stream",
      body: 'event: error\ndata: {"status":409,"code":"ai.provider_billing"}\n\n',
    });
  });
  const box = await open(page);
  await box.getByRole("checkbox", { name: /autorizzo/ }).check();
  await box.getByRole("button", { name: /Invia estratti/ }).click();
  await expect(box.getByRole("alert")).toContainText("verifica della fatturazione");
  await expect(box.getByRole("button", { name: /Invia estratti/ })).toHaveCount(0);
  await expect(box.getByTestId("project-import")).toBeVisible();
  expect(calls).toBe(1);
});
