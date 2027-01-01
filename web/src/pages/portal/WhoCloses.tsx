// Impostazione del demand: la chiusura di un progetto che ha una richiesta la decide il business, o chi guida il progetto.
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { returnApi, returnKeys, type DemandSettings } from "../../api/sendbackApi";

export function WhoCloses({ settings }: { settings: DemandSettings }) {
  const t = useT();
  const qc = useQueryClient();
  const save = useMutation({
    mutationFn: (on: boolean) => returnApi.saveBusinessCloses(on),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: returnKeys.settings });
      await qc.invalidateQueries({ queryKey: ["ritorno-progetto"] });
    },
  });
  return (
    <section
      className="flex max-w-2xl flex-col gap-2"
      aria-label={t("sendback.settings.closes.title")}
      data-testid="chi-chiude-impostazione"
    >
      <SectionTitle>{t("sendback.settings.closes.title")}</SectionTitle>
      <label className="flex items-start gap-2">
        <input
          type="checkbox"
          className="mt-1 size-4 accent-[var(--accent)]"
          checked={settings.business_closes}
          disabled={save.isPending}
          onChange={(e) => save.mutate(e.target.checked)}
          data-testid="chi-chiude-scelta"
        />
        <span>{t("sendback.settings.closes.check")}</span>
      </label>
      <p className="m-0 text-[12.5px] text-muted">{t("sendback.settings.closes.help")}</p>
      {save.isSuccess && (
        <p role="status" className="m-0 text-[12.5px] font-semibold text-ok">
          {t("sendback.settings.closes.saved")}
        </p>
      )}
      <ErrorNote error={save.error} />
    </section>
  );
}
