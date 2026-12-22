// L'impostazione dell'organizzazione: l'accesso d'emergenza è spento finché chi amministra non lo accende.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { emergencyApi } from "../../api/emergencyApi";

export function EmergencySetting() {
  const t = useT();
  const qc = useQueryClient();
  const s = useQuery({ queryKey: ["emergency", "settings"], queryFn: emergencyApi.settings });
  const save = useMutation({
    mutationFn: (on: boolean) => emergencyApi.setEnabled(on),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["emergency"] }),
  });
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("access.emergency.setting.title")}</SectionTitle>
      <p className="m-0 text-muted">{t("access.emergency.setting.help", { hours: s.data?.hours ?? 4 })}</p>
      <ErrorNote error={s.error ?? save.error} />
      <label className="flex items-center gap-2">
        <input
          type="checkbox"
          checked={s.data?.enabled ?? false}
          disabled={!s.data || save.isPending}
          onChange={(e) => save.mutate(e.target.checked)}
        />
        {t("access.emergency.setting.on")}
      </label>
    </section>
  );
}
