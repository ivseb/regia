// Che cosa cambia nell'applicazione proposta: l'elenco delle modifiche da fare. Lo scrive l'AI quando qualcuno lo chiede, o
// una persona; creando l'impatto diventa la sua nota.
import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { impactsAiApi, type AIImpactProposal, type AIImpactProposals } from "../../api/impactsAiApi";
import { AiMark } from "../../components/AiMark";
import { Markdown } from "../../components/markdown";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";

export function ImpactChanges({
  request,
  p,
  canAsk,
  onSaved,
}: {
  request: string;
  p: AIImpactProposal;
  /** L'AI è pronta a scriverlo. */
  canAsk: boolean;
  onSaved: (r: AIImpactProposals) => void;
}) {
  const t = useT();
  const [draft, setDraft] = useState<string>();
  const ask = useMutation({ mutationFn: () => impactsAiApi.describe(request, p.id), onSuccess: onSaved });
  const save = useMutation({
    mutationFn: () => impactsAiApi.writeChanges(request, p.id, draft ?? ""),
    onSuccess: (r) => {
      setDraft(undefined);
      onSaved(r);
    },
  });
  const named = { app: p.application };
  if (draft !== undefined)
    return (
      <form
        className="flex max-w-2xl flex-col gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <label className="flex flex-col gap-1">
          <span className="label">{t("ai.impacts.changes.title")}</span>
          <textarea
            className="field min-h-28"
            value={draft}
            maxLength={4000}
            onChange={(e) => setDraft(e.target.value)}
          />
        </label>
        <ErrorNote error={save.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary py-1.5" disabled={save.isPending}>
            {t("ai.impacts.changes.save")}
          </button>
          <button type="button" className="btn py-1.5" onClick={() => setDraft(undefined)}>
            {t("ai.impacts.changes.cancel")}
          </button>
        </div>
      </form>
    );
  // La risposta senza un elenco: la richiesta non dice che cosa cambia.
  const silent = ask.isSuccess && !p.changes;
  return (
    <div className="flex flex-col gap-1" data-testid="impact-changes">
      <span className="text-[13px] font-semibold">{t("ai.impacts.changes.title")}</span>
      {p.changes ? <Markdown text={p.changes} /> : p.reason && <p className="m-0 text-[13px]">{p.reason}</p>}
      {ask.isPending && (
        <p className="m-0 text-[12.5px] text-muted" role="status">
          {t("ai.impacts.changes.working")}
        </p>
      )}
      {silent && (
        <p className="m-0 text-[12.5px] text-muted" role="status">
          {t("ai.impacts.changes.silent")}
        </p>
      )}
      <ErrorNote error={ask.error} />
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[13px]">
        {canAsk && (
          <span className="inline-flex items-center gap-1">
            <AiMark busy={ask.isPending} />
            <button
              type="button"
              className="text-accent underline"
              aria-label={t(p.changes ? "ai.impacts.changes.againNamed" : "ai.impacts.changes.askNamed", named)}
              disabled={ask.isPending}
              onClick={() => ask.mutate()}
            >
              {t(p.changes ? "ai.impacts.changes.again" : "ai.impacts.changes.ask")}
            </button>
          </span>
        )}
        <button
          type="button"
          className="text-accent underline"
          aria-label={t("ai.impacts.changes.editNamed", named)}
          disabled={ask.isPending}
          onClick={() => setDraft(p.changes || (p.reason && `- ${p.reason}`))}
        >
          {t("ai.impacts.changes.edit")}
        </button>
      </div>
    </div>
  );
}
