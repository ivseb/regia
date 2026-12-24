// Le pagine di configurazione mostrano solo ciò che si può fare davvero: le pagine dei moduli spenti lo dicono,
// chi gestisce il portale ne cambia i testi, chi gestisce le valutazioni non trova una procedura che lo rifiuta,
// nessuna scelta la fa l'ordine dell'elenco e al posto di un comitato che manca c'è scritto che cosa manca.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { apiAs, call, createTenant, login, uniq } from "../fixtures";

type Playwright = Parameters<typeof apiAs>[0];

async function newOrg(playwright: Playwright, baseURL: string): Promise<{ slug: string; req: APIRequestContext }> {
  const root = await apiAs(playwright, baseURL, "admin");
  const slug = `cfg-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
  await createTenant(root.req, "Org configurazione " + slug, slug);
  await root.req.dispose();
  const { req } = await apiAs(playwright, baseURL, "admin", slug);
  return { slug, req };
}

/** Affida un'area intera a chi, di suo, non amministra niente; restituisce come togliergliela. */
async function giveArea(playwright: Playwright, baseURL: string, who: string, area: string) {
  const adm = await apiAs(playwright, baseURL, "admin");
  const person = await apiAs(playwright, baseURL, who);
  const owner = await call<{ id: string }>(adm.req, "POST", "/api/v1/config-owners", {
    area,
    member_id: person.me.active_tenant!.member_id,
  });
  return () => call(adm.req, "DELETE", `/api/v1/config-owners/${owner.id}`);
}

test("con i moduli spenti le loro impostazioni spariscono e l'indirizzo dice perché", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { slug, req } = await newOrg(playwright, baseURL!);
  await call(req, "PUT", "/api/v1/tenant/modules", {
    modules: { demand: false, projects: false, grc: false, testing: false },
  });
  await login(page, "admin", slug);
  await page.goto("/settings");
  await expect(page.getByRole("heading", { name: "Configurazione", level: 1 })).toBeVisible();
  for (const to of ["/settings/document-plan", "/settings/plan-templates", "/settings/portal", "/settings/involve"])
    await expect(page.locator(`main a[href="${to}"]`)).toHaveCount(0);
  await expect(page.locator('main a[href="/settings/indicators"]')).toHaveCount(0);
  for (const to of ["/settings/document-plan", "/settings/portal"]) {
    await page.goto(to);
    await expect(page.getByRole("heading", { name: "Modulo spento", level: 1 })).toBeVisible();
    await expect(page.getByRole("link", { name: "Vai ai moduli" })).toBeVisible();
  }
  await page.goto("/settings/who-approves");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(page.getByRole("button", { name: /Budget|Trasferimenti|Accettazione dei test/ })).toHaveCount(0);
});

test("scadenze e budget non stanno nell'indice ma si trovano cercando", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/settings");
  await expect(page.getByTestId("obiettivo-finance")).toBeVisible();
  await expect(page.locator('main a[href="/deadlines"], main a[href="/budget"]')).toHaveCount(0);
  await page.getByRole("searchbox", { name: "Cerca" }).fill("scadenze");
  await expect(page.locator('main a[href="/deadlines"]')).toBeVisible();
  await page.keyboard.press("ControlOrMeta+k");
  const palette = page.getByRole("dialog", { name: "Palette dei comandi" });
  await palette.getByRole("combobox").fill("scadenze");
  await expect(palette.getByRole("option", { name: /\/deadlines/ }).first()).toBeVisible();
});

test("chi gestisce il portale ne cambia il benvenuto", async ({ page, playwright, baseURL }) => {
  const adm = await apiAs(playwright, baseURL!, "admin");
  const before = await call<{ welcome: string }>(adm.req, "GET", "/api/v1/portal/settings");
  const takeBack = await giveArea(playwright, baseURL!, "lead", "portal");
  try {
    await login(page, "lead");
    await page.goto("/settings/progress");
    const portal = page.getByRole("region", { name: "Portale del richiedente" });
    const text = uniq("Benvenuto");
    await portal.getByRole("textbox", { name: /Testo di benvenuto/ }).fill(text);
    await portal.getByRole("button", { name: "Salva il portale" }).click();
    await expect(portal.getByText("Salvato")).toBeVisible();
    expect((await call<{ welcome: string }>(adm.req, "GET", "/api/v1/portal/settings")).welcome).toBe(text);
  } finally {
    await call(adm.req, "PUT", "/api/v1/portal/settings", { welcome: before.welcome });
    await takeBack();
  }
});

test("una valutazione che si apre dopo un'altra la chiama per nome", async ({ page, playwright, baseURL }) => {
  const { slug, req } = await newOrg(playwright, baseURL!);
  await call(req, "POST", "/api/v1/setup/start", { choice: "regulated", finance: true });
  await login(page, "admin", slug);
  await page.goto("/settings/assessments");
  const after = page.getByTestId("quando-si-apre-regola").filter({ hasText: "si conclude la valutazione" });
  await expect(after.first()).toBeVisible();
  await expect(after.filter({ hasText: /«[a-z]+_[a-z_]+»/ })).toHaveCount(0);
});

test("chi gestisce le valutazioni non trova «Coinvolgi un team» e legge le regole a parole", async ({
  page,
  playwright,
  baseURL,
}) => {
  const takeBack = await giveArea(playwright, baseURL!, "lead", "reviews");
  try {
    await login(page, "lead");
    const refused: string[] = [];
    page.on("response", (r) => {
      if (r.status() === 403 && r.url().includes("/api/v1/")) refused.push(r.url());
    });
    await page.goto("/settings/assessments");
    await expect(page.getByTestId("quando-si-apre").first()).toBeVisible();
    await expect(page.getByText(/Classificazione dei dati è dati personali/).first()).toBeVisible();
    await expect(page.getByRole("link", { name: "Coinvolgi un team" })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Aggiungi una regola" })).toHaveCount(0);
    await expect(page.getByText(/Data classification|Max criticality|Criticality è/)).toHaveCount(0);
    expect(refused).toEqual([]);
    // Aperta per indirizzo, la procedura dice subito chi può usarla.
    await page.goto("/settings/involve");
    await expect(page.getByTestId("coinvolgi-chi-puo")).toBeVisible();
  } finally {
    await takeBack();
  }
});

test("avvisi e voci del portale partono senza una scelta già fatta", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/settings/notices");
  await page.getByTestId("avvisi-nuova").click();
  await expect(page.getByTestId("avvisi-modulo").getByRole("combobox", { name: "Processo" })).toContainText(
    "Scegli il processo",
  );
  await page.goto("/settings/portal");
  await page.getByRole("textbox", { name: "Nome della voce" }).fill(uniq("Voce"));
  await expect(page.getByRole("combobox", { name: "Che cosa crea" })).toContainText("Scegli che cosa crea");
  await expect(page.getByRole("button", { name: "Aggiungi la voce" })).toBeDisabled();
});

test("il report dei progetti non ripete le fasi della richiesta", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/settings/project");
  const report = page.getByTestId("progetto-report-dati");
  await expect(report).toContainText("Mentre il progetto è in corso");
  await expect(report).not.toContainText("Pianificazione");
  await page.goto("/settings/progress");
  await expect(page.getByTestId("report-progetti")).toBeVisible();
  await expect(page.getByTestId("report-fasi-richiesta")).toContainText("Per le richieste");
});

test("al posto di un comitato che non c'è si legge che cosa manca", async ({ page, playwright, baseURL }) => {
  const { slug, req } = await newOrg(playwright, baseURL!);
  const { items } = await call<{ items: { id: string }[] }>(req, "GET", "/api/v1/approval-policies?stage=@budget");
  const p = await call(req, "GET", `/api/v1/approval-policies/${items[0].id}`);
  await login(page, "admin", slug);
  // Il comitato citato dalla regola è stato tolto: la risposta non ne ha più il nome.
  await page.route(`**/api/v1/approval-policies/${items[0].id}`, (route) =>
    route.fulfill({
      json: {
        ...p,
        names: {},
        rules: { ...p.rules, rules: [{ when: {}, steps: [{ approvers: [{ body: "steering" }], mode: "all" }] }] },
      },
    }),
  );
  await page.goto(`/settings/who-approves#chi-approva-${items[0].id}`);
  const rule = page.locator(`#chi-approva-${items[0].id}`);
  await expect(rule).toContainText("Manca lo steering committee");
  await expect(rule.getByTestId("chi-approva-manca")).toContainText("scegli chi approva");
  await expect(rule).not.toContainText("non trovato");
});

test("senza questionari l'azione sulla domanda dice da dove si comincia", async ({ page }) => {
  await login(page, "admin");
  await page.route("**/api/v1/review-config", async (route) => {
    const r = await route.fetch();
    await route.fulfill({ json: { ...(await r.json()), templates: [] } });
  });
  await page.goto("/settings/actions/question");
  const empty = page.getByTestId("domanda-senza-questionari");
  await expect(empty.getByRole("link", { name: "Vai ai questionari" })).toBeVisible();
  await expect(page.getByRole("main").getByRole("radio")).toHaveCount(0);
});
