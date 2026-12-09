// Parameters of the “Release window” rule about changes, in the “What changes” summary.
import type { Translation } from "../types";
import type it from "../it/configurazione-gate-change";

export default {
  "configurazione.gate.param.k.use_change_window": "the change's window applies",
  "configurazione.gate.param.k.emergency_ignores_window": "emergencies ignore the window",
  "configurazione.gate.param.k.emergency_ignores_blackout": "emergencies ignore freezes",
} satisfies Translation<typeof it>;
