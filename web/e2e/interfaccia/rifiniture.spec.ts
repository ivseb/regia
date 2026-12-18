// Rifiniture dopo la quarta ondata di correzioni di usabilità: le condizioni dell'approvazione ancora aperte
// nella Sintesi e nella Panoramica, con «Avvia l'esecuzione» che chiede conferma e il perché; l'avviso ai
// partecipanti di una seduta spostata; la richiesta dei «Change recenti» scelta per nome. I ruoli con la
// motivazione sono in ruoli-editor.spec.ts, i blocchi per fase della Prova in ondata3-prova.spec.ts.
import { test, expect, type APIRequestContext } from "@playwright/test";
import { apiAs, advance, call, login, newRequest, scegli, uniq } from "../fixtures";
import { budgetApprovato } from "../budget";

type Step = { id: string; can_decide: boolean };
type Detail = { element: { state: string; version: number }; approvals: { status: string; steps: Step[] }[] };

test("condizioni aperte: Sintesi e Panoramica le mostrano, «Avvia l'esecuzione» chiede conferma e il perché", async ({
  page,
  playwright,
  baseURL,
}) => {
  const title = uniq("Archivio dei contratti");
  const rq = await apiAs(playwright, baseURL!, "richiedente");
  const { id, key } = await newRequest(rq.req, title);
  await rq.req.dispose();
  const dm = await apiAs(playwright, baseURL!, "dm");
  await advance(dm.req, id, "Triage", "Valutazione");
  await call(dm.req, "PATCH", `/api/v1/demand/requests/${id}`, {
    estimate_low_cents: 2_000_000,
    estimate_high_cents: 3_000_000,
  });
  await advance(dm.req, id, "Prioritizzazione");
  await budgetApprovato(playwright, baseURL!, key);
  const el = await call<Detail>(dm.req, "GET", `/api/v1/elements/${id}`);
  await call(dm.req, "PATCH", `/api/v1/elements/${id}`, {
    version: el.element.version,
    fields: { piano_rilascio: "https://intranet.example.com/rilasci/piano" },
  }); // «Data go-live richiesta» è confluita nella data desiderata (G16)
  await advance(dm.req, id, "Approvazione");

  // Chi decide per primo approva con una condizione; gli altri approvano.
  const deciders: APIRequestContext[] = [];
  for (const who of ["sponsor", "pmo", "admin"]) deciders.push((await apiAs(playwright, baseURL!, who)).req);
  let conditions = true;
  for (let round = 0; round < 4; round++) {
    for (const u of deciders) {
      const d = await call<Detail>(u, "GET", `/api/v1/elements/${id}`);
      for (const s of d.approvals[0]?.steps ?? []) {
        if (!s.can_decide) continue;
        const body = conditions
          ? {
              decision: "approved_with_conditions",
              condition_items: [{ text: "Parere del DPO sul trattamento dei dati" }],
            }
          : { decision: "approved" };
        conditions = false;
        await call(u, "POST", `/api/v1/approvals/steps/${s.id}/decision`, body);
      }
    }
  }
  const after = await call<Detail>(dm.req, "GET", `/api/v1/elements/${id}`);
  expect(after.approvals[0].status).toBe("approved_with_conditions");

  // Sintesi della richiesta: la condizione aperta e il rimando alle approvazioni.
  await login(page, "dm");
  await page.goto(`/e/${key}`);
  const box = page.getByTestId("condizioni-aperte");
  await expect(box).toContainText("Condizioni dell'approvazione da soddisfare");
  await expect(box).toContainText("Parere del DPO sul trattamento dei dati");
  await expect(box.getByRole("link", { name: "Apri le approvazioni" })).toBeVisible();

  // Il progetto della richiesta (nato da solo, o creato con «Crea il progetto»).
  const admin = deciders[2];
  let projects = await call<{ items: { key: string; title: string }[] }>(admin, "GET", "/api/v1/projects");
  let project = projects.items.find((p) => p.title === title);
  if (!project) {
    await call(admin, "POST", `/api/v1/demand/requests/${key}/project`, {});
    projects = await call<{ items: { key: string; title: string }[] }>(admin, "GET", "/api/v1/projects");
    project = projects.items.find((p) => p.title === title)!;
  }

  // Panoramica del progetto: la condizione con la richiesta da aprire.
  await page.context().clearCookies();
  await login(page, "admin");
  await page.goto(`/e/${project.key}`);
  const pbox = page.getByTestId("condizioni-aperte");
  await expect(pbox).toContainText("Parere del DPO sul trattamento dei dati");
  await expect(pbox.getByRole("link", { name: key })).toBeVisible();

  // «Avvia l'esecuzione»: conferma con la condizione che manca, e il perché obbligatorio.
  await page.getByRole("button", { name: "Avvia l'esecuzione" }).first().click();
  const conferma = page.getByTestId("conferma-passaggio");
  await expect(conferma).toContainText("Una condizione dell'approvazione non è ancora soddisfatta");
  await expect(conferma).toContainText("Parere del DPO sul trattamento dei dati");
  const go = conferma.getByRole("button", { name: "Conferma «Avvia l'esecuzione»" });
  await expect(go).toBeDisabled();
  await conferma
    .getByLabel("Motivazione per «Avvia l'esecuzione»")
    .fill("Il DPO ha dato parere a voce, arriva per iscritto");
  await go.click();
  await expect(conferma).toHaveCount(0);
  await expect
    .poll(async () => (await call<Detail>(admin, "GET", `/api/v1/elements/${project!.key}`)).element.state)
    .toBe("In esecuzione");

  for (const u of deciders) await u.dispose();
  await dm.req.dispose();
});

