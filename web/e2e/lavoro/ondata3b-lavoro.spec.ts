// Terza ondata di correzioni di usabilità, 3B (lavoro, tempo e sicurezza): la settimana approvata si
// corregge chiedendolo a chi l'ha approvata, il referente del team gestisce gli sprint anche in sola
// lettura e riapre quelli chiusi, una vulnerabilità chiusa si riapre con il motivo, i team si creano
// in un posto solo e la scheda di Architettura rimanda lì.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, memberId, uniq } from "../fixtures";

// Ogni spec che invia settimane della stessa persona ha la sua fascia di 300 settimane (questa: 630-929 fa),
// così due spec in parallelo non prendono la stessa settimana.
/** Lunedì di una settimana passata scelta a caso (i test girano in parallelo sullo stesso server). */
function pastWeek() {
  const d = new Date();
  d.setDate(d.getDate() - ((d.getDay() + 6) % 7) - 7 * (630 + Math.floor(Math.random() * 300)));
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

function isoDay(offset: number) {
  const d = new Date();
  d.setDate(d.getDate() + offset);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

test("ore approvate: la persona chiede la correzione e chi ha approvato riapre la settimana", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  await call(admin.req, "PUT", "/api/v1/work/time/settings", { require_approval: true, approver_mode: "admin" });
  const team = uniq("Team correzione");
  await call(admin.req, "POST", "/api/v1/teams", { name: team });
  const spaces = await call(admin.req, "GET", "/api/v1/work/spaces");
  const space = spaces.items.find((s: { team: string }) => s.team === team).key as string;
  const item = await call(admin.req, "POST", `/api/v1/work/spaces/${space}/items`, {
    type: "story",
    title: "Lavoro da correggere",
  });
  const dev = await apiAs(playwright, baseURL!, "dev");
  const member = dev.me.active_tenant!.member_id;
  const week = pastWeek();
  await call(dev.req, "POST", `/api/v1/work/elements/${item.key}/time`, { duration: "2h", date: week });
  await call(dev.req, "POST", "/api/v1/work/timesheet/submit", { week });
  await call(admin.req, "POST", "/api/v1/work/timesheet/decide", { member, week, approve: true });

  // La persona: la settimana è chiusa, ma dice come correggerla.
  const motivo = uniq("Il martedì erano 4 ore");
  await login(page, "dev");
  await page.goto(`/tempo?settimana=${week}`);
  await expect(page.getByText(/la richiesta arriva a chi l'ha approvata/)).toBeVisible();
  await page.getByRole("button", { name: "Chiedi una correzione" }).click();
  const dialogo = page.getByRole("dialog");
  await dialogo.getByLabel("Cosa va corretto").fill(motivo);
  await dialogo.getByRole("button", { name: "Invia la richiesta" }).click();
  await expect(page.getByText(/Hai chiesto una correzione (il |l')/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Chiedi una correzione" })).toHaveCount(0);

  // Chi ha approvato la trova tra le settimane da decidere e la riapre.
  await page.context().clearCookies();
  await login(page, "admin");
  await page.goto("/tempo");
  const riga = page.getByRole("listitem").filter({ hasText: motivo });
  await expect(riga).toBeVisible();
  await expect(riga.getByRole("button", { name: "Lascia chiusa" })).toBeVisible();
  await riga.getByRole("button", { name: "Riapri la settimana" }).click();
  const riapri = page.getByRole("dialog");
  await riapri.getByLabel(/^Motivo/).fill("Va corretta");
  await riapri.getByRole("button", { name: "Riapri la settimana" }).click();
  await expect(riga).toHaveCount(0);
  const dopo = await call(dev.req, "GET", `/api/v1/work/timesheet?week=${week}`);
  expect(dopo.status).toBe("draft");
  const avvisi = await call(dev.req, "GET", "/api/v1/notifications");
  expect(
    avvisi.items.some(
      (n: { kind: string; payload: { event?: string; week?: string } }) =>
        n.kind === "timesheet" && n.payload.event === "reopened" && n.payload.week === week,
    ),
  ).toBe(true);
  await admin.req.dispose();
  await dev.req.dispose();
});

test("il referente del team in sola lettura gestisce gli sprint e riapre quello chiuso", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  const paolo = await memberId(admin.req, "Paolo Riva");
  const team = uniq("Team del referente");
  await call(admin.req, "POST", "/api/v1/teams", { name: team, lead_id: paolo });
  const spaces = await call(admin.req, "GET", "/api/v1/work/spaces");
  const space = spaces.items.find((s: { team: string }) => s.team === team).key as string;
  const lead = await apiAs(playwright, baseURL!, "lead");
  const sprint = await call(lead.req, "POST", `/api/v1/work/spaces/${space}/sprints`, {
    title: "Sprint uno",
    start: isoDay(-14),
    end: isoDay(-1),
  });
  await call(lead.req, "POST", `/api/v1/work/sprints/${sprint.key}/start`);
  await call(lead.req, "POST", `/api/v1/work/sprints/${sprint.key}/close`, { move_to: "backlog" });

  await login(page, "lead");
  await page.goto(`/delivery/backlog?spazio=${space}`);
  await expect(page.getByRole("heading", { name: "Backlog e sprint" })).toBeVisible();
  // Dalla quinta ondata il referente riempie anche lo sprint: niente riquadro di sola lettura,
  // può creare le card del suo spazio.
  await expect(page.getByRole("note").filter({ hasText: "Card in sola lettura" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Nuovo elemento" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Nuovo sprint" })).toBeVisible();

  const chiusi = page.getByRole("region", { name: "Sprint chiusi di recente" });
  await chiusi.getByRole("button", { name: "Riapri" }).click();
  const dialogo = page.getByRole("dialog");
  await dialogo.getByLabel("Perché lo riapri").fill("Manca la demo al cliente");
  await dialogo.getByRole("button", { name: "Riapri" }).click();
  await expect(page.getByRole("region", { name: "Sprint uno" })).toContainText("Attivo");
  await expect(page.getByRole("button", { name: "Chiudi lo sprint" })).toBeVisible();
  // Riaperto per errore: si annulla con il motivo e sparisce dagli sprint aperti.
  await page.getByRole("region", { name: "Sprint uno" }).getByRole("button", { name: "Annulla lo sprint" }).click();
  const annulla = page.getByRole("dialog");
  await expect(annulla.getByLabel("Perché lo annulli")).toBeFocused();
  await annulla.getByLabel("Perché lo annulli").fill("Riaperto per errore");
  await annulla.getByRole("button", { name: "Annulla lo sprint" }).click();
  await expect(page.getByRole("region", { name: "Sprint uno" })).toHaveCount(0);
  await admin.req.dispose();
  await lead.req.dispose();
});

test("vulnerabilità: chi fa sicurezza riapre una chiusa con il motivo", async ({ page, playwright, baseURL }) => {
  const sec = await apiAs(playwright, baseURL!, "sicurezza");
  const dash = await call(sec.req, "GET", "/api/v1/devsecops/vuln/dashboard");
  expect(dash.can_act).toBe(true);
  expect(dash.can_secure).toBe(true);
  const list = await call(sec.req, "GET", "/api/v1/devsecops/vuln/items?stage=open&limit=200");
  const scelta =
    list.items.find(
      (i: { severity: string; exception: string | null }) =>
        (i.severity === "low" || i.severity === "medium") && !i.exception,
    ) ?? list.items[0];
  expect(scelta, "una vulnerabilità aperta nella demo").toBeTruthy();
  // Un falso positivo è una decisione che vale in ogni ambiente: sta tra le chiuse anche con «Tutti gli ambienti».
  await call(sec.req, "POST", "/api/v1/devsecops/vuln/bulk", {
    ids: [scelta.id],
    action: "false_positive",
    note: "Prova e2e",
  });

  await login(page, "sicurezza");
  await page.goto("/devsecops/vulnerabilita?vista=elenco");
  await page.getByRole("button", { name: "Chiuse e risolte" }).click();
  await page
    .getByRole("checkbox", { name: new RegExp(scelta.cve) })
    .first()
    .check();
  const barra = page.getByRole("region", { name: "Azioni sulle vulnerabilità selezionate" });
  await expect(barra.getByRole("button", { name: "Prendi in carico" })).toHaveCount(0);
  await barra.getByRole("button", { name: "Riapri…" }).click();
  const dialogo = page.getByRole("dialog");
  await expect(dialogo.getByRole("button", { name: "Riapri", exact: true })).toBeDisabled();
  await dialogo.getByLabel("Perché la riapri").fill("Il componente è tornato raggiungibile");
  await dialogo.getByRole("button", { name: "Riapri", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: /1 cambiata/ })).toBeVisible();
  const det = await call(sec.req, "GET", `/api/v1/devsecops/vuln/items/${scelta.id}`);
  expect(det.stage).toBe("open");
  await sec.req.dispose();
});

test("i team si creano in Timesheet → Team; Architettura mostra e rimanda lì", async ({ page }) => {
  await login(page, "admin");
  await page.goto("/architettura?tab=team");
  await expect(page.getByRole("button", { name: "Aggiungi" })).toHaveCount(0);
  await page.getByRole("link", { name: "Gestisci i team" }).click();
  await expect(page).toHaveURL(/\/tempo\/team/);
  const nome = uniq("Team unico");
  const form = page.getByRole("form", { name: "Nuovo team" });
  await form.getByLabel("Nuovo team").fill(nome);
  await form.getByRole("button", { name: "Crea il team" }).click();
  await expect(page.getByRole("region", { name: nome })).toBeVisible();
});
