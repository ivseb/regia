// Parametri della regola «Finestra di rilascio» legati al change, nel riepilogo «Cosa cambia».
import type { Source } from "../types";

export default {
  "settings.gate.param.k.use_change_window": "vale la finestra del change",
  "settings.gate.param.k.emergency_ignores_window": "le emergenze ignorano la finestra",
  "settings.gate.param.k.emergency_ignores_blackout": "le emergenze ignorano i blocchi",
} satisfies Source;
