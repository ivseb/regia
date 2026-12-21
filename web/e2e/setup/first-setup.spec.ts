import { test, expect } from "@playwright/test";
import { spawn } from "node:child_process";
import { randomBytes } from "node:crypto";
import { mkdtempSync, readFileSync, existsSync, rmSync, statSync } from "node:fs";
import { join, resolve } from "node:path";
import { createServer } from "node:net";
import { once } from "node:events";
import { testEnvironment } from "../testEnvironment.ts";

// Il seed ordinario ha già persone e organizzazioni. Qui serve un Postgres realmente vuoto.
// La prova non utilizza mai il server condiviso, nemmeno quando E2E_URL è impostato.
test.use({ trace: "off", screenshot: "off" });
test("dal primo avvio al collaudo con ripresa e codice monouso", async ({ page, request }) => {
  test.setTimeout(120000);
  const listener = createServer();
  listener.listen(0, "127.0.0.1");
  await once(listener, "listening");
  const address = listener.address();
  if (!address || typeof address === "string") throw new Error("porta non disponibile");
  const port = address.port;
  await new Promise<void>((ok) => listener.close(() => ok()));
  const data = mkdtempSync("/tmp/regia-avvio-"),
    file = join(data, "keys", "setup.code");
  const bin = resolve("..", process.env.E2E_BIN || "bin/regia-dev");
  const server = spawn(bin, ["serve", "--data", data, "--dev", "--http", "127.0.0.1:" + port], {
    stdio: "ignore",
    env: testEnvironment(),
  });
  const base = "http://127.0.0.1:" + port;
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  try {
    await expect
      .poll(
        async () =>
          existsSync(file) &&
          server.exitCode === null &&
          (await request
            .get(base + "/healthz")
            .then((r) => r.ok())
            .catch(() => false)),
        { timeout: 60000 },
      )
      .toBe(true);
    expect(statSync(file).mode & 0o077).toBe(0);
    const code = readFileSync(file, "utf8").trim();
    const password = randomBytes(24).toString("hex");
    const email = "it@aurora.example";
    const setup = base + "/api/v1/auth/setup";
    const attempt = {
      code: "invalid",
      email,
      password,
      name: "Aurora",
      slug: "aurora",
      language: "it",
      currency: "EUR",
    };
    expect((await request.post(setup, { data: attempt })).status()).toBe(403);
    await page.goto(base);
    await page.locator('[name="code"]').fill(code);
    await page.locator('[name="name"]').fill("Aurora Retail");
    await expect(page.locator('[name="slug"]')).toHaveValue("aurora-retail");
    await page.locator('[name="email"]').fill(email);
    await page.locator('[name="password"]').fill(password);
    await page.locator('[name="confirm"]').fill(password);
    const reply = page.waitForResponse((r) => r.url() === setup);
    await page.getByRole("button", { name: "Crea e vai all’accesso" }).click();
    expect((await reply).status()).toBe(204);
    await expect(page).toHaveURL(/setup.*tab=guide/);
    expect(existsSync(file)).toBe(false);
    expect((await request.post(setup, { data: { ...attempt, code } })).status()).toBe(403);
    await page.getByLabel("Email", { exact: true }).fill(email);
    await page.locator('input[autocomplete="current-password"]').fill(password);
    await page.getByRole("button", { name: "Accedi", exact: true }).click();
    await expect(page.getByText("Da dove volete partire?")).toBeVisible();
    const next = page.getByRole("button", { name: "Continua", exact: true });
    await next.click();
    await expect(page.getByText("Verifica i moduli del pilota")).toBeVisible();
    await page.reload();
    await expect(page.getByText("Verifica i moduli del pilota")).toBeVisible();
    await next.click();
    await page.locator("summary").filter({ hasText: "Aggiungi i primi colleghi" }).click();
    await expect(page.getByText(email, { exact: true }).first()).toBeVisible();
    await next.click();
    await page.locator("summary").filter({ hasText: "Chi firma e per quali importi?" }).click();
    await expect(page.getByText("Processi e approvazioni", { exact: true }).first()).toBeVisible();
    await next.click();
    await page.locator("summary").filter({ hasText: "Gestisci deleghe" }).click();
    await expect(page.getByTestId("responsabili-pagina")).toBeVisible();
    await next.click();
    await page.getByRole("button", { name: "Esegui collaudo" }).click();
    await expect(page.getByText("Risolvi i blocchi e ripeti il collaudo")).toBeVisible();
    await page.setViewportSize({ width: 375, height: 812 });
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await page.getByRole("button", { name: "Risolvi", exact: true }).first().click();
    await expect(page.getByText("Aggiungi i primi colleghi", { exact: false }).first()).toBeVisible();
    expect(errors).toEqual([]);
  } finally {
    if (server.exitCode === null && server.signalCode === null) {
      const exit = once(server, "exit");
      server.kill("SIGTERM");
      await exit;
    }
    rmSync(data, { recursive: true, force: true });
  }
});
