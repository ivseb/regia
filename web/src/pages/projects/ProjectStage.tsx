// Testata del progetto: la fase del piano in cui si è. Le fasi del piano sono quelle che il
// processo regolato governa: «Sviluppo, 4 di 7» con il suo cancello e chi decide. Lo stato del ciclo di vita
// («In pianificazione») resta un'etichetta, accanto, e «Avvia l'esecuzione» un'azione secondaria.
import { usePiano } from "./AreasWork";
import { type Phase } from "../../api/projectsApi";
import { date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { currentPhase } from "./PhaseControls";
import { BookNext } from "../agenda/ItemAgenda";
import { daysSince } from "../../lib/dates";

export function ProjectStage({
  refKey,
  onPlan,
  highlighted,
}: {
  refKey: string;
  highlighted?: string;
  onPlan: () => void;
}) {
  const t = useT();
  const q = usePiano(refKey);
  const phases = [...(q.data?.phases ?? [])].sort((a, b) => a.ordinal - b.ordinal);
  if (phases.length === 0) return null;
  const cur = currentPhase(phases);
  const idx = cur ? phases.findIndex((p) => p.id === cur.id) : phases.length - 1;
  const shown = cur ?? phases[phases.length - 1];
  return (
    <div className="flex flex-col gap-1.5" data-testid="fase-progetto">
      <span
        role="group"
        aria-label={t("projects.head.barAria", { n: idx + 1, total: phases.length })}
        className="flex gap-0.5"
        aria-hidden="true"
      >
        {phases.map((p, i) => (
          <span
            key={p.id}
            title={p.name}
            className={`h-1.5 flex-1 ${cur === null || i < idx ? "bg-fg" : i === idx ? "bg-accent" : "bg-hair"}`}
          />
        ))}
      </span>
      <p className="m-0 flex flex-wrap items-baseline gap-x-2 gap-y-0.5 text-[13px]">
        <span className="text-muted">{cur ? t("projects.head.phase") : t("projects.head.phaseDone")}</span>
        <span className="font-semibold">{shown.name}</span>
        <span className="font-mono text-[12px] text-muted tabular">
          {t("projects.head.of", { n: idx + 1, total: phases.length })}
        </span>
        {shown.gate_enabled && (highlighted !== shown.name || shown.gate_meeting_at) && (
          <span className="text-[12.5px] text-muted">{gateText(t, shown)}</span>
        )}
        <button type="button" className="ml-auto min-h-6 font-semibold text-accent hover:underline" onClick={onPlan}>
          {t("projects.head.toPlan")}
        </button>
      </p>
      {/* Il cancello aspetta un organo: la sua prossima finestra si prenota qui. */}
      {shown.gate_status === "pending" && shown.gate_body && <BookNext refKey={refKey} organo={shown.gate_body} />}
    </div>
  );
}

function gateText(t: ReturnType<typeof useT>, p: Phase): string {
  if (p.auto_gate) {
    const missing = p.auto_gate.missing?.length ?? 0;
    return missing ? t("projects.autoGate.headMissing", { count: missing }) : t("projects.autoGate.head");
  }
  switch (p.gate_status) {
    case "approved":
      return t("projects.head.gate.approved");
    case "rejected":
      return t("projects.head.gate.rejected");
    case "pending": {
      const who = (p.gate_deciders ?? []).join(", ");
      const since = p.gate_since ? daysSince(p.gate_since) : 0;
      const when = p.gate_meeting_at ? ` · ${t("projects.head.gate.meeting", { date: date(p.gate_meeting_at) })}` : "";
      const head = since > 0 ? t("projects.head.gate.pendingSince", { count: since }) : t("projects.head.gate.pending");
      return `${head}${who ? ` ${t("projects.head.gate.decides", { names: who })}` : ""}${when}`;
    }
    default: {
      // se la politica fa decidere un organo, il suo nome e la prossima seduta, anche prima di chiedere il cancello.
      const sp = p.gate_body || (p.gate_sponsors ?? []).join(", ");
      const next =
        p.gate_body && p.gate_meeting_at
          ? ` · ${t("projects.head.gate.nextMeeting", { date: date(p.gate_meeting_at) })}`
          : "";
      return `${sp ? t("projects.head.gate.openBy", { names: sp }) : t("projects.head.gate.open")}${next}`;
    }
  }
}
