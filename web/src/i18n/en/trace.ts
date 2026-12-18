// Traduzione inglese di it/trace.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "trace.title": "Reconcile impacts and work",
  "trace.help":
    "Each package contributes to totals once. Impact estimates stay in the request. Additional links identify which work covers each impact.",
  "trace.origin": "Origin",
  "trace.hypothesis": "Excluded or awaiting review",
  "trace.work": "{n} packages · {d} days estimated · {h} hours logged",
  "trace.money": "Package estimates {estimate} · recorded costs {actual}",
  "trace.missing": "Estimates missing on {n} packages",
  "trace.empty": "No visible impacts on the linked requests.",
  "trace.assign": "Link a package",
  "trace.choose": "Choose a package",
  "trace.remove": "Unlink {key}",
  "trace.none": "No linked package",
} satisfies Source;
