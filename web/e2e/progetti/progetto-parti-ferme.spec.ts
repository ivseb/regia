// La pagina del progetto dice perché le parti sono ferme: a progetto in esecuzione, con un cancello di fase non
// approvato, la testata dice quante parti aspettano, per quale fase, e porta al piano dove il cancello si chiede.
import { test, expect } from "@playwright/test";
import { advance, apiAs, call, expectNoHorizontalScroll, login, memberId, uniq } from "../fixtures";

type Phase = { id: string; name: string };
type Item = { id: string; key: string };

test("parti ferme al cancello: quante, per quale fase, e il passo che le sblocca", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const p = await call<{ id: string; key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Parti ferme"),
    template: "waterfall",
  });
  const phases = (await call<{ phases: Phase[] }>(req, "GET", `/api/v1/projects/${p.key}/plan`)).phases;
  await call(req, "PATCH", `/api/v1/plan-phases/${phases[0].id}`, { gate_enabled: true });
  const teamName = uniq("Area collaudo");
  await call(req, "POST", "/api/v1/teams", { name: teamName });
  const team = (await call<{ items: { id: string; name: string }[] }>(req, "GET", "/api/v1/work/teams")).items.find(
    (x) => x.name === teamName,
  )!;
  const wp = (title: string, extra: object = {}) =>
    call<Item>(req, "POST", `/api/v1/projects/${p.key}/items`, {
      kind: "work_package",
      title,
      delivery_mode: "waterfall",
      phase_id: phases[1].id,
      ...extra,
    });
  await wp("Realizzazione");
  const parte = await wp("Collaudo", { team_id: team.id });
  await advance(req, parte.id, "Proposto", "Accettato");

  // In pianificazione a fermare le parti è l'avvio del progetto: la testata non parla del cancello.
  await login(page, "admin");
  await page.goto(`/e/${p.key}`);
  await expect(page.getByTestId("fase-progetto")).toContainText("cancello da chiedere");
  await expect(page.getByTestId("parti-ferme")).toHaveCount(0);

  // In esecuzione: due parti ferme, una già accettata, e il passo che le sblocca.
  await advance(req, p.id, "In esecuzione");
  await page.reload();
  const ferme = page.getByTestId("parti-ferme");
  await expect(ferme).toContainText("2 parti aspettano il via");
  await expect(ferme).toContainText(`«${phases[0].name}»`);
  await expect(ferme).toContainText("Approvazione da chiedere");
  await expect(page.getByTestId("lavoro-aree").getByRole("listitem")).toHaveCount(2);
  await expect(
    page.getByTestId("lavoro-aree").getByRole("link", { name: "Apri la parte " + parte.key }),
  ).toHaveAttribute("href", "/e/" + parte.key);
  await expect(ferme).toContainText("Una è già stata accettata dalla sua area.");
  await ferme.getByRole("button", { name: "Chiedi l’approvazione" }).click();
  await expect(page).toHaveURL(/scheda=piano/);
  await expect(
    page.getByRole("listitem", { name: phases[0].name, exact: true }).locator("[data-rimedio^=project_gate]").first(),
  ).toBeFocused();
  // Nel piano l'avviso resta, senza il pulsante che porta dove si è già.
  await expect(ferme).toBeVisible();
  await expect(ferme.getByRole("button")).toHaveCount(0);
  await expect(page.getByText("cancello: da chiedere").first()).toBeVisible();

  // Chiesto il cancello: le parti aspettano la decisione e il pulsante apre il piano.
  await call(req, "PUT", `/api/v1/elements/${p.key}/stakeholders/sponsor`, {
    reason: "prova",
    member_id: await memberId(req, "Marta Ferri"),
  });
  await call(req, "POST", `/api/v1/plan-phases/${phases[0].id}/gate`);
  await page.goto(`/e/${p.key}?scheda=wp`);
  // Non c'è più niente da fare: resta una riga discreta, senza il titolo in evidenza.
  await expect(ferme).toContainText("2 parti aspettano il cancello della fase");
  await expect(ferme).toContainText("già in approvazione");
  await expect(ferme).toHaveAttribute("data-quiet", "true");
  await expect(ferme.getByRole("button", { name: "Apri il piano" })).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("parti-ferme-1400.png") });

  await page.setViewportSize({ width: 375, height: 800 });
  await page.reload();
  await expect(ferme).toBeVisible();
  await expectNoHorizontalScroll(page);
  await page.screenshot({ path: test.info().outputPath("parti-ferme-375.png") });
  await req.dispose();
});
