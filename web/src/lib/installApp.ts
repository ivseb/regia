// Regia installata come applicazione. Il browser offre l'installazione una volta sola, all'apertura della
// pagina: l'evento si tiene da parte finché la persona non preme il pulsante nel profilo.

type InstallPrompt = Event & { prompt: () => Promise<unknown> };

/** Come si installa qui: con il pulsante, a mano da Safari, oppure in nessun modo (o è già installata). */
export type InstallWay = "prompt" | "ios" | "mac" | "none";

let pending: InstallPrompt | null = null;
const listeners = new Set<() => void>();

function keep(prompt: InstallPrompt | null) {
  pending = prompt;
  for (const l of listeners) l();
}

export function watchInstall() {
  window.addEventListener("beforeinstallprompt", (e) => {
    // Senza questo Chrome su Android mostra da sé un invito in fondo alla pagina.
    e.preventDefault();
    keep(e as InstallPrompt);
  });
  window.addEventListener("appinstalled", () => keep(null));
}

export function onInstallChange(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function installWay(d: {
  installed: boolean;
  prompt: boolean;
  userAgent: string;
  touchPoints: number;
}): InstallWay {
  if (d.installed) return "none";
  if (d.prompt) return "prompt";
  const mac = d.userAgent.includes("Macintosh");
  // L'iPad si presenta come un Mac: lo tradisce lo schermo a più tocchi.
  if (/iPhone|iPad|iPod/.test(d.userAgent) || (mac && d.touchPoints > 1)) return "ios";
  const safari = d.userAgent.includes("Safari/") && !/Chrome|Chromium|Edg|OPR|Firefox/.test(d.userAgent);
  return mac && safari ? "mac" : "none";
}

export function currentInstallWay(): InstallWay {
  return installWay({
    installed:
      window.matchMedia("(display-mode: standalone)").matches ||
      (navigator as { standalone?: boolean }).standalone === true,
    prompt: !!pending,
    userAgent: navigator.userAgent,
    touchPoints: navigator.maxTouchPoints,
  });
}

/** Apre la richiesta del browser. L'evento vale una volta sola, anche se la persona rinuncia. */
export async function install() {
  const prompt = pending;
  keep(null);
  await prompt?.prompt();
}

type BadgeNavigator = { setAppBadge?: (n: number) => Promise<void>; clearAppBadge?: () => Promise<void> };

/** Il numero sull'icona dell'applicazione installata, dove il sistema lo mostra. */
export function setAppBadge(n: number) {
  const nav = navigator as BadgeNavigator;
  const done = n > 0 ? nav.setAppBadge?.(n) : nav.clearAppBadge?.();
  // Alcuni sistemi lo rifiutano finché le notifiche non sono consentite: il numero resta comunque nella pagina.
  done?.catch(() => undefined);
}
