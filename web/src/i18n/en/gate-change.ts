// Release gate, “Release window” rule: change window, emergencies and shared freezes (pages/GateConfig.tsx, WindowFields).
import type { Translation } from "../types";
import type it from "../it/gate-change";

export default {
  "gate.window.sharedBlackouts": "Freezes that apply to several environments are managed from the change calendar.",
  "gate.window.openCalendar": "Open the calendar",
  "gate.window.changeLegend": "Authorized changes",
  "gate.window.useChangeWindow":
    "An authorized change can release inside its own window, even outside the days and hours above, and not outside its window",
  "gate.window.emergencyWindow": "An authorized emergency change can release at any time",
  "gate.window.emergencyBlackout": "An authorized emergency change can release even during a freeze",
  "gate.window.changeHelp":
    "A change's window is the one its owner set on the change. A standard change without a window of its own follows its model's window, if the model has one. Freezes are stronger than the window, except for emergencies if you allow it here.",
} satisfies Translation<typeof it>;
