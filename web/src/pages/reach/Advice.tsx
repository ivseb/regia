// Il consiglio dell'AI su un'applicazione, solo quando lo si chiede: una chiamata breve. Con l'AI spenta non c'è.
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Markdown } from "../../components/markdown";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { reachApi } from "../../api/reachApi";
import { useAdviceReady } from "./data";

export function Advice({ application }: { application: string }) {
  const t = useT();
  const qc = useQueryClient();
  const ready = useAdviceReady();
  const run = useMutation({
    mutationFn: () => reachApi.advice(application),
    onSuccess: (r) => qc.setQueryData(["ai-status"], r.status),
  });
  if (!ready && !run.data) return null;
  if (!run.data)
    return (
      <div className="flex flex-wrap items-center gap-3">
        <button type="button" className="btn" disabled={run.isPending} onClick={() => run.mutate()}>
          {t("reach.ai.ask")}
        </button>
        {run.isPending && (
          <span role="status" className="text-muted">
            {t("reach.ai.wait")}
          </span>
        )}
        <ErrorNote error={run.error} />
      </div>
    );
  return (
    <section className="flex flex-col gap-2 border border-hair p-3" aria-label={t("reach.ai.title")}>
      <Markdown text={run.data.text || t("reach.ai.none")} links={false} />
      <span className="text-[12.5px] text-muted">{t("reach.ai.note")}</span>
    </section>
  );
}
