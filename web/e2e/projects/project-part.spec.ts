// La parte del progetto: il work package come strumento di chi lo segue. Chi coordina divide il progetto in parti e
// assegna a ognuna la sua quota di budget; il referente del team accetta la sua parte, nomina chi la segue, la stima
// e fissa le sue milestone, senza poter toccare il resto del progetto. Il progetto mostra il quadro delle parti.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, expectNoHorizontalScroll, login, scegli, uniq } from "../fixtures";

type Item = { id: string; key: string };

test("la parte del progetto: il referente la accetta, nomina chi la segue, la stima e ne fissa le milestone; chi coordina assegna la quota", async ({
  page,
  playwright,
  baseURL,
}) => {
  // Il percorso attraversa accettazione, nomina, stima, milestone e quota con due persone: in CI dura circa un
  // minuto, cioè quanto il limite comune.
  test.setTimeout(150_000);
  const admin = await apiAs(playwright, baseURL!, "admin");
  const lead = await apiAs(playwright, baseURL!, "lead");
  const teamName = uniq("Area clienti");
  await call(admin.req, "POST", "/api/v1/teams", { name: teamName, lead_id: lead.me.active_tenant!.member_id });
  const teams = await call<{ items: { id: string; name: string }[] }>(admin.req, "GET", "/api/v1/work/teams");
  const team = teams.items.find((x) => x.name === teamName)!;
  const p = await call<{ key: string }>(admin.req, "POST", "/api/v1/projects", {
    title: uniq("Progetto a parti"),
    template: "agile",
    no_phases: true,
  });
  const wp = await call<Item>(admin.req, "POST", `/api/v1/projects/${p.key}/items`, {
    kind: "work_package",
    title: "Area clienti",
    delivery_mode: "waterfall",
    team_id: team.id,
  });

  // Prima dell'accettazione il progetto dice che la parte è da accettare.
  await login(page, "admin");
  await page.goto(`/e/${p.key}?tab=wp`);
  const quadro = page.getByTestId("parti-conti");
  await expect(quadro.getByRole("status")).toContainText("Parti ancora da accettare: 1");
  // E la pagina della parte non mostra ancora numeri a zero.
  await page.goto(`/e/${wp.key}`);
  await expect(page.getByTestId("parte-chi")).toBeVisible();
  await expect(page.getByTestId("parte-numeri")).toHaveCount(0);

  // Chi coordina coinvolge il team; il referente accetta.
  await advance(admin.req, wp.id, "Proposto");
  await advance(lead.req, wp.id, "Accettato");

  // Il referente del team: nomina chi segue la parte, la stima, fissa una milestone. Non elimina la parte.
  await login(page, "lead");
  await page.goto(`/e/${wp.key}`);
  const chi = page.getByTestId("parte-chi");
  await expect(chi).toContainText("Chi segue la parte la pianifica");
  await scegli(chi.getByRole("combobox", { name: /^Nomina: PM d'area/ }), { index: 0 });
  await expect(chi.getByText("Nessuno")).toHaveCount(0);
  // La pagina si apre sul cruscotto: i numeri della parte e i suoi rischi, che chi la segue può collegare.
  await expect(page.getByTestId("parte-numeri")).toContainText("Avanzamento");
  await expect(page.getByTestId("parte-rischi").getByRole("button", { name: "Collega un rischio" })).toBeVisible();
  await expect(page.getByTestId("parte-numeri")).not.toContainText("Rischi aperti");

  await page.goto(`/e/${wp.key}?tab=finance`);
  const conti = page.getByTestId("parte-conti");
  const stima = conti.getByRole("textbox", { name: "Stima di costo" });
  await stima.fill("12000");
  // Il salvataggio parte all'uscita dal campo: si aspetta la risposta prima di cambiare scheda.
  await Promise.all([
    page.waitForResponse((r) => r.url().includes("/plan-items/") && r.request().method() !== "GET" && r.ok()),
    stima.blur(),
  ]);
  await expect(conti.getByText("Non ancora assegnata")).toBeVisible();
  await expect(conti.getByRole("textbox", { name: "Quota di budget" })).toHaveCount(0);
  await expect(page.getByTestId("parte-conti-vuoti")).toBeVisible();

  await page.goto(`/e/${wp.key}?tab=plan`);
  const ms = page.getByTestId("parte-milestone");
  await ms.getByLabel("Nome della milestone").fill("Collaudo dell'area");
  await ms.getByLabel("Data").fill("2027-03-31");
  await ms.getByRole("button", { name: "Aggiungi la milestone" }).click();
  await expect(ms.getByRole("link", { name: /Collaudo dell'area/ })).toBeVisible();
  // La parte nel tempo mostra la milestone; i deliverable della parte li aggiunge chi la segue.
  await expect(page.getByTestId("parte-tempo").getByRole("link", { name: /Collaudo dell'area/ })).toBeVisible();
  await expect(page.getByTestId("parte-deliverable")).toBeVisible();
  await page.goto(`/e/${wp.key}?tab=details`);
  await expect(page.getByTestId("voce-elimina")).toHaveCount(0);
  await expectNoHorizontalScroll(page);
  // In testa a Progetti chi segue la parte la ritrova, con la prossima milestone.
  await page.goto("/projects");
  const mie = page.getByTestId("mie-parti");
  await expect(mie.getByRole("link", { name: /Area clienti/ }).first()).toBeVisible();
  await expect(mie).toContainText("Collaudo dell'area");
  await page.goto(`/e/${wp.key}`);
  await expect(page.getByTestId("parte-numeri")).toContainText("Prossima milestone: Collaudo dell'area");
  // Nel quadro del progetto chi segue la parte ritrova i conti della sua, senza i totali del progetto.
  await page.goto(`/e/${p.key}?tab=wp`);
  const hers = page.getByTestId("parti-conti").getByRole("row", { name: /Area clienti/ });
  await expect(hers).toContainText("12.000");
  await expect(page.getByTestId("parti-conti").getByRole("row", { name: /Totale/ })).toHaveCount(0);

  // Chi coordina assegna la quota sulla parte e la ritrova nel quadro del progetto.
  await login(page, "admin");
  await page.goto(`/e/${wp.key}?tab=finance`);
  const quota = page.getByTestId("parte-conti").getByRole("textbox", { name: "Quota di budget" });
  await expect(page.getByTestId("parte-conti").getByRole("textbox", { name: "Stima di costo" })).toHaveValue("12.000");
  await quota.fill("15000");
  await quota.blur();
  await expect(page.getByTestId("parte-conti").getByText("Resta")).toBeVisible();
  await page.goto(`/e/${p.key}?tab=wp`);
  const riga = page.getByTestId("parti-conti").getByRole("row", { name: /Area clienti/ });
  await expect(riga).toContainText("12.000");
  await expect(riga).toContainText("15.000");
  await expect(riga).toContainText("Sì");
  await expect(page.getByTestId("parti-conti").getByRole("status")).toHaveCount(0);

  await page.setViewportSize({ width: 375, height: 800 });
  await page.reload();
  await expect(page.getByTestId("parti-conti")).toBeVisible();
  await expectNoHorizontalScroll(page);
  await admin.req.dispose();
  await lead.req.dispose();
});
