// Gli avvisi del sistema su questo dispositivo. Il permesso è del browser, ma la scelta è di una persona: qui si ricorda
// di chi è, così su un computer in comune chi entra dopo non riceve gli avvisi di chi c'era prima.
import { devicesApi, type Alert, type Device, type DeviceList } from "../api/devicesApi";
import { alertState, type AlertState } from "./alertState";

const STORE = "regia.alerts";

type Choice = {
  account: string;
  // Ultimo dispositivo collegato, da rimuovere all'uscita. I browser già attivati conservano solo questo.
  device?: string;
  // La stessa iscrizione ha un identificativo diverso in ciascuna organizzazione.
  // null indica una revoca, una voce assente il primo collegamento.
  devices?: Record<string, string | null>;
};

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
  const changed = (event: StorageEvent) => {
    if (event.key === STORE || event.key === null) listener();
  };
  window.addEventListener("storage", changed);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", changed);
  };
}

function activeChoice(tenantId: string): Choice | null {
  const choice = readChoice();
  return choice?.devices?.[tenantId] === null ? null : choice;
}

export function currentAlertState(account: string, tenantId: string): AlertState {
  const supported = window.isSecureContext && "serviceWorker" in navigator && "Notification" in window;
  return alertState({
    supported,
    permission: supported ? Notification.permission : "default",
    chosen: activeChoice(tenantId)?.account === account,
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
export async function connectDevice(
  list: DeviceList,
  label: string,
  tenantId: string,
): Promise<{ list: DeviceList; here?: Device }> {
  const saved = activeChoice(tenantId);
  if (!saved) return { list };
  const id = saved.devices ? saved.devices[tenantId] : saved.device;
  // Se la persona ha tolto il dispositivo da un altro browser, solo un nuovo clic può iscriverlo.
  // Senza id invece è il primo collegamento, anche quando l'organizzazione accende gli avvisi più tardi.
  if (id && !list.devices.some((device) => device.id === id)) {
    keepChoice({ account: saved.account, devices: { ...saved.devices, [tenantId]: null } });
    return { list };
  }
  if (!list.enabled) return { list };
  const { pushManager } = await worker();
  const key = bytes(list.public_key);
  let sub = await pushManager.getSubscription();
  // Dopo un ripristino con un'altra chiave i vecchi indirizzi non funzionano più.
  if (sub && !sameKey(sub.options.applicationServerKey, key)) {
    await sub.unsubscribe();
    sub = null;
  }
  sub ??= await pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: key });
  if (activeChoice(tenantId)?.account !== saved.account) {
    // Mentre il collegamento era in corso li ha spenti, o è entrata un'altra persona.
    await sub.unsubscribe();
    return { list };
  }
  const { endpoint, keys } = sub.toJSON();
  const find = (l: DeviceList) => l.devices.find((d) => d.endpoint === endpoint);
  if (!find(list)) list = await devicesApi.save({ endpoint: endpoint!, p256dh: keys!.p256dh, auth: keys!.auth, label });
  const here = find(list);
  const choice = activeChoice(tenantId);
  if (
    here &&
    choice?.account === saved.account &&
    (choice.device !== here.id || choice.devices?.[tenantId] !== here.id)
  ) {
    keepChoice({ account: choice.account, device: here.id, devices: { ...choice.devices, [tenantId]: here.id } });
  }
  return { list, here };
}

/** Chiede il permesso e ricorda la scelta. Va chiamata da un clic: altrove il browser non mostra la domanda. */
export async function allowAlerts(account: string, tenantId: string): Promise<boolean> {
  const granted = (await Notification.requestPermission()) === "granted";
  if (granted) {
    await worker();
    const saved = readChoice();
    const devices = saved?.account === account ? { ...saved.devices } : {};
    delete devices[tenantId];
    keepChoice({ account, devices });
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