test("seduta spostata: i partecipanti ricevono l'avviso e lo aprono", async ({ page, playwright, baseURL }) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const me = await call(admin.req, "GET", "/api/v1/me");
  const meId = me.active_tenant.member_id as string;
  const sponsor = await apiAs(playwright, baseURL!, "sponsor");
  const spId = (await call(sponsor.req, "GET", "/api/v1/me")).active_tenant.member_id as string;
  await sponsor.req.dispose();
  const body = await call<{ id: string }>(admin.req, "POST", "/api/v1/governance/bodies", {
    name: uniq("Tavolo degli avvisi"),
    kind: "steering",
    chair_id: meId,
    members: [{ member_id: meId }, { member_id: spId }],
  });
  const titolo = uniq("Seduta da spostare");
  const meeting = await call<{ id: string }>(admin.req, "POST", "/api/v1/governance/meetings", {
    body_id: body.id,
    title: titolo,
    scheduled_at: "2027-04-06T15:00:00+02:00",
    location: "Sala A",
    propose: false,
  });
  await call(admin.req, "PATCH", `/api/v1/governance/meetings/${meeting.id}`, {
    title: titolo,
    scheduled_at: "2027-04-13T10:30:00+02:00",
    location: "Sala A",
  });
  await admin.req.dispose();

  await login(page, "sponsor");
  await page.goto("/notifiche");
  const avviso = page.getByRole("link").filter({ hasText: titolo });
  await expect(avviso).toContainText(`Admin Demo ha spostato la seduta ${titolo}`);
  await expect(avviso).toContainText("alle 10:30");
  await avviso.click();
  await expect(page).toHaveURL(new RegExp(`/governance/sedute/${meeting.id}`));
  await expect(page.getByRole("heading", { name: titolo })).toBeVisible();
});

test("change recenti: la richiesta si sceglie per nome, non per chiave", async ({ page, playwright, baseURL }) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const title = uniq("Richiesta dei change recenti");
  const r = await newRequest(admin.req, title);
  const tok = (
    await call<{ token: string }>(admin.req, "POST", "/api/v1/me/tokens", {
      name: uniq("CI"),
      scopes: ["devsecops.write"],
    })
  ).token;
  const number = `CHG${Date.now()}`;
  const push = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${tok}` } });
  const res = await push.post("/api/v1/devsecops/releases", {
    data: {
      format: "regia.devsecops/v1",
      service: { name: `svc-${Date.now()}` },
      environment: "collaudo",
      version: "1.0.0",
      at: new Date().toISOString(),
      change_number: number,
    },
  });
  expect(res.status()).toBe(202);
  await push.dispose();

  await login(page, "admin");
  await page.goto("/configurazione/devsecops");
  await expect(page.getByRole("heading", { name: "Change recenti" })).toBeVisible();
  const row = page.locator("li").filter({ has: page.locator(`input[value="${number}"]`) });
  await expect(row).toHaveCount(1);
  await expect(row.getByRole("textbox", { name: "Richiesta" })).toHaveCount(0); // niente più campo a chiave
  await scegli(row.getByRole("combobox", { name: "Richiesta" }), new RegExp(r.key), { cerca: title });
  await row.getByRole("button", { name: "Salva" }).click();
  await expect(row.getByRole("link", { name: r.key })).toBeVisible();
  const cert = await call<{ change: { request: { key: string } | null } }>(
    admin.req,
    "GET",
    `/api/v1/devsecops/changes/${number}/certification`,
  );
  expect(cert.change.request?.key).toBe(r.key);
  await admin.req.dispose();
});
