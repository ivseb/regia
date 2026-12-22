// Impostazione del demand: dopo l'ingresso in portafoglio la richiesta non si modifica più, tranne il budget.
// È una scelta dell'organizzazione, spenta di partenza; il modello «Dal demand al progetto» la accende.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { returnApi, returnKeys, type DemandSettings } from "../../api/sendbackApi";

export function StalledRequest({ settings }: { settings: DemandSettings }) {
  const t = useT();
  const qc = useQueryClient();
  const [saved, setSaved] = useState(false);
  const save = useMutation({
    mutationFn: (on: boolean) => returnApi.saveFreeze(on),
    onSuccess: async () => {
      setSaved(true);
      await qc.invalidateQueries({ queryKey: returnKeys.settings });
      await qc.invalidateQueries({ queryKey: ["element"] });
    },
  });
  return (
    <section
      className="flex max-w-2xl flex-col gap-2"
      aria-label={t("requests.ferma.setting.title")}
      data-testid="richiesta-ferma-impostazione"
    >
      <SectionTitle>{t("requests.ferma.setting.title")}</SectionTitle>
      <label className="flex items-start gap-2">
        <input
          type="checkbox"
          className="mt-1 size-4 accent-[var(--accent)]"
          checked={settings.freeze_after_portfolio}
          disabled={save.isPending}
          onChange={(e) => {
            setSaved(false);
            save.mutate(e.target.checked);
          }}
          data-testid="richiesta-ferma-scelta"
        />
        <span>{t("requests.ferma.setting.check")}</span>
      </label>
      <p className="m-0 text-[12.5px] text-muted">{t("requests.ferma.setting.help")}</p>
      {saved && (
        <p role="status" className="m-0 text-[12.5px] font-semibold text-ok">
          {t("requests.ferma.setting.saved")}
        </p>
      )}
      <ErrorNote error={save.error} />
    </section>
  );
}
