// Dal progetto al lavoro del team (verifica di Ivan su PRJ-3, oggi WP-2): la scheda «Work package» spiega il
// percorso, aggiunge un work package e dice il prossimo passo di ognuno; dall'epic si aggiungono le story.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, uniq } from "../fixtures";

type Item = { id: string; key: string; title: string; epics?: { key: string }[] };

test("PM: dalla scheda Work package si aggiunge un work package e si arriva alle story sulla board del team", async ({
  page,
  playwright,
  baseURL,
}) => {
  const { req } = await apiAs(playwright, baseURL!, "admin");
  const teamName = uniq("Team sportello");
  await call(req, "POST", "/api/v1/teams", { name: teamName });
  const teams = await call<{ items: { id: string; name: string; space_key: string | null }[] }>(
    req,
    "GET",
    "/api/v1/work/teams",
  );
  const team = teams.items.find((x) => x.name === teamName)!;
  const p = await call<{ key: string }>(req, "POST", "/api/v1/projects", {
    title: uniq("Sportello"),
    template: "agile",
    no_phases: true,
  });

  await login(page, "admin");
  await page.goto(`/e/${p.key}?scheda=wp`);
  // Il percorso è spiegato e il primo work package si aggiunge da qui.
  await expect(page.getByTestId("wp-come")).toContainText("board del team");
  const form = page.getByRole("form", { name: "Aggiungi un work package" });
  await form.getByLabel("Nome del work package").fill("Prenotazioni online");
  await form.getByRole("button", { name: "Aggiungi" }).click();
  const riga = page.getByRole("row").filter({ hasText: "Prenotazioni online" });
  await expect(riga.getByRole("link", { name: "Scegli il team" })).toBeVisible();

  // Il prossimo passo porta al work package, dove si sceglie il team.
  const plan = await call<{ items: (Item & { kind: string })[] }>(req, "GET", `/api/v1/projects/${p.key}/plan`);
  const wp = plan.items.find((i) => i.kind === "work_package" && i.title === "Prenotazioni online")!;
  await riga.getByRole("link", { name: "Scegli il team" }).click();
  await expect(page).toHaveURL(new RegExp(`/e/${wp.key}`));
  await call(req, "PATCH", `/api/v1/plan-items/${wp.id}`, { team_id: team.id });
  await call(req, "POST", `/api/v1/plan-items/${wp.id}/epic`);
  const epic = (await call<Item>(req, "GET", `/api/v1/plan-items/${wp.key}`)).epics![0];

  // Con l'epic il prossimo passo è il lavoro sulla board, e sull'epic si aggiunge la story.
  await page.goto(`/e/${p.key}?scheda=wp`);
  await riga.getByRole("link", { name: `Lavoro sulla board: ${epic.key}` }).click();
  await expect(page).toHaveURL(new RegExp(`/e/${epic.key}`));
  await page.getByLabel("Aggiungi story").fill("Calendario delle disponibilità");
  await page.getByRole("button", { name: "Aggiungi story", exact: true }).click();
  await expect(page.getByLabel("Aggiungi story")).toHaveValue("");
  const items = await call<{ items: { title: string; parent_id?: string | null; parent?: { key: string } | null }[] }>(
    req,
    "GET",
    `/api/v1/work/spaces/${team.space_key}/backlog`,
  );
  expect(JSON.stringify(items)).toContain("Calendario delle disponibilità");
  await req.dispose();
});
