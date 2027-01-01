// Avvisi del sistema: attivarli dal profilo, riceverli mentre si fa altro, aprirli, e spegnerli uscendo.
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { apiAs, call, createTenant, expectNoHorizontalScroll, login, newRequest, uniq } from "../fixtures";

type Shown = { body?: string; url?: string };
type Scope = { registration: ServiceWorkerRegistration; shown: Shown[] };

const worker = (page: Page) => page.context().serviceWorkers()[0];

/**
 * Tiene nota degli avvisi che il browser ha mostrato. L'elenco del browser non basta: lo svuota il centro notifiche del
 * sistema, che le finestre di prova hanno in comune.
 */
async function recordAlerts(page: Page) {
  await worker(page).evaluate(() => {
    const scope = self as unknown as Scope;
    const show = scope.registration.showNotification.bind(scope.registration);
    scope.shown = [];
    scope.registration.showNotification = async (title, options) => {
      await show(title, options);
      scope.shown.push({ body: options?.body, url: (options?.data as Shown | undefined)?.url });
    };
  });
}

const shown = (page: Page) => worker(page).evaluate(() => (self as unknown as Scope).shown);

const alerts = (page: Page) => page.getByTestId("device-alerts");

async function activate(page: Page) {
  await page.goto("/profile#notifications");
  await alerts(page).getByRole("button", { name: "Attiva su questo dispositivo" }).click();
  await expect(alerts(page).getByText(/^Avvisi attivi: /)).toBeVisible();
}

/**
 * Playwright fa risultare sempre davanti la finestra di prova: si dice al service worker che la persona guarda altro, e
 * si tiene da parte lo spostamento chiesto dal clic, che senza un clic vero il browser non accetta.
 */
async function lookAway(page: Page) {
  await page
    .context()
    .serviceWorkers()[0]
    .evaluate(() => {
      const scope = self as unknown as { clients: { matchAll: (o: object) => Promise<Record<string, unknown>[]> } };
      const all = scope.clients.matchAll.bind(scope.clients);
      scope.clients.matchAll = async (o) =>
        (await all(o)).map((c) => ({
          focused: false,
          visibilityState: c.visibilityState,
          postMessage: (m: unknown) => (c.postMessage as (m: unknown) => void).call(c, m),
          focus: () => Promise.resolve(),
        }));
    });
}

async function mention(admin: APIRequestContext) {
  const request = await newRequest(admin, uniq("Titolo che non deve uscire"));
  await call(admin, "POST", `/api/v1/elements/${request.id}/comments`, { body: "@Marco Ricci guarda qui" });
  return request;
}

test.use({
  permissions: ["notifications"],
  // Il Chromium ridotto che Playwright usa di suo nega sempre gli avvisi, anche con il permesso dato: serve quello completo.
  ...(process.env.E2E_CHANNEL === "chromium" ? { channel: "chromium" } : {}),
});

test("an alert arrives while doing something else, opens its item and stops at sign-out", async ({
  page,
  playwright,
  baseURL,
}) => {
  const admin = await apiAs(playwright, baseURL!, "admin");
  await login(page, "dev2");
  await page.goto("/profile#notifications");
  const section = page.getByTestId("profile-notifications");
  await expect(alerts(page).getByRole("button", { name: "Attiva su questo dispositivo" })).toBeVisible();
  await expect(section.getByRole("columnheader", { name: "Sul dispositivo" })).toHaveCount(0);
  await activate(page);
  await recordAlerts(page);
  await expect(section.getByRole("checkbox", { name: "Aspettano me sul dispositivo" })).toBeChecked();
  await expect(section.getByRole("checkbox", { name: "Per conoscenza sul dispositivo" })).not.toBeChecked();

  // La prova si vede anche con Regia davanti.
  await alerts(page).getByRole("button", { name: "Prova", exact: true }).click();
  await expect(alerts(page).getByRole("status")).toContainText("Avviso inviato");
  await expect.poll(() => shown(page)).toHaveLength(1);

  // Con Regia davanti la novità si legge lì; mentre si fa altro arriva l'avviso, senza il titolo della richiesta.
  await page.goto("/notifications");
  await expect(page.getByRole("heading", { name: "Attività", level: 1 })).toBeVisible();
  const seen = page.waitForResponse(async (r) => r.url().endsWith("/me/alerts") && (await r.text()).includes("citato"));
  const first = await mention(admin.req);
  await seen;
  expect((await shown(page)).map((n) => n.url)).not.toContain(`/e/${first.key}`);
  await lookAway(page);
  const request = await mention(admin.req);
  await expect.poll(() => shown(page)).toContainEqual({ body: "Qualcuno ti ha citato.", url: `/e/${request.key}` });

  // Il clic porta la pagina già aperta sull'elemento.
  await worker(page).evaluate((url) => {
    const notification = { data: { url }, close: () => undefined };
    self.dispatchEvent(Object.assign(new Event("notificationclick"), { notification, waitUntil: () => undefined }));
  }, `/e/${request.key}`);
  await expect(page).toHaveURL(new RegExp(`${request.key}`));

  // Uscendo si spengono: chi entra dopo sullo stesso computer riparte da capo.
  await page.evaluate(() => localStorage.getItem("regia.alerts")).then((v) => expect(v).toBeTruthy());
  await page.goto("/profile");
  await page.getByRole("button", { name: "Esci", exact: true }).first().click();
  await expect(page.getByLabel("Email")).toBeVisible();
  expect(await page.evaluate(() => localStorage.getItem("regia.alerts"))).toBeNull();
});

