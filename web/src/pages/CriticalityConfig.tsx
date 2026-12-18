// Configurazione → Applicazioni: i nomi della criticità scelti dall'azienda (internal/api/criticality.go,
// docs/campi.md). I quattro valori di sistema restano quelli che usano i tempi di correzione delle
// vulnerabilità e le regole; qui cambia solo come si chiamano a schermo («Tier 1», «Tier 2»…). Un nome vuoto
// lascia il nome di sistema. Serve architecture.write o tenant.admin.
import { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../api";
import { CRITICALITY_VALUES, criticalityApi, setCriticalityLabels } from "../criticality";
import { PageHeader } from "../shell";
import { ErrorNote, Loading, SectionTitle, useInvioUnico } from "../ui";
import { useT } from "../i18n/react";

export function CriticalityConfig() {
  const t = useT();
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ["criticality-labels"], queryFn: criticalityApi.labels });
  const [draft, setDraft] = useState<Record<string, string>>({});
  useEffect(() => {
    if (list.data) setDraft(Object.fromEntries(list.data.items.map((i) => [i.value, i.label])));
  }, [list.data]);
  const save = useInvioUnico({
    mutationFn: () =>
      criticalityApi.save(CRITICALITY_VALUES.map((v) => ({ value: v, label: (draft[v] ?? "").trim() }))),
    onSuccess: (r) => {
      setCriticalityLabels(r.items);
      qc.setQueryData(["criticality-labels"], r);
    },
  });
  const system = (v: string) => {
    const n = t(`common.criticality.${v}` as "common.criticality.low");
    return n.charAt(0).toUpperCase() + n.slice(1);
  };
  const changed = list.data ? list.data.items.some((i) => (draft[i.value] ?? "").trim() !== i.label) : false;
  return (
    <>
      <PageHeader
        path={t("configurazione.criticita.path")}
        title={t("configurazione.criticita.title")}
        aiuto={t("configurazione.criticita.intro")}
      />
      <div className="flex max-w-2xl flex-col gap-4 px-4 pb-12 md:px-7">
        {list.isLoading && <Loading />}
        {list.error instanceof ApiError && list.error.status === 403 && (
          <p className="m-0 text-muted">{t("configurazione.criticita.forbidden")}</p>
        )}
        {list.data && (
          <form
            className="flex flex-col gap-4"
            onSubmit={(e) => {
              e.preventDefault();
              save.mutate();
            }}
          >
            <SectionTitle>{t("configurazione.criticita.names")}</SectionTitle>
            <div className="flex flex-col">
              {[...CRITICALITY_VALUES].reverse().map((v) => (
                <label
                  key={v}
                  className="grid grid-cols-1 items-center gap-x-4 gap-y-1 border-b border-hair py-2 sm:grid-cols-[minmax(0,12rem)_minmax(0,1fr)]"
                >
                  <span className="flex flex-col">
                    <span className="font-semibold">{system(v)}</span>
                    <span className="text-[12px] text-muted">{t("configurazione.criticita.systemValue")}</span>
                  </span>
                  <input
                    className="field"
                    maxLength={60}
                    value={draft[v] ?? ""}
                    placeholder={system(v)}
                    aria-label={t("configurazione.criticita.nameFor", { name: system(v) })}
                    onChange={(e) => setDraft((d) => ({ ...d, [v]: e.target.value }))}
                  />
                </label>
              ))}
            </div>
            <p className="m-0 text-[12.5px] text-muted">{t("configurazione.criticita.hint")}</p>
            <ErrorNote error={save.error} />
            <div className="flex flex-wrap items-center gap-2">
              <button className="btn btn-primary" disabled={save.isPending || !changed}>
                {t("configurazione.common.salva")}
              </button>
              {save.isSuccess && !changed && (
                <span role="status" className="text-[12.5px] text-ok">
                  {t("configurazione.criticita.saved")}
                </span>
              )}
            </div>
          </form>
        )}
      </div>
    </>
  );
}
