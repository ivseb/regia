// Che cosa resta a metà chiudendo un incarico di audit, che poi non si riapre.
import type { EngControl, Engagement } from "../../api/auditApi.ts";
import { tr } from "../../i18n/core.ts";

export function closingEffects(
  e: Pick<Engagement, "controls" | "reviewed" | "open_requests" | "open_findings">,
  controls: Pick<EngControl, "sample_pending">[],
): string[] {
  const line = (key: Parameters<typeof tr>[0], count: number) => (count > 0 ? [tr(key, { count })] : []);
  return [
    ...line("governance.auditor.close_controls", e.controls - e.reviewed),
    ...line(
      "governance.auditor.close_samples",
      controls.reduce((n, c) => n + c.sample_pending, 0),
    ),
    ...line("governance.auditor.close_requests", e.open_requests),
    ...line("governance.auditor.close_findings", e.open_findings),
    tr("governance.auditor.close_locked"),
  ];
}
