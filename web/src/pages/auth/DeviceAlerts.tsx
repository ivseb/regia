import { useState, useSyncExternalStore } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { devicesApi, type AlertOutcome, type Device } from "../../api/devicesApi";
import { ErrorNote } from "../../components/ui";
import { fmtDate } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { allowAlerts, currentAlertState, onAlertsChange, showAlert, stopAlerts } from "../../lib/browserAlerts";
import { useMe } from "../../shell";
import { deviceLabel, devicesQuery } from "../../useBrowserAlerts";

export function useDeviceAlerts() {
  const me = useMe().data;
  const account = me?.account_id ?? "";
  const tenantId = me?.active_tenant?.tenant_id ?? "";
  const state = useSyncExternalStore(onAlertsChange, () => currentAlertState(account, tenantId));
  const on = state === "on" && !me?.impersonated_by;
  const query = useQuery({ ...devicesQuery(on, tenantId), enabled: !!me?.active_tenant });
  return { state, account, tenantId, query, list: query.data?.list.devices ?? [], here: query.data?.here };
}

function Others({ devices, onRemoved }: { devices: Device[]; onRemoved: () => void }) {
  const t = useT();
  const remove = useMutation({ mutationFn: devicesApi.remove, onSuccess: onRemoved });
  if (devices.length === 0) return null;
  return (
    <div className="flex flex-col">
      <span className="label">{t("profile.alerts.others")}</span>
      <ul className="m-0 list-none p-0">
        {devices.map((d) => {
          const name = d.label || t("profile.alerts.unnamed");
          return (
            <li key={d.id} className="flex flex-wrap items-center justify-between gap-2 border-b border-hair py-1.5">
              <span className="min-w-0">
                {name}
                <span className="block text-[12.5px] text-muted">
                  {t(d.failing ? "profile.alerts.failing" : "profile.alerts.since", { date: fmtDate(d.created_at) })}
                </span>
              </span>
              <button
                type="button"
                className="btn py-1"
                aria-label={t("profile.alerts.removeNamed", { name })}
                disabled={remove.isPending}
                onClick={() => remove.mutate(d.id)}
              >
                {t("profile.alerts.remove")}
              </button>
            </li>
          );
        })}
      </ul>
      <ErrorNote error={remove.error} />
    </div>
  );
}

/** Gli avvisi del sistema: attivarli qui, provarli, e togliere gli altri dispositivi. */
export function DeviceAlerts({ alerts }: { alerts: ReturnType<typeof useDeviceAlerts> }) {
  const t = useT();
  const qc = useQueryClient();
  const [outcome, setOutcome] = useState<AlertOutcome | null>(null);
  const { state, here, query, list } = alerts;
  const refresh = () => qc.invalidateQueries({ queryKey: ["me", "devices"] });
  const activate = useMutation({ mutationFn: () => allowAlerts(alerts.account, alerts.tenantId), onSuccess: refresh });
  const stop = useMutation({ mutationFn: stopAlerts, onSuccess: refresh });
  const test = useMutation({
    mutationFn: async (): Promise<AlertOutcome> => {
      if (here) return (await devicesApi.test(here.id)).result;
      await showAlert({
        id: "test",
        title: "Regia",
        body: t("profile.alerts.testBody"),
        url: "/profile#notifications",
      });
      return "ok";
    },
    onMutate: () => setOutcome(null),
    onSuccess: setOutcome,
  });
  const others = list.filter((d) => d.id !== here?.id);
  if (!query.data) return <ErrorNote error={query.error} />;
  if (state === "none" && others.length === 0) return null;
  const closed = query.data.list.enabled;
  const reach = here ? "onClosed" : query.data.failed ? "onFailed" : "onOpen";
  return (
    <div
      className="flex max-w-[640px] flex-col my-1 gap-3 rounded-md border border-hair p-3"
      data-testid="device-alerts"
    >
      {state === "on" ? (
        <>
          <p className="m-0">
            <strong className="font-semibold">{t("profile.alerts.on", { device: deviceLabel() })}</strong>{" "}
            {t(`profile.alerts.${query.isPlaceholderData ? "connecting" : reach}`)}
          </p>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn"
              disabled={test.isPending || query.isPlaceholderData}
              onClick={() => test.mutate()}
            >
              {t("profile.alerts.test")}
            </button>
            <button type="button" className="btn" disabled={stop.isPending} onClick={() => stop.mutate()}>
              {t("profile.alerts.stop")}
            </button>
          </div>
          <p className="m-0 text-muted empty:hidden" role="status">
            {outcome && t(`profile.alerts.outcome.${outcome}`)}
          </p>
        </>
      ) : (
        state !== "none" && (
          <>
            <p className="m-0">
              <strong className="font-semibold">{t("profile.alerts.title")}</strong>{" "}
              {t(closed ? "profile.alerts.offClosed" : "profile.alerts.offOpen")}
            </p>
            {state === "off" ? (
              <button
                type="button"
                className="btn self-start"
                disabled={activate.isPending}
                onClick={() => activate.mutate()}
              >
                {t("profile.alerts.activate")}
              </button>
            ) : (
              <p className="m-0 font-semibold">{t(`profile.alerts.${state}`)}</p>
            )}
          </>
        )
      )}
      <Others devices={others} onRemoved={refresh} />
      <ErrorNote error={activate.error ?? stop.error ?? test.error} />
    </div>
  );
}
