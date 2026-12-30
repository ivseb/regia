import { AiMark } from "../../components/AiMark";
// Analisi all'invio della richiesta nella scheda Analisi (internal/ai/submit.go): la categoria di
// rischio proposta, da accettare (il valore entra nel campo «categoria_rischio») o scartare, e il
// rimando alle applicazioni proposte all'invio, che stanno fra gli impatti proposti. Compare solo a
// chi fa l'analisi della richiesta (can_edit), mentre gira o se lascia qualcosa da decidere; il richiedente del
// portale non la vede.
import { useEffect, useRef } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { impactsAiApi, type AIIntake } from "../../api/impactsAiApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";

function reasonOf(t: ReturnType<typeof useT>, code: string): string {
  if (code.startsWith("ai.budget")) return t("ai.intake.reason.budget");
  if (code === "ai.not_configured" || code === "ai.disabled") return t("ai.intake.reason.model");
  return t("ai.intake.reason.other", { code });
}

export function AiSubmitAnalysis({
  request,
  canEdit,
  onChanged,
}: {
  request: string;
  canEdit: boolean;
  onChanged: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const qk = ["ai-intake", request];
  const q = useQuery({
    queryKey: qk,
    queryFn: () => impactsAiApi.intake(request),
    enabled: canEdit,
    retry: false,
    // Finché l'analisi è in corso si ricontrolla: le proposte arrivano da sole.
    refetchInterval: (query) => (query.state.data?.analysis?.state === "running" ? 2000 : false),
  });
  const state = q.data?.analysis?.state;
  const prev = useRef(state);
  useEffect(() => {
    if (prev.current === "running" && state === "done") qc.invalidateQueries({ queryKey: ["ai-impacts", request] });
    prev.current = state;
  }, [state, qc, request]);
  const decide = useMutation({
    mutationFn: (accept: boolean) => impactsAiApi.decideRisk(request, accept),
    onSuccess: (r, accept) => {
      qc.setQueryData(qk, r);
      if (accept) onChanged();
    },
  });
  const a = q.data?.analysis;
  if (!canEdit || !a) return null;
  // Finita l'analisi il riquadro serve solo se c'è una proposta da decidere o qualcosa è andato storto.
  const failed =
    (!a.risk && !["ok", "no_field", "already_set"].includes(a.risk_outcome ?? "")) ||
    !["ok", "off"].includes(a.impacts_outcome ?? "");
  const pending = a.risk?.status === "proposed" || (a.impacts_outcome === "ok" && a.open > 0);
  if (a.state !== "running" && !failed && !pending && !decide.isSuccess) return null;
  return (
    <section
      className="flex flex-col gap-2 border border-hair p-3"
      aria-labelledby="analisi-invio"
      data-testid="analisi-invio"
    >
      <h3 id="analisi-invio" className="label m-0">
        <AiMark busy={a.state === "running"} /> {t("ai.intake.title")}
      </h3>
      {a.state === "running" ? (
        <p className="m-0 text-muted" role="status">
          {t("ai.intake.running")}
        </p>
      ) : (
        <>
          <Risk a={a} busy={decide.isPending} onDecide={(accept) => decide.mutate(accept)} />
          <ErrorNote error={decide.error} />
          <Impacts a={a} />
        </>
      )}
      <ErrorNote error={q.error} />
    </section>
  );
}

function Risk({ a, busy, onDecide }: { a: AIIntake; busy: boolean; onDecide: (accept: boolean) => void }) {
  const t = useT();
  const r = a.risk;
  if (!r) {
    const out = a.risk_outcome ?? "";
    if (["ok", "no_field", "already_set"].includes(out)) return null;
    return <p className="m-0 text-[13px] text-muted">{t("ai.intake.riskError", { reason: reasonOf(t, out) })}</p>;
  }
  return (
    <div className="flex flex-col gap-1" data-testid="categoria-rischio-invio">
      <span className="text-[12.5px] text-muted">{t("ai.intake.riskLabel", { field: r.field_name })}</span>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <span className="min-w-0 flex-1 basis-48 [overflow-wrap:anywhere]">
          <span className="font-semibold">{r.value}</span>
          {r.reason && <span className="block text-[12.5px] text-muted">{r.reason}</span>}
          {r.status === "proposed" && r.current && r.current !== r.value && (
            <span className="block text-[12.5px] text-muted">{t("ai.intake.current", { value: r.current })}</span>
          )}
        </span>
        {r.status === "proposed" ? (
          <span className="flex gap-2">
            <button
              type="button"
              className="btn btn-primary touch-44 py-1.5"
              disabled={busy}
              aria-label={t("ai.intake.acceptRisk", { value: r.value, field: r.field_name })}
              onClick={() => onDecide(true)}
            >
              {t("ai.intake.accept")}
            </button>
            <button
              type="button"
              className="btn touch-44 py-1.5"
              disabled={busy}
              aria-label={t("ai.intake.discardRisk", { value: r.value, field: r.field_name })}
              onClick={() => onDecide(false)}
            >
              {t("ai.intake.discard")}
            </button>
          </span>
        ) : (
          <span role="status" className={`text-[12.5px] ${r.status === "accepted" ? "text-ok" : "text-muted"}`}>
            {r.status === "accepted" ? t("ai.intake.accepted") : t("ai.intake.discarded")}
          </span>
        )}
      </div>
    </div>
  );
}

function Impacts({ a }: { a: AIIntake }) {
  const t = useT();
  const out = a.impacts_outcome ?? "";
  if (out === "off") return null;
  if (out !== "ok")
    return <p className="m-0 text-[13px] text-muted">{t("ai.intake.impactsError", { reason: reasonOf(t, out) })}</p>;
  if (a.open === 0) return null;
  return (
    <p className="m-0 text-[13px]">
      {t("ai.intake.impacts", { count: a.open })}{" "}
      <a href="#impatti-proposti" className="touch-44 inline-flex items-center text-accent">
        {t("ai.intake.goImpacts")}
      </a>
    </p>
  );
}