test("the administrator turns on the alerts for when Regia is closed and tests the network", async ({ page }) => {
  // Un'organizzazione sua: l'impostazione vale per tutti, e nella demo cambierebbe gli avvisi delle altre prove.
  const slug = uniq("alerts")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-");
  await login(page, "admin");
  await createTenant(page.request, slug, slug);
  await login(page, "admin", slug);
  // Il servizio vero del browser è fuori dalla prova: l'iscrizione è finta e nessun avviso parte.
  await page.addInitScript(() => {
    const key = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4";
    const endpoint = `https://fcm.googleapis.com/fcm/send/e2e-${crypto.randomUUID()}`;
    let current: unknown = null;
    PushManager.prototype.getSubscription = () => Promise.resolve(current as PushSubscription | null);
    // Un browser nuovo la prima volta resta a lungo in attesa del suo servizio, senza un errore.
    PushManager.prototype.subscribe = async (options) => {
      while (!document.documentElement.dataset.reachable) await new Promise((r) => setTimeout(r, 100));
      current = {
        endpoint,
        options,
        toJSON: () => ({ endpoint, keys: { p256dh: key, auth: "BTBZMqHH6r4Tts7J_aSIgg" } }),
        unsubscribe: () => ((current = null), Promise.resolve(true)),
      };
      return current as PushSubscription;
    };
  });
  await page.route("**/tenant/browser-notifications/check", (route) =>
    route.fulfill({
      json: {
        services: [
          { service: "google", host: "fcm.googleapis.com", result: "ok" },
          { service: "microsoft", host: "*.notify.windows.com", result: "unreachable" },
        ],
      },
    }),
  );
  await page.goto("/settings/notices");
  const setting = page.getByTestId("device-alerts-setting");
  await expect(setting).toContainText("Per ora arrivano solo con Regia aperta.");
  await setting.getByRole("button", { name: "Prova la rete" }).click();
  await expect(setting.getByRole("listitem").nth(1)).toContainText("apri *.notify.windows.com, porta 443");
  await setting.getByRole("button", { name: "Accendi anche a Regia chiusa" }).click();
  await expect(setting).toContainText("Accesi anche a Regia chiusa.");

  await activate(page);
  await expect(alerts(page)).toContainText("Sto collegando questo dispositivo…");
  await expect(alerts(page)).toContainText("Per ora arrivano solo con Regia aperta", { timeout: 20_000 });
  await page.evaluate(() => (document.documentElement.dataset.reachable = "yes"));
  await expect(alerts(page)).toContainText("Arrivano anche quando Regia è chiusa.");
  // La rimozione da un altro dispositivo deve durare anche dopo la riapertura di Regia.
  const devices = async () =>
    (await call<{ devices: { id: string }[] }>(page.request, "GET", "/api/v1/me/devices")).devices;
  const [first] = await devices();
  await call(page.request, "DELETE", `/api/v1/me/devices/${first.id}`);
  await page.reload();
  await page.evaluate(() => (document.documentElement.dataset.reachable = "yes"));
  await expect(alerts(page).getByRole("button", { name: "Attiva su questo dispositivo" })).toBeVisible();
  expect(await devices()).toHaveLength(0);
  await alerts(page).getByRole("button", { name: "Attiva su questo dispositivo" }).click();
  await expect(alerts(page)).toContainText("Arrivano anche quando Regia è chiusa.");
  await expect.poll(devices).toHaveLength(1);
  await page.setViewportSize({ width: 375, height: 800 });
  await expectNoHorizontalScroll(page);
  await alerts(page).getByRole("button", { name: "Spegni qui" }).click();
  await expect(alerts(page).getByRole("button", { name: "Attiva su questo dispositivo" })).toBeVisible();
  await expect.poll(devices).toHaveLength(0);
});
