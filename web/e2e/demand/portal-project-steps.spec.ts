// Portale: quando il progetto aspetta un passaggio di chi guarda, il portale lo dice in home e lo fa fare dalla pagina del
// progetto; prima rispondeva «non hai decisioni da prendere» e il progetto restava fermo.
import { expect, test } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, memberId, uniq } from "../fixtures";

test("chi ha solo il portale fa il passaggio del progetto che spetta a lui", async ({ page, playwright, baseURL }) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const person = await memberId(admin.req, "Luca Neri");
  const project = await call(admin.req, "POST", "/api/v1/projects", {
    title: uniq("Aspetta il via"),
    template: "mixed",
  });
  await call(admin.req, "PUT", `/api/v1/elements/${project.key}/stakeholders/sponsor`, {
    member_id: person,
    reason: "Rappresenta il business",
  });
  await login(page, "richiedente");
  // Quali passaggi spettano alla persona lo decide il server, che ha la sua prova: qui si risponde come farebbe con un
  // processo che le riserva il via, e si guarda che cosa ne fa il portale.
  const step = {
    to: "In esecuzione",
    label: "Avvia il progetto",
    forward: true,
    confirm: "start",
    comment_required: false,
    gates: [],
    blocked: [],
  };
  let started = false;
  await page.route("**/api/v1/todo", async (route) => {
    const r = await route.fetch();
    const body = await r.json();
    if (!started)
      body.projects.push({
        kind: "project_step",
        id: project.id,
        key: project.key,
        title: project.title,
        state: "In pianificazione",
        late: false,
        step,
      });
    await route.fulfill({ response: r, json: body });
  });
  await page.route(`**/api/v1/elements/${project.key}`, async (route) => {
    const r = await route.fetch();
    await route.fulfill({ response: r, json: { ...(await r.json()), transitions: started ? [] : [step] } });
  });
  await page.route("**/api/v1/elements/*/transitions", async (route) => {
    expect(route.request().postDataJSON()).toEqual({ to: step.to });
    started = true;
    await route.fulfill({ json: {} });
  });
  let slow = false;
  await page.route(`**/api/v1/portal/requests/${project.key}`, async (route) => {
    if (slow) await new Promise((done) => setTimeout(done, 1500));
    await route.continue();
  });
  await page.goto("/portal");
  const home = page.getByTestId("portale-aspetta-te");
  await expect(home).toContainText("il passaggio dopo spetta a te");
  await home.getByRole("listitem").filter({ hasText: project.key }).getByRole("link").click();

  const box = page.getByTestId("portale-passaggi");
  await expect(box.getByRole("heading", { name: "Tocca a te" })).toBeVisible();
  await expect(page.getByTestId("portale-progetto-nessuna-firma")).toHaveCount(0);
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
  await box.getByRole("button", { name: step.label, exact: true }).click();
  // Il passaggio è importante: prima si legge che cosa succede.
  const ask = box.getByTestId("conferma-passaggio");
  await expect(ask).toBeVisible();
  expect(started).toBe(false);
  // Se intanto un collega cambia qualcosa la pagina si rilegge, ma la conferma resta aperta.
  slow = true;
  const again = page.waitForRequest(`**/api/v1/portal/requests/${project.key}`);
  await call(admin.req, "POST", `/api/v1/elements/${project.key}/comments`, { body: "Ci siamo quasi" });
  await again;
  await page.waitForTimeout(300);
  expect(await ask.isVisible()).toBe(true);
  slow = false;
  await ask.getByRole("button").first().click();
  await expect(page.getByTestId("portale-passaggio-fatto")).toContainText(project.key);
  await page.goto("/portal");
  await expect(page.getByTestId("portale-aspetta-te")).toHaveCount(0);
  await admin.req.dispose();
});
