import { test, expect, type Locator } from "@playwright/test";
import { login, call, apiAs, expectNoHorizontalScroll, uniq } from "../fixtures";

test("la stessa change vista da chi chiede, chi decide e l’amministratore", async ({
  page,
  browser,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const code = "AUT" + Date.now().toString(36).toUpperCase();
  await call(admin.req, "POST", "/api/v1/architecture/applications", { name: uniq("Portale agenzie"), code });
  const reviewer = await browser.newPage({ baseURL, locale: "it-IT", viewport: { width: 1400, height: 940 } });
  const who = await login(reviewer, "lead");
  await login(page, "dm");
  const req = page.request,
    title = uniq("Adeguamento premio polizza");
  const c = await call(req, "POST", "/api/v1/changes", {
    title,
    class: "Normale",
    applications: [code],
    window_start: new Date(Date.now() + 86400000).toISOString(),
    window_end: new Date(Date.now() + 90000000).toISOString(),
    fields: {
      impatto_change: "Medio",
      esposizione_change: "Medio",
      strategia_rollback: "Ripristinare la versione precedente e il salvataggio prima della finestra.",
    },
  });
  const base = "/api/v1/elements/" + c.key;
  const id = (await call(req, "GET", base)).element.id;
  const api = "/api/v1/elements/" + id;
  await call(req, "PUT", api + "/stakeholders/application_owner", {
    member_id: who.active_tenant!.member_id,
    replace: true,
  });
  await call(req, "POST", api + "/transitions", { to: "In autorizzazione" });
  const data = await call(reviewer.request, "GET", base);
  const step = data.approvals[0].steps[0];
  await expect(step.approver).toContain("Paolo Riva");
  expect(step.can_decide).toBe(true);
  const registry = "/change/calendar?view=log";
  await page.goto(registry + "&filter=mine&q=" + c.key);
  const mine = page.getByTestId("change-register");
  await expect(mine).toContainText("creato da un collega");
  await mine.getByText(title, { exact: true }).click();
  const guide = page.getByTestId("change-guide");
  await expect(guide).toContainText("In attesa di autorizzazione");
  await expect(guide).toContainText("Sara Villa");
  await expect(guide).toContainText("Paolo Riva");
  await expect(guide).not.toContainText("Vai alla decisione");
  await page.screenshot({ path: test.info().outputPath("richiedente.png") });
  const pending = registry + "&filter=decisions&q=" + c.key;
  await page.goto(pending);
  await expect(mine).toContainText("Nessun change");
  await reviewer.goto(pending);
  const queue = reviewer.getByTestId("change-register");
  await expect(queue).toContainText(title);
  await queue.getByRole("link", { name: "Esamina la richiesta" }).click();
  const task = reviewer.getByTestId("change-guide");
  await expect(task).toContainText("Devi valutare");
  await expect(task).toContainText("Ripristinare");
  await reviewer.screenshot({ path: test.info().outputPath("approvatore.png") });
  await reviewer.setViewportSize({ width: 375, height: 820 });
  await expectNoHorizontalScroll(reviewer);
  await login(page, "admin");
  await page.goto(pending);
  await expect(mine).toContainText("Nessun change");
  await page.goto("/e/" + c.key);
  await expect(guide).toContainText("amministratore");
  await call(reviewer.request, "POST", "/api/v1/approvals/steps/" + step.id + "/decision", {
    decision: "approved",
    comment: "Piano completo",
  });
  await reviewer.goto(pending);
  await expect(queue).toContainText("Nessun change");
  await page.reload();
  await expect(guide).toContainText("Autorizzazione registrata");
  const second = code + "B";
  await call(admin.req, "POST", "/api/v1/architecture/applications", { name: uniq("Calcolo premi"), code: second });
  await call(admin.req, "PUT", "/api/v1/changes/" + c.key + "/applications", { add: [second] });
  await page.reload();
  await expect(guide).toContainText("Perimetro cambiato");
  await expect(guide).toContainText(second);
  await reviewer.goto("/e/" + c.key);
  await expect(task).toContainText("Perimetro cambiato");
  await expect(task.getByRole("button", { name: /Autorizza d.ufficio/ })).toHaveCount(0);
  await expectNoHorizontalScroll(reviewer);
  await guide.getByRole("button", { name: /Autorizza d.ufficio/ }).click();
  const confirm = guide.getByRole("button", { name: "Conferma e registra" });
  await expect(confirm).toBeDisabled();
  await guide.getByRole("textbox").fill("Entrambi gli applicativi verificati per la stessa finestra");
  await confirm.click();
  await expect(guide).toContainText("Revisione 2");
  await guide.locator("summary").click();
  await expect(guide).toContainText("Revisione 1");
  await expect(guide).toContainText("Superato");
  await expect(guide).toContainText("Decisione d’ufficio");
  await reviewer.close();
  await admin.req.dispose();
});

test("sul telefono si raggiungono il registro, la coda e il CAB con comandi di almeno 44 px", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 812 });
  await login(page, "admin");
  const touch = async (control: Locator) => {
    await expect(control).toBeVisible();
    // Misura il layout in pixel CSS senza le frazioni delle animazioni di ingresso.
    const side = await control.evaluate((el: HTMLElement) => Math.min(el.offsetWidth, el.offsetHeight));
    expect(side).toBeGreaterThanOrEqual(44);
  };
  await page.goto("/change/calendar");
  const guide = page.getByTestId("delivery-guide");
  await touch(guide.getByRole("link", { name: "Registro change" }));
  await touch(guide.getByRole("link", { name: "Le mie decisioni" }));
  await expectNoHorizontalScroll(page);
  // Con dei rilasci già in vista la guida non serve più: restano i due comandi.
  await page.goto("/releases");
  await touch(page.getByTestId("nuovo-change"));
  await touch(page.getByTestId("apri-pianifica"));
  await expect(page.getByTestId("delivery-guide")).toHaveCount(0);
  await expectNoHorizontalScroll(page);
  await page.goto("/change/cab");
  const inbox = page.getByTestId("cab-desk").getByRole("link", { name: "Le mie decisioni" });
  await touch(inbox);
  await inbox.click();
  await expect(page.getByTestId("change-register").getByRole("button", { name: "Devo decidere" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await expectNoHorizontalScroll(page);
});
