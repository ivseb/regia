import { useEffect, useRef, useSyncExternalStore } from "react";
import { keepPreviousData, queryOptions, useQuery } from "@tanstack/react-query";
import { useRouter } from "@tanstack/react-router";
import type { Me } from "./api";
import { devicesApi } from "./api/devicesApi";
import { deviceNames } from "./lib/alertState";
import { connectDevice, currentAlertState, onAlertsChange, showAlert } from "./lib/browserAlerts";
import { tr } from "./i18n/core";

/** Il nome di questo browser nell'elenco dei dispositivi. */
export function deviceLabel() {
  const { browser, system } = deviceNames(navigator.userAgent);
  return browser && system ? tr("profile.alerts.device", { browser, system }) : browser || system;
}

/**
 * Dove la rete ferma il servizio del browser l'iscrizione non fallisce: resta in attesa. Un browser appena installato,
 * però, la prima volta ci mette anche mezzo minuto: oltre questo tempo la pagina va avanti senza smettere di aspettare.
 */
const CONNECT_TIMEOUT = 12_000;

function within<T>(work: Promise<T>, ms: number): Promise<T> {
  return Promise.race([
    work,
    new Promise<never>((_, reject) => window.setTimeout(() => reject(new Error("timeout")), ms)),
  ]);
}

/**
 * I dispositivi della persona. Dove gli avvisi sono attivi collega anche questo: così arrivano a Regia chiusa appena
 * l'organizzazione li accende, senza che ognuno torni nel profilo. `here` è questo dispositivo, se è collegato; `failed`
 * se non ci si è riusciti.
 */
export const devicesQuery = (on: boolean, tenantId?: string) =>
  queryOptions({
    // Con «me» davanti gli eventi dal vivo non la rileggono: cambia solo per mano della persona.
    queryKey: ["me", "devices", tenantId, on],
    queryFn: async ({ client }) => {
      const list = await devicesApi.list();
      if (!on || !tenantId) return { list, here: undefined, failed: false };
      const connected = connectDevice(list, deviceLabel(), tenantId);
      try {
        return { ...(await within(connected, CONNECT_TIMEOUT)), failed: false };
      } catch {
        connected.then(
          () => client.invalidateQueries({ queryKey: ["me", "devices"] }),
          () => undefined,
        );
        // Il servizio del browser non si raggiunge: restano gli avvisi con Regia aperta, e il profilo lo dice.
        return { list, here: undefined, failed: true };
      }
    },
    placeholderData: keepPreviousData,
    staleTime: Infinity,
    retry: false,
  });

/** Mostra gli avvisi di sistema mentre Regia è aperta, dove non arrivano già dal servizio del browser. */
export function useBrowserAlerts(me: Me) {
  const router = useRouter();
  const tenantId = me.active_tenant?.tenant_id;
  const state = useSyncExternalStore(onAlertsChange, () => currentAlertState(me.account_id, tenantId ?? ""));
  // Chi amministra e guarda Regia come un'altra persona non deve riceverne gli avvisi sul proprio computer.
  const on = state === "on" && !me.impersonated_by && !!me.active_tenant;
  const devices = useQuery({ ...devicesQuery(on, tenantId), enabled: on });
  const alerts = useQuery({
    queryKey: ["notifications", "alerts", tenantId],
    queryFn: devicesApi.alerts,
    enabled: on && !!devices.data && !devices.isPlaceholderData && !devices.data.here,
    refetchInterval: 60_000,
    refetchIntervalInBackground: true,
  });
  const seen = useRef<{ tenant?: string; ids: Set<string> } | null>(null);
  const items = alerts.data?.items;
  useEffect(() => {
    if (!items) return;
    // Ciò che c'era già all'apertura si legge in Regia: suonano solo le novità.
    const first = seen.current?.tenant !== tenantId;
    if (!seen.current || first) seen.current = { tenant: tenantId, ids: new Set() };
    for (const a of items) {
      if (!first && !seen.current.ids.has(a.id)) void showAlert(a);
      seen.current.ids.add(a.id);
    }
  }, [items, tenantId]);
  useEffect(() => {
    if (!("serviceWorker" in navigator)) return;
    const open = (e: MessageEvent<{ type?: string; path?: string }>) => {
      if (e.data?.type === "open" && e.data.path?.startsWith("/")) router.history.push(e.data.path);
    };
    navigator.serviceWorker.addEventListener("message", open);
    return () => navigator.serviceWorker.removeEventListener("message", open);
  }, [router]);
}
