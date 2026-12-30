import { call, q } from "../http";

export type Alert = { id: string; title: string; body: string; url: string };
export type Device = {
  id: string;
  label: string;
  endpoint: string;
  service: string;
  created_at: string;
  last_sent_at: string | null;
  failing: boolean;
};
/** `enabled`: l'organizzazione manda gli avvisi anche a Regia chiusa. */
export type DeviceList = { enabled: boolean; public_key: string; devices: Device[] };
export type AlertOutcome = "ok" | "gone" | "refused" | "unreachable";
export type PushSetting = { enabled: boolean; devices: number; people: number };
export type ServiceCheck = { service: string; host: string; result: AlertOutcome };

export const devicesApi = {
  alerts: () => call<{ items: Alert[] }>("GET", "/me/alerts"),
  list: () => call<DeviceList>("GET", "/me/devices"),
  save: (device: { endpoint: string; p256dh: string; auth: string; label: string }) =>
    call<DeviceList>("PUT", "/me/devices", device),
  remove: (id: string) => call<void>("DELETE", `/me/devices/${q(id)}`),
  test: (id: string) => call<{ result: AlertOutcome }>("POST", `/me/devices/${q(id)}/test`),
  setting: () => call<PushSetting>("GET", "/tenant/browser-notifications"),
  setSetting: (enabled: boolean) => call<PushSetting>("PUT", "/tenant/browser-notifications", { enabled }),
  check: () => call<{ services: ServiceCheck[] }>("POST", "/tenant/browser-notifications/check"),
};
