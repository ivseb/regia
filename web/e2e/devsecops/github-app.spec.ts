// GitHub App con un clic: la procedura manda a GitHub il manifest con i permessi in sola
// lettura (GitHub qui è simulato con page.route: nessuna rete esterna), il ritorno con un
// errore si spiega, un'integrazione con un token propone la App e la App «azioni».
import { test, expect } from "@playwright/test";
import { login } from "../fixtures";

const PAGE = "/configurazione/integrazioni/github";

test.describe("GitHub App con un clic", () => {
  test("la procedura manda il manifest a GitHub", async ({ page }) => {
    let posted = "";
    let target = "";
    await page.route("https://github.com/**", async (route) => {
      target = route.request().url();
      posted = route.request().postData() ?? "";
      await route.fulfill({ status: 200, contentType: "text/html", body: "<p>GitHub simulato</p>" });
    });
    await login(page, "admin");
    await page.goto(PAGE);
    await page.getByRole("button", { name: "Nuova integrazione" }).click();
    await expect(page.getByRole("heading", { name: "Collega GitHub con una App (consigliato)" })).toBeVisible();
    await page.getByLabel("Account o organizzazione GitHub").fill("acme-e2e");
    await page.getByLabel("Che cos'è").click();
    await page.getByRole("option", { name: "Un'organizzazione" }).click();
    await page.getByRole("button", { name: "Crea la App su GitHub" }).click();
    await expect(page.getByText("GitHub simulato")).toBeVisible();
    expect(target).toContain("https://github.com/organizations/acme-e2e/settings/apps/new?state=");
    const manifest = JSON.parse(new URLSearchParams(posted).get("manifest") ?? "{}");
    expect(manifest.name).toBe("Regia lettura acme-e2e");
    expect(manifest.redirect_url).toContain("/api/v1/devsecops/github/app-manifest/callback");
    for (const p of Object.values(manifest.default_permissions as Record<string, string>)) expect(p).toBe("read");
  });

  test("il ritorno con un errore si spiega", async ({ page }) => {
    await login(page, "admin");
    await page.goto(`${PAGE}?app=errore&motivo=${encodeURIComponent("La richiesta è scaduta: ricomincia.")}`);
    await expect(page.getByText("Il collegamento con GitHub non è riuscito")).toBeVisible();
    await expect(page.getByText("La richiesta è scaduta: ricomincia.")).toBeVisible();
    await page.getByRole("button", { name: "Chiudi" }).click();
    await expect(page.getByText("Il collegamento con GitHub non è riuscito")).toHaveCount(0);
  });

  test("un'integrazione con un token propone la App e la App per le azioni", async ({ page }) => {
    await login(page, "admin");
    await page.goto(PAGE);
    await page.getByRole("button", { name: "Nuova integrazione" }).click();
    await page.getByText("Preferisci inserire a mano App ID, chiave o un token?").click();
    const nome = `GitHub token ${Date.now()}`;
    await page.getByLabel("Nome", { exact: true }).fill(nome);
    await page.getByPlaceholder("es. acme, acme-platform").fill("acme");
    await page.getByLabel("Token (per le prove)").check();
    await page.getByLabel("Token", { exact: true }).fill("ghp_tokenDiProva0123456789");
    await page.getByRole("button", { name: "Crea l'integrazione" }).click();
    await expect(page.getByRole("heading", { name: nome })).toBeVisible();
    await expect(page.getByText("Questa integrazione usa un token")).toBeVisible();
    await expect(page.getByRole("button", { name: "Passa alla GitHub App" })).toBeVisible();
    await expect(page.getByRole("button", { name: "Crea la App per le azioni" })).toBeVisible();
  });
});
