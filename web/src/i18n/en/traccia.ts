import type { Source } from "../types";

export default {
  "traccia.title": "Reconcile impacts and work",
  "traccia.help":
    "Each package contributes to totals once. Impact estimates stay in the request. Additional links identify which work covers each impact.",
  "traccia.origin": "Origin",
  "traccia.hypothesis": "Excluded or awaiting review",
  "traccia.work": "{n} packages · {d} days estimated · {h} hours logged",
  "traccia.money": "Package estimates {estimate} · recorded costs {actual}",
  "traccia.missing": "Estimates missing on {n} packages",
  "traccia.empty": "No visible impacts on the linked requests.",
  "traccia.assign": "Link a package",
  "traccia.choose": "Choose a package",
  "traccia.remove": "Unlink {key}",
  "traccia.none": "No linked package",
} satisfies Source;
