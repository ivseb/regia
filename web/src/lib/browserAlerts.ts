// Gli avvisi del sistema su questo dispositivo. Il permesso è del browser, ma la scelta è di una persona: qui si ricorda
// di chi è, così su un computer in comune chi entra dopo non riceve gli avvisi di chi c'era prima.
import { devicesApi, type Alert, type Device, type DeviceList } from "../api/devicesApi";
import { alertState, type AlertState } from "./alertState";

const STORE = "regia.alerts";

type Choice = { account: string; device?: string };

function readChoice(): Choice | null {
  try {
    return JSON.parse(localStorage.getItem(STORE) ?? "null") as Choice | null;
  } catch {
    return null;
  }
}

const listeners = new Set<() => void>();

function keepChoice(choice: Choice | null) {
  try {
    if (choice) localStorage.setItem(STORE, JSON.stringify(choice));
    else localStorage.removeItem(STORE);
  } catch {
    // Senza memoria del browser la scelta non dura: al prossimo avvio si riattiva dal profilo.
  }
  for (const l of listeners) l();
}

export function onAlertsChange(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function currentAlertState(account: string): AlertState {
  const supported = window.isSecureContext && "serviceWorker" in navigator && "Notification" in window;
  return alertState({
    supported,
    permission: supported ? Notification.permission : "default",
    chosen: readChoice()?.account === account,
    userAgent: navigator.userAgent,
    touchPoints: navigator.maxTouchPoints,
  });
}

const worker = async () => {
  await navigator.serviceWorker.register("/sw.js");
  return navigator.serviceWorker.ready;
};

const bytes = (key: string) =>
  Uint8Array.from(atob(key.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));

function sameKey(current: ArrayBuffer | null | undefined, wanted: Uint8Array) {
  const have = new Uint8Array(current ?? []);
  return have.length === wanted.length && have.every((b, i) => b === wanted[i]);
}

/** Registra questo browser presso il server, se non lo è già, e dice qual è nell'elenco. Vuole il permesso già dato. */
export async function connectDevice(list: DeviceList, label: string): Promise<{ list: DeviceList; here?: Device }> {
  const owner = readChoice()?.account;
  const { pushManager } = await worker();
  const key = bytes(list.public_key);
  let sub = await pushManager.getSubscription();
  // Dopo un ripristino con un'altra chiave i vecchi indirizzi non funzionano più.
  if (sub && !sameKey(sub.options.applicationServerKey, key)) {
    await sub.unsubscribe();
    sub = null;
  }
  sub ??= await pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key });
  if (!owner || readChoice()?.account !== owner) {
    // Mentre il collegamento era in corso li ha spenti, o è entrata un'altra persona.
    await sub.unsubscribe();
    return { list };
  }
  const { endpoint, keys } = sub.toJSON();
  const find = (l: DeviceList) => l.devices.find((d) => d.endpoint === endpoint);
  if (!find(list)) list = await devicesApi.save({ endpoint: endpoint!, p256dh: keys!.p256dh, auth: keys!.auth, label });
  const here = find(list);
  const choice = readChoice();
  if (choice && choice.device !== here?.id) keepChoice({ ...choice, device: here?.id });
  return { list, here };
}

/** Chiede il permesso e ricorda la scelta. Va chiamata da un clic: altrove il browser non mostra la domanda. */
export async function allowAlerts(account: string): Promise<boolean> {
  const granted = (await Notification.requestPermission()) === "granted";
  if (granted) {
    await worker();
    keepChoice({ account });
  } else {
    keepChoice(null);
  }
  return granted;
}

/** Spegne gli avvisi qui. All'uscita vale lo stesso: chi entra dopo non deve vederli. */
export async function stopAlerts() {
  const choice = readChoice();
  if (!choice) return;
  keepChoice(null);
  if (choice.device) await devicesApi.remove(choice.device).catch(() => undefined);
  const sub = await (await navigator.serviceWorker.getRegistration())?.pushManager?.getSubscription();
  await sub?.unsubscribe();
}

/** Mostra un avviso da questa pagina. Decide il service worker, che sa se una finestra di Regia è davanti. */
export async function showAlert(alert: Alert) {
  (await worker()).active?.postMessage({ type: "alert", alert });
}
