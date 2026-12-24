// Segreti, configurazioni e immagini di base stanno nelle stesse pagine delle librerie: in «Vulnerabilità» una riga per
// lavoro con che cosa fare, nell'elenco il filtro per tipo e il dettaglio adatto. Un segreto che funziona ancora non si
// può accettare come rischio.
import { test, expect } from "@playwright/test";
import { apiAs, call, expectNoHorizontalScroll, login, uniq } from "../fixtures";

test("segreti, configurazioni e immagini di base si leggono e si gestiscono come le librerie", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Date.now().toString(36).toUpperCase().slice(-5) + Math.floor(Math.random() * 100);
  const code = `FK${tag}`;
  const svc = `tipi-${tag.toLowerCase()}`;
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await call(req, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n${code};${uniq("Tipi di problema")};alta;no;personali;Team ${code};\n`,
  });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${code}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const push = (path: string, body: object) =>
    call(ci, "POST", `/api/v1/devsecops/${path}`, {
      format: "regia.devsecops/v1",
      service: { name: svc, repository: `shop/${svc}`, application: code },
      version: "1.0.0",
      ...body,
    });
  const ago = (days: number) => new Date(Date.now() - days * 86_400_000).toISOString();
  await push("releases", { environment: "prod", at: ago(3) });
  await push("findings", {
    category: "secret",
    scanner: "2ms",
    scanned_at: ago(1),
    findings: [
      {
        rule: "cloud-key",
        severity: "critical",
        file: "src/maps.ts",
        line: 4,
        summary: `Chiave cloud ${tag}`,
        validity: "valid",
      },
      {
        rule: "generic-key",
        severity: "critical",
        file: "tests/login.test.ts",
        line: 9,
        summary: "Chiave generica",
        validity: "unknown",
      },
      {
        rule: "generic-key",
        severity: "critical",
        file: "tests/users.test.ts",
        line: 2,
        summary: "Chiave generica",
        validity: "unknown",
      },
    ],
  });
  await push("findings", {
    category: "config",
    scanner: "kics",
    scanned_at: ago(1),
    findings: ["Dockerfile", "Dockerfile.dev"].map((file) => ({
      rule: "Missing User Instruction",
      severity: "high",
      file,
      line: 1,
      summary: `Il contenitore gira come amministratore ${tag}`,
      expected: "Una riga USER con un utente senza privilegi",
      actual: "Nessuna riga USER",
      platform: "Dockerfile",
    })),
  });
  await push("vuln-reports", {
    scanner: "grype",
    scanned_at: ago(1),
    vulnerabilities: [],
    base_images: [
      {
        image: "node:24-alpine",
        file: "Dockerfile",
        vulnerabilities: [
          { id: "CVE-2026-70001", severity: "high", package: "tarlib", version: "7.5.1", fixed_in: "7.5.9" },
          { id: "CVE-2026-70003", severity: "high", package: "musl", version: "1.2.5" },
        ],
      },
    ],
  });
  await ci.dispose();

  const apps = await call<{ items: { code: string; key: string }[] }>(req, "GET", "/api/v1/architecture/applications");
  const app = apps.items.find((x) => x.code === code)!.key;

  await login(page, "admin");
  await page.goto(`/devsecops/vulnerabilities?app=${app}`);
  const work = (text: string | RegExp) =>
    page.getByTestId("intervento").filter({ hasText: svc }).filter({ hasText: text });
  const live = work(`Chiave cloud ${tag}`);
  await expect(live).toContainText("Funziona ancora");
  await expect(live).toContainText("Revocalo da chi l'ha rilasciato");
  await expect(work("2 segreti in file di prova")).toContainText("Falso positivo");
  const config = work(`Il contenitore gira come amministratore ${tag}`);
  await expect(config).toHaveCount(1);
  await expect(config).toContainText("In 2 punti");
  await config.getByText("Dove", { exact: true }).click();
  await expect(config).toContainText("Una riga USER con un utente senza privilegi");
  const image = work("Aggiornare l'immagine di base node:24-alpine");
  await expect(image).toContainText("Usata in Dockerfile");
  await expect(image).toContainText("Una versione più nuova ne corregge uno");

  await page.goto(`/devsecops/vulnerabilities?view=list&category=secret&q=${svc}`);
  const rows = page.locator("li").filter({ hasText: svc });
  await expect(rows).toHaveCount(3);
  const row = rows.filter({ hasText: "src/maps.ts:4" });
  await row.getByRole("button", { name: /cloud-key/ }).click();
  await expect(row.getByTestId("rilievo-tipo")).toContainText("Funziona ancora");
  // Le regole di partenza non ammettono un'eccezione su un segreto che funziona: non si offre di chiederla.
  await expect(row.getByText("non si può accettare come rischio")).toBeVisible();
  await expect(row.getByRole("button", { name: "Crea elemento di lavoro" })).toBeVisible();
  await expect(row.getByRole("button", { name: "Chiedi eccezione" })).toHaveCount(0);
  const maybe = rows.filter({ hasText: "tests/users.test.ts:2" });
  await maybe.getByRole("button", { name: /generic-key/ }).click();
  await expect(maybe.getByRole("button", { name: "Chiedi eccezione" })).toBeVisible();

  await page.setViewportSize({ width: 375, height: 812 });
  await page.goto(`/devsecops/vulnerabilities?app=${app}&category=config`);
  await expect(work(`Il contenitore gira come amministratore ${tag}`)).toBeVisible();
  await expectNoHorizontalScroll(page);
  await req.dispose();
});
