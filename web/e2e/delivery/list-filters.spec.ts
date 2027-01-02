// Piano dei test, cicli, scheda del ciclo e programma dei rilasci: gli elenchi lunghi si sfogliano, i filtri restano
// nell'indirizzo e un elenco vuoto dice se è il filtro. Le risposte del server sono sintetiche.
import { expect, test, type Page } from "@playwright/test";
import type { CaseBrief, CycleItem, CycleView, MyItem, Plan } from "../../src/api/testingApi";
import { login, scegli } from "../fixtures";

const json = (page: Page, url: RegExp, body: unknown) => page.route(url, (r) => r.fulfill({ json: body }));
const counts = { planned: 1, passed: 1, failed: 0, blocked: 0, not_completed: 0, no_run: 0, na: 0 };

test("Piano dei test: si arriva a tutti i casi, e il tipo resta nell'indirizzo", async ({ page }) => {
  await login(page, "admin");
  const space = { id: "s1", key: "PRV", name: "Prova", cases: 120, write: false };
  await json(page, /\/api\/v1\/testing\/spaces$/, { items: [space] });
  await page.route(/\/api\/v1\/testing\/plan\?/, (route) => {
    const p = new URL(route.request().url()).searchParams;
    const offset = Number(p.get("offset") ?? 0);
    const total = p.get("kind") === "automated" ? 0 : 120;
    const items = Array.from(
      { length: Math.max(0, Math.min(Number(p.get("limit") ?? 50), total - offset)) },
      (_, i): CaseBrief => ({
        id: `c${offset + i + 1}`,
        key: `PRV-${offset + i + 1}`,
        title: `Caso ${offset + i + 1}`,
        state: "Pronto",
        state_category: "done",
        kind: "manual",
        folder_id: null,
        steps: 1,
        application: null,
        covers: 0,
        last_outcome: null,
        last_run_at: null,
      }),
    );
    const body: Plan = { space, folders: [], items, total, can: { write: false, execute: false, admin: false } };
    return route.fulfill({ json: body });
  });
  await page.goto("/test");
  const cases = page.getByRole("region", { name: "Casi di test" });
  await expect(cases.getByRole("link", { name: "PRV-1", exact: true })).toBeVisible();
  const pages = cases.getByTestId("page-controls");
  await pages.getByRole("button", { name: "Avanti" }).click();
  await pages.getByRole("button", { name: "Avanti" }).click();
  await expect(cases.getByRole("link", { name: "PRV-120", exact: true })).toBeVisible();
  await expect(pages).toContainText("101–120 di 120");
  await scegli(cases.getByRole("combobox", { name: "Tipo" }), { value: "automated" });
  await expect(page).toHaveURL(/kind=automated/);
  await expect(cases).toContainText("Nessun caso con questi filtri.");
});

test("Cicli: «Aperti» senza cicli lo dice e porta a tutti; i casi da eseguire si sfogliano", async ({ page }) => {
  await login(page, "admin");
  await page.route(/\/api\/v1\/testing\/cycles(\?|$)/, (route) => route.fulfill({ json: { items: [] } }));
  const mine = Array.from({ length: 45 }, (_, i): MyItem => ({
    id: `i${i + 1}`,
    case_id: `c${i + 1}`,
    case_key: `PRV-${i + 1}`,
    case_title: `Caso ${i + 1}`,
    kind: "manual",
    steps: 1,
    status: "no_run",
    assignee_id: null,
    assignee: "",
    last_run_at: null,
    open_run_id: null,
    last_run_id: null,
    defects: 0,
    folder_path: "",
    cycle: { id: "k1", name: "Ciclo", application: "", version: "1.0", environment: "", change_number: "" },
  }));
  await json(page, /\/api\/v1\/testing\/mine$/, { items: mine });
  await page.goto("/test/cycles");
  const todo = page.getByRole("region", { name: "Da eseguire" });
  await todo.getByRole("button", { name: "Avanti" }).click();
  await expect(todo).toContainText("PRV-40");
  await expect(page.getByText("Nessun ciclo aperto.")).toBeVisible();
  await page.getByRole("button", { name: "Guarda anche quelli chiusi e importati" }).click();
  await expect(page).toHaveURL(/status=all/);
  await page.goto("/test/cycles?q=zzz");
  await expect(page.getByText("Nessun ciclo con questi filtri.")).toBeVisible();
});

test("Scheda del ciclo: un esito senza casi lo dice", async ({ page }) => {
  await login(page, "admin");
  const item: CycleItem = {
    id: "i1",
    case_id: null,
    case_key: "PRV-1",
    case_title: "Caso 1",
    kind: "manual",
    steps: 1,
    status: "passed",
    assignee_id: null,
    assignee: "",
    last_run_at: null,
    open_run_id: null,
    last_run_id: null,
    defects: 0,
    folder_path: "",
  };
  const cycle: CycleView = {
    id: "k1",
    name: "Ciclo di prova",
    origin: "import",
    status: "closed",
    application: null,
    version: "1.0",
    environment: "",
    change_number: "",
    starts_on: null,
    ends_on: null,
    counts,
    mine: 0,
    kind: null,
    project: null,
    acceptance_status: "none",
    description: "",
    items: [item],
    defects: [],
    can: { edit: false, execute: false },
  };
  await json(page, /\/api\/v1\/testing\/cycles\/k1$/, cycle);
  await page.goto("/test/cycles/k1");
  await expect(page.getByText("Caso 1")).toBeVisible();
  await scegli(page.getByRole("combobox", { name: "Mostra", exact: true }), { value: "blocked" });
  await expect(page.getByText("Nessun caso con questo esito.")).toBeVisible();
});

test("Programma dei rilasci: un testo che non trova niente non dice che non c'è niente in programma", async ({
  page,
}) => {
  await login(page, "admin", "esempio");
  await page.goto("/releases?view=planning");
  await expect(page.getByRole("searchbox", { name: "Cerca versione, nome o applicazione" })).toBeVisible();
  const planned = await page.locator("article").count();
  test.skip(planned === 0, "nessun rilascio in programma nei dati di prova");
  await page.getByRole("searchbox", { name: "Cerca versione, nome o applicazione" }).fill("zzz-niente");
  await expect(page.getByText("Nessun rilascio in programma con questo testo.")).toBeVisible();
});
