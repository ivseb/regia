// Vulnerabilità, rilievi di usabilità L34, L36, L39 (pages/devsecops/Interventi.tsx, pages/vulnerabilita/PerCVE.tsx):
// «Da fare» dice la gravità di ogni riga; una CVE chiusa da sola dice con quale versione si è chiusa e non chiede
// un triage; il titolo della pagina della CVE è il suo codice.
import { test, expect } from "@playwright/test";
import { apiAs, call, login, uniq } from "../fixtures";

test("vulnerabilità: gravità nel «Da fare», CVE chiusa senza triage e con la versione che l'ha chiusa", async ({
  page,
  playwright,
  baseURL,
}) => {
  test.setTimeout(120_000);
  const tag = Date.now().toString(36).toUpperCase().slice(-5) + Math.floor(Math.random() * 100);
  const digits = tag.replace(/\D/g, "").padEnd(5, "5").slice(0, 5);
  const cveAperta = `CVE-2026-7${digits}`;
  const cveChiusa = `CVE-2026-9${digits}`;
  const code = `VC${tag}`;
  const name = uniq("Anagrafe web");
  const svc = `anagrafe-${tag.toLowerCase()}`;

  const { req } = await apiAs(playwright, baseURL!, "admin");
  await call(req, "POST", "/api/v1/architecture/applications/import", {
    csv: `codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n${code};${name};alta;no;personali;Team ${code};\n`,
  });
  const { token } = await call<{ token: string }>(req, "POST", "/api/v1/me/tokens", {
    name: `CI ${code}`,
    scopes: ["devsecops.write"],
  });
  const ci = await playwright.request.newContext({ baseURL, extraHTTPHeaders: { Authorization: `Bearer ${token}` } });
  const service = { name: svc, repository: `shop/${svc}`, application: code };
  const a = (giorni: number) => new Date(Date.now() - giorni * 86_400_000).toISOString();
  await call(ci, "POST", "/api/v1/devsecops/releases", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    environment: "prod",
    at: a(5),
  });
  const trovata = (id: string, severity: string) => ({
    vulnerability: { id, severity, fix: { versions: ["9.9.9"], state: "fixed" } },
    artifact: { name: `lib-${id.slice(-3)}`, version: "1.0.0", type: "npm", purl: `pkg:npm/lib-${id.slice(-3)}@1.0.0` },
  });
  // Prima rilevazione: due CVE, una critica e una alta; poi un nuovo report della stessa versione senza la seconda.
  await call(ci, "POST", "/api/v1/devsecops/vuln-reports", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    scanned_at: a(4),
    report: { matches: [trovata(cveAperta, "Critical"), trovata(cveChiusa, "High")] },
  });
  await call(ci, "POST", "/api/v1/devsecops/vuln-reports", {
    format: "regia.devsecops/v1",
    service,
    version: "1.0.0",
    scanned_at: a(1),
    report: { matches: [trovata(cveAperta, "Critical")] },
  });
  await ci.dispose();
  const apps = await call<{ items: { code: string; key: string }[] }>(req, "GET", "/api/v1/architecture/applications");
  const chiave = apps.items.find((x) => x.code === code)!.key;
  await expect
    .poll(
      async () => {
        const r = await call<{ items: { cve: string; stage: string }[] }>(
          req,
          "GET",
          `/api/v1/devsecops/vuln/items?q=${svc}&stage=all`,
        );
        return r.items.map((i) => `${i.cve}:${i.stage}`).sort();
      },
      { timeout: 20_000 },
    )
    .toEqual([`${cveAperta}:open`, `${cveChiusa}:closed`].sort());
  await req.dispose();

  await login(page, "sicurezza");

  // --- L34: nel «Da fare» ogni riga dice la gravità.
  await page.goto(`/devsecops/vulnerabilita?app=${chiave}`);
  const todo = page.getByTestId("interventi-todo");
  await expect(todo).toBeVisible();
  await expect(todo.getByTestId("gravita-intervento").first()).toContainText("Critica");

  // --- L36: la CVE chiusa non dice «Triage da fare», non offre il modulo e dice con quale versione si è chiusa.
  await page.goto(`/devsecops/vulnerabilita?vista=cve&cve=${cveChiusa}`);
  await page.getByRole("button", { name: /^Tutte/ }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(cveChiusa); // L39: il titolo è il codice
  const riga = page.getByTestId("riga-cve").filter({ hasText: cveChiusa });
  await expect(riga).toContainText("Nessun triage da fare");
  await expect(riga).not.toContainText("Triage da fare");
  const det = riga.getByTestId("dettaglio-cve");
  await expect(det.getByTestId("chiusa-da")).toContainText("Chiusa dalla versione 1.0.0");
  await expect(det.getByTestId("triage-non-serve")).toBeVisible();
  await expect(det.getByRole("region", { name: "Triage: ci riguarda?" })).toHaveCount(0);
  await expect(det.getByTestId("come-si-chiude")).toHaveCount(0);

  // --- La CVE ancora aperta dice come si chiude, anche senza correzioni.
  await page.goto(`/devsecops/vulnerabilita?vista=cve&cve=${cveAperta}`);
  const dettaglio = page.getByTestId("dettaglio-cve");
  await expect(dettaglio.getByTestId("come-si-chiude")).toContainText(
    "Si chiude da sola quando la produzione non ha più la versione",
  );
  await expect(dettaglio.getByTestId("come-si-chiude")).toContainText("Nessuna correzione né richiesta");
  await page.screenshot({ path: "test-results/vuln-cve-aperta.png", fullPage: true });
  await page.setViewportSize({ width: 375, height: 800 });
  await page.screenshot({ path: "test-results/vuln-cve-aperta-375.png", fullPage: true });
});
