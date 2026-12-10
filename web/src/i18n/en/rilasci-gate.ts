import type { Translation } from "../types";
import type it from "../it/rilasci-gate";

export default {
  "rilasci.gate.bloccato": "Blocked by the production gate: why",
  "rilasci.gate.in": "in {env}",
  "rilasci.gate.modo": "gate in \"{mode}\" mode",
  "rilasci.gate.chiediOverride": "Request an override in the gate panel",
  "rilasci.gate.apriPannello": "Open the gate panel",
  "rilasci.gate.apriRegola": "The {env} gate rules",
  "rilasci.gate.avanti": "Went ahead without the gate's full go-ahead",
  "rilasci.gate.qualcuno": "someone",
  "rilasci.gate.il": "on {when}",
  "rilasci.gate.chi.override": "an override requested by {by} and approved by {approvato} {when}.",
  "rilasci.gate.chi.motivo": "Reason: \"{reason}\"",
  "rilasci.gate.chi.warn": "the {env} gate is in warning mode: it reports but does not block. The gate configuration decided it; nobody had to accept.",
  "rilasci.gate.chi.ignored": "the gate had said no and the pipeline installed anyway {when}. No override was approved.",
  "rilasci.gate.chi.noDecision": "the pipeline installed in {env} without asking the gate: nobody decided to go ahead.",
  "rilasci.gate.tag": "blocked by the gate",
  "rilasci.gate.sintesi": { zero: "No unmet rules.", one: "{count} unmet rule.", other: "{count} unmet rules." },
  "rilasci.gate.tuttiMotivi": "All reasons ({count})",
  "rilasci.gate.menoMotivi": "Show fewer reasons",
} satisfies Translation<typeof it>;
