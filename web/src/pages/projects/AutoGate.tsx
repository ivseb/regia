// Il cancello di una fase che non chiede firme: al posto di «chi decide» si legge che cosa manca perché si apra da
// solo. Il pulsante «Controlla ora» c'è solo quando serve una persona: la fase è vuota, oppure il cancello è pronto
// e non si è ancora aperto (la regola è cambiata a progetto in corso).
import { useState } from "react";
import { projectsApi, type Phase } from "../../api/projectsApi";
import { useT } from "../../i18n/react";
import { AskError, GateDocuments } from "./GateDocuments";
import type { Run } from "./PhaseControls";

/** Che cosa aspetta il cancello, in parole; con i documenti che mancano. */
export function AutoGateText({ phase, after }: { phase: Phase; after?: string }) {
  const t = useT();
  const gate = phase.auto_gate;
  if (!gate) return null;
  const missing = gate.missing ?? [];
  switch (gate.waits) {
    case "documents":
      return (
        <span className="flex flex-col gap-0.5" data-testid="auto-gate-documents">
          <span>{t("projects.autoGate.documents", { count: missing.length })}</span>
          <GateDocuments items={missing} />
        </span>
      );
    case "previous":
      return <span>{t("projects.autoGate.previous", { name: after ?? "" })}</span>;
    case "work":
      return <span>{t("projects.autoGate.work")}</span>;
    case "check":
      return <span>{t("projects.autoGate.check")}</span>;
    default:
      return (
        <span>{t(phase.gate_status === "rejected" ? "projects.autoGate.wasRejected" : "projects.autoGate.ready")}</span>
      );
  }
}

export function AutoGateLine({
  phase,
  canEdit,
  run,
  busy,
  after,
}: {
  phase: Phase;
  canEdit: boolean;
  run: Run;
  busy: boolean;
  after?: string;
}) {
  const t = useT();
  const [err, setErr] = useState<unknown>(null);
  const waits = phase.auto_gate?.waits;
  const canCheck = canEdit && !phase.no_mandate && (waits === "check" || waits === "nothing");
  const check = () =>
    run(async () => {
      setErr(null);
      try {
        await projectsApi.requestGate(phase.id);
      } catch (e) {
        setErr(e);
      }
    });
  return (
    <span className="flex flex-col gap-1.5 text-[12.5px]" data-gate={phase.gate_status} data-testid="auto-gate">
      <span className="flex flex-wrap items-baseline gap-x-1.5">
        <span className="font-semibold text-fg">{t("projects.fasi.gate.label")}:</span>
        <AutoGateText phase={phase} after={after} />
      </span>
      {canCheck && (
        <button type="button" className="btn self-start py-1.5" disabled={busy} onClick={check}>
          {t("projects.autoGate.checkNow")}
        </button>
      )}
      {err != null && <AskError error={err} />}
    </span>
  );
}
