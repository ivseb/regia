import { useSyncExternalStore } from "react";
import { SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { currentInstallWay, install, onInstallChange } from "../../lib/installApp";

/** Profilo, sezione «Regia come applicazione»: c'è solo dove si può installare e non lo è già. */
export function InstallSection() {
  const t = useT();
  const way = useSyncExternalStore(onInstallChange, currentInstallWay);
  if (way === "none") return null;
  return (
    <section className="flex flex-col gap-2" data-testid="profile-install">
      <SectionTitle>{t("profile.install.title")}</SectionTitle>
      <p className="m-0 max-w-[640px] text-muted">{t("profile.install.text")}</p>
      {way === "prompt" ? (
        <button type="button" className="btn self-start" onClick={() => void install()}>
          {t("profile.install.button")}
        </button>
      ) : (
        <p className="m-0 max-w-[640px] font-semibold">{t(`profile.install.${way}`)}</p>
      )}
    </section>
  );
}
