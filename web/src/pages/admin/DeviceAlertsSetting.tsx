import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { devicesApi, type ServiceCheck } from "../../api/devicesApi";
import { MutError } from "../../components/adminUi";
import { ErrorNote, SectionTitle } from "../../components/ui";
import type { Key } from "../../i18n/core";
import { useT } from "../../i18n/react";

function Services({ services }: { services: ServiceCheck[] }) {
  const t = useT();
  return (
    <ul className="m-0 max-w-3xl list-none p-0" aria-label={t("settings.deviceAlerts.table")}>
      {services.map((s) => (
        <li key={s.service} className="border-b border-hair py-2">
          <span className="block font-semibold">{t(`settings.deviceAlerts.service.${s.service}` as Key)}</span>
          <span className={s.result === "ok" ? "text-muted" : "text-danger"}>
            {s.result === "ok"
              ? t("settings.deviceAlerts.reached")
              : t("settings.deviceAlerts.blocked", { host: s.host })}
          </span>
        </li>
      ))}
    </ul>
  );
}

/** Chi amministra accende gli avvisi a Regia chiusa e prova se il server raggiunge i servizi dei browser. */
export function DeviceAlertsSetting() {
  const t = useT();
  const qc = useQueryClient();
  const setting = useQuery({ queryKey: ["browser-notifications"], queryFn: devicesApi.setting });
  const save = useMutation({
    mutationFn: devicesApi.setSetting,
    onSuccess: (s) => {
      qc.setQueryData(["browser-notifications"], s);
      void qc.invalidateQueries({ queryKey: ["me", "devices"] });
    },
  });
  const check = useMutation({ mutationFn: devicesApi.check });
  if (!setting.data) return <ErrorNote error={setting.error} />;
  const { enabled, people } = setting.data;
  return (
    <section className="flex flex-col gap-3" data-testid="device-alerts-setting">
      <SectionTitle>{t("settings.deviceAlerts.title")}</SectionTitle>
      <p className="m-0 max-w-3xl text-muted">
        {t("settings.deviceAlerts.text")} {t("settings.deviceAlerts.privacy")}
      </p>
      <p className="m-0">
        <strong className="font-semibold">
          {t(enabled ? "settings.deviceAlerts.on" : "settings.deviceAlerts.off")}
        </strong>
        {enabled &&
          ` ${people ? t("settings.deviceAlerts.people", { count: people }) : t("settings.deviceAlerts.nobody")}`}
      </p>
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className={enabled ? "btn" : "btn btn-primary"}
          disabled={save.isPending}
          onClick={() => save.mutate(!enabled)}
        >
          {t(enabled ? "settings.deviceAlerts.turnOff" : "settings.deviceAlerts.turnOn")}
        </button>
        <button type="button" className="btn" disabled={check.isPending} onClick={() => check.mutate()}>
          {t(check.isPending ? "settings.deviceAlerts.checking" : "settings.deviceAlerts.check")}
        </button>
      </div>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("settings.deviceAlerts.checkHint")}</p>
      {check.data && <Services services={check.data.services} />}
      <MutError errors={[save.error, check.error]} />
    </section>
  );
}
