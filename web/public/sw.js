// Gli avvisi di Regia. Fa solo questo: non conserva pagine né dati, quindi un aggiornamento di Regia non resta mai indietro.
const shown = new Set();
// Safari toglie il permesso a chi riceve un avviso e non lo mostra: lì si mostra sempre.
const mustShow = !/Chrome|Chromium|Edg|Firefox/.test(self.navigator.userAgent);

self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (event) => event.waitUntil(self.clients.claim()));

const windows = () => self.clients.matchAll({ type: "window", includeUncontrolled: true });

async function show(alert, pushed) {
  const test = alert.id === "test";
  // Più schede aperte trovano la stessa novità nello stesso momento.
  if (!pushed && !test && shown.has(alert.id)) return;
  shown.add(alert.id);
  // Chi sta guardando Regia la novità la vede già lì.
  if (!test && !(pushed && mustShow) && (await windows()).some((w) => w.focused)) return;
  await self.registration.showNotification(alert.title, {
    body: alert.body,
    tag: alert.id,
    icon: "/icons/regia-192.png",
    data: { url: alert.url },
  });
}

self.addEventListener("push", (event) => {
  if (event.data) event.waitUntil(show(event.data.json(), true));
});

self.addEventListener("message", (event) => {
  if (event.data?.type === "alert") event.waitUntil(show(event.data.alert, false));
});

async function open(path) {
  const url = new URL(path ?? "/notifications", self.location.origin);
  if (url.origin !== self.location.origin) return;
  const all = await windows();
  const target = all.find((w) => w.visibilityState === "visible") ?? all[0];
  if (!target) return self.clients.openWindow(url.href);
  // La pagina si sposta da sé: ricaricarla farebbe perdere ciò che si stava scrivendo.
  target.postMessage({ type: "open", path: url.pathname + url.search + url.hash });
  return target.focus();
}

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  event.waitUntil(open(event.notification.data?.url));
});
