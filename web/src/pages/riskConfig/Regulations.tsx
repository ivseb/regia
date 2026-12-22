// «A quali norme è soggetta l'organizzazione»: la scelta che decide se in Regia compare DORA.
import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { regulationsApi } from "../../lib/regulations";
import { useT } from "../../i18n/react";

export function RegulationsEditor() {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["norme"], queryFn: regulationsApi.get });
  const [dora, setDora] = useState(false);
  useEffect(() => {
    if (q.data) setDora(q.data.dora);
  }, [q.data]);
  const save = useMutation({ mutationFn: () => regulationsApi.save(dora), onSuccess: () => qc.invalidateQueries() });
  if (!q.data) return q.error ? <ErrorNote error={q.error} /> : null;
  const canEdit = q.data.can_edit;
  const changed = dora !== q.data.dora;
  return (
    <section className="flex max-w-3xl flex-col gap-2" aria-label={t("risks.norme.titolo")}>
      <SectionTitle>{t("risks.norme.titolo")}</SectionTitle>
      <p className="m-0 text-muted">{t("risks.norme.intro")}</p>
      <label className="flex items-baseline gap-2">
        <input type="checkbox" checked={dora} disabled={!canEdit} onChange={(e) => setDora(e.target.checked)} />
        <span className="font-semibold">{t("risks.norme.dora.label")}</span>
      </label>
      <p className="m-0 text-[13px] text-muted">{t("risks.norme.dora.aiuto")}</p>
      {!canEdit && <p className="m-0 text-[13px] text-muted">{t("risks.norme.soloAdmin")}</p>}
      {canEdit && (
        <div className="flex items-center gap-3">
          <button className="btn btn-primary" disabled={!changed || save.isPending} onClick={() => save.mutate()}>
            {t("risks.norme.salva")}
          </button>
          {save.isSuccess && !changed && (
            <span role="status" className="text-[13px] text-muted">
              {t("risks.norme.salvata")}
            </span>
          )}
        </div>
      )}
      {save.error && <ErrorNote error={save.error} />}
    </section>
  );
}
