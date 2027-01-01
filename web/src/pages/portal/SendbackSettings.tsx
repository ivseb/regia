// Impostazioni del demand: la fase in cui la richiesta torna al business quando il progetto dice «così non si
// può» (senza una scelta vale «Da ridecidere» se il processo della richiesta la ha, organizzazioni nuove) e,
// sopra, la richiesta ferma dopo l'ingresso in portafoglio (StalledRequest.tsx) e chi decide di chiudere un progetto (WhoCloses.tsx).
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { returnApi, returnKeys } from "../../api/sendbackApi";
import { StalledRequest } from "./StalledRequest";
import { WhoCloses } from "./WhoCloses";

export function SendbackSettings() {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: returnKeys.settings, queryFn: returnApi.settings });
  const [value, setValue] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: (phase: string) => returnApi.saveSettings(phase),
    onSuccess: async () => {
      setValue(null);
      await qc.invalidateQueries({ queryKey: returnKeys.settings });
      await qc.invalidateQueries({ queryKey: ["ritorno-progetto"] });
    },
  });
  if (!q.data) return <ErrorNote error={q.error} />;
  const d = q.data;
  const current = value ?? d.return_phase;
  return (
    <>
      <StalledRequest settings={d} />
      <WhoCloses settings={d} />
      <section
        className="flex max-w-2xl flex-col gap-2"
        aria-label={t("sendback.settings.title")}
        data-testid="ritorno-impostazione"
      >
        <SectionTitle>{t("sendback.settings.title")}</SectionTitle>
        <p className="m-0 text-[13.5px] text-muted">{t("sendback.settings.intro")}</p>
        <label className="flex max-w-sm flex-col gap-1">
          <span className="label text-muted">{t("sendback.settings.phase")}</span>
          <Select
            className="field"
            value={current}
            onChange={(e) => setValue(e.target.value)}
            data-testid="ritorno-fase"
          >
            <option value="">{t("sendback.settings.default")}</option>
            {d.phases.map((p) => (
              <option key={p} value={p}>
                {p}
              </option>
            ))}
          </Select>
        </label>
        <p className="m-0 text-[13px]" role="status">
          {d.configured
            ? t("sendback.settings.effective", { phase: d.effective_phase })
            : t("sendback.settings.notConfigured")}
        </p>
        <p className="m-0 text-[12.5px] text-muted">{t("sendback.settings.transitions")}</p>
        <ErrorNote error={save.error} />
        <button
          type="button"
          className="btn btn-primary touch-44 self-start"
          disabled={value === null || save.isPending}
          onClick={() => save.mutate(current)}
        >
          {t("sendback.settings.save")}
        </button>
      </section>
    </>
  );
}
