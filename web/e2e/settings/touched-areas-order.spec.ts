// L'ordine di priorità delle aree toccate: le aree fanno da deliverable della richiesta. Chi le può modificare le
// sposta su o giù con due pulsanti (anche da tastiera) e il salvataggio è immediato; chi legge vede solo il posto.
// Le parti del progetto nascono in quell'ordine e portano la priorità dell'area da cui nascono.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, expectNoHorizontalScroll, login, newRequest, uniq } from "../fixtures";
import { budgetApprovato } from "../budget";

test("aree toccate: l'ordine di priorità si dà con i pulsanti, chi legge vede il posto, le parti del progetto lo portano", async ({
  page,
  playwright,
  baseURL,
}, testInfo) => {
  test.setTimeout(150_000);
  const ric = await apiAs(playwright, baseURL!, "richiedente");
  const { id, key } = await newRequest(ric.req, uniq("Ordine delle aree"));
  await ric.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  await advance(dm.req, id, "Prioritizzazione");
  // Il codice esatto: altre prove creano applicazioni il cui codice comincia allo stesso modo («PAY…»).
  const app = async (code: string) =>
    (
      await call<{ items: { id: string; code: string }[] }>(
        dm.req,
        "GET",
        `/api/v1/architecture/applications?q=${code}`,
      )
    ).items.find((a) => a.code === code)!.id;
  for (const code of ["IAM", "API-CLI", "PAY"]) {
    await call(dm.req, "POST", `/api/v1/demand/requests/${id}/impacts`, {
      application_id: await app(code),
      change_kind: "change",
      estimate_effort_days: 4,
    });
  }
  const IAM = "IAM / SSO",
    API = "Backend API clienti",
    PAY = "Modulo pagamenti";

  // --- Senza ordine: nessun numero, una riga lo dice a chi può darlo ---------------------------------
  await login(page, "dm");
  await page.goto(`/e/${key}?scheda=analisi`);
  const nota = page.getByTestId("aree-senza-ordine");
  await expect(nota).toContainText("L'ordine di priorità non è ancora stato dato");
  await expect(page.getByTestId("area-priorita")).toHaveCount(0);
  const tabella = page.getByRole("table").filter({ has: page.getByRole("columnheader", { name: "Priorità" }) });
  const righe = tabella.locator("tbody tr");
  await expect(righe).toContainText([IAM, API, PAY]);
  const salvato = () => page.waitForResponse((r) => r.url().includes("/impacts/order") && r.ok());
  await page.screenshot({ path: testInfo.outputPath("aree-senza-ordine-1400.png"), fullPage: true });

  // --- Da tastiera: sposta giù la prima; il salvataggio è immediato e il fuoco resta sul pulsante ----
  const giuIam = page.getByRole("button", { name: `Sposta giù: ${IAM}` });
  await giuIam.focus();
  await Promise.all([salvato(), page.keyboard.press("Enter")]);
  await expect(righe).toContainText([API, IAM, PAY]);
  await expect(tabella.getByTestId("area-priorita")).toHaveText(["1", "2", "3"]);
  await expect(nota).toHaveCount(0);
  await expect(giuIam).toBeFocused();
  await expect(page.getByTestId("aree-ordine-annuncio")).toHaveText(`${IAM}: priorità 2 di 3.`);
  // Col puntatore: sposta su l'ultima. In cima «su» è spento, in fondo «giù».
  await Promise.all([salvato(), page.getByRole("button", { name: `Sposta su: ${PAY}` }).click()]);
  await expect(righe).toContainText([API, PAY, IAM]);
  await expect(tabella.getByTestId("area-priorita")).toHaveText(["1", "2", "3"]);
  await expect(page.getByRole("button", { name: `Sposta su: ${API}` })).toBeDisabled();
  await expect(page.getByRole("button", { name: `Sposta giù: ${IAM}` })).toBeDisabled();
  // L'ordine è salvato: riaprendo la scheda è lo stesso.
  await page.reload();
  await expect(righe).toContainText([API, PAY, IAM]);
  await page.screenshot({ path: testInfo.outputPath("aree-ordine-1400.png"), fullPage: true });

  // --- Sul telefono: bersagli da 44 px e nessuno scorrimento orizzontale della pagina ----------------
  await page.setViewportSize({ width: 375, height: 812 });
  await page.reload();
  const su = page.getByRole("button", { name: `Sposta su: ${PAY}` });
  await expect(su).toBeVisible();
  const box = (await su.boundingBox())!;
  expect(box.width).toBeGreaterThanOrEqual(44);
  expect(box.height).toBeGreaterThanOrEqual(44);
  await expectNoHorizontalScroll(page);
  await Promise.all([salvato(), su.click()]);
  await expect(righe).toContainText([PAY, API, IAM]);
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: testInfo.outputPath("aree-ordine-375.png"), fullPage: true });
  await page.setViewportSize({ width: 1400, height: 900 });

  // --- Chi legge soltanto vede il posto di ogni area, senza pulsanti ---------------------------------
  await login(page, "sponsor");
  await page.goto(`/e/${key}?scheda=analisi`);
  await expect(righe).toContainText([PAY, API, IAM]);
  await expect(tabella.getByTestId("area-priorita")).toHaveText(["1", "2", "3"]);
  await expect(page.getByRole("button", { name: /^Sposta (su|giù):/ })).toHaveCount(0);
  await expect(nota).toHaveCount(0);

  // --- Il progetto: le parti nascono in ordine di priorità e la portano ------------------------------
  const el = await call(dm.req, "GET", `/api/v1/elements/${id}`);
  await call(dm.req, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/releases/piano" },
  });
  await budgetApprovato(playwright, baseURL!, key);
  await advance(dm.req, id, "Approvazione");
  await dm.req.dispose();
  const sp = await apiAs(playwright, baseURL!, "sponsor");
  const inbox = await call<{ items: { step_id: string; element_key: string }[] }>(
    sp.req,
    "GET",
    "/api/v1/approvals/inbox",
  );
  const step = inbox.items.find((i) => i.element_key === key)!;
  expect(step, "decisione dello sponsor in attesa").toBeTruthy();
  await call(sp.req, "POST", `/api/v1/approvals/steps/${step.step_id}/decision`, {
    decision: "approved",
    comment: "Approvata dai test.",
  });
  await sp.req.dispose();
  const admin = await apiAs(playwright, baseURL!, "admin");
  let project: { key: string } | null = null;
  await expect
    .poll(
      async () =>
        (project = (
          await call<{ project: { key: string } | null }>(admin.req, "GET", `/api/v1/demand/requests/${key}/project`)
        ).project),
      { message: "il progetto nato dalla richiesta" },
    )
    .toBeTruthy();
  const pk = project!.key;
  const parts = await call<{ parts: { key: string; title: string; priority: number | null }[] }>(
    admin.req,
    "GET",
    `/api/v1/projects/${pk}/parts`,
  );
  await admin.req.dispose();
  expect(parts.parts.map((p) => `${p.title}=${p.priority}`)).toEqual([`${PAY}=1`, `${API}=2`, `${IAM}=3`]);

  await login(page, "admin");
  await page.goto(`/e/${pk}?scheda=wp`);
  const quadro = page.getByTestId("parti-conti");
  const conti = quadro.getByRole("table");
  await expect(conti.getByRole("columnheader", { name: "Priorità" })).toBeVisible();
  await expect(conti.getByTestId("parte-priorita")).toHaveText(["1", "2", "3"]);
  await expect(conti.locator("tbody tr").first()).toContainText(PAY);
  await page.screenshot({ path: testInfo.outputPath("parti-priorita-1400.png"), fullPage: true });
  // Nella scheda dei dati della parte: «Priorità per il business».
  const prima = parts.parts[0];
  await page.goto(`/e/${prima.key}?scheda=dettagli`);
  await expect(page.getByText("Priorità per il business")).toBeVisible();
  await expect(page.getByTestId("voce-priorita")).toHaveText("1");
  await page.setViewportSize({ width: 375, height: 812 });
  await expectNoHorizontalScroll(page);
  await page.goto(`/e/${pk}?scheda=wp`);
  await expect(quadro.getByRole("list").getByTestId("parte-priorita").first()).toHaveText("Priorità 1");
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: testInfo.outputPath("parti-priorita-375.png"), fullPage: true });
});
