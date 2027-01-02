// Parti senza schermo del racconto di «Inizia da qui», provate con `pnpm test` (web/test/setup-story.test.ts).
import type { ItemKind, SetupItem } from "../../api/setupApi.ts";
import type { Approver, Rule } from "../../api/whoApprovesApi.ts";
import { noStepsText, stepNames, thresholdLabel, type Fmt } from "../whoApproves/model.ts";

export type Case = { when: string; steps: string[] };

/** Chi firma, caso per caso. Se le firme sono sempre le stesse resta un caso solo, senza condizione. */
export function approvalCases(rules: Rule[], fmt: Fmt, nameOf: (a: Approver) => string): Case[] {
  const cases = rules.map((r, i) => ({
    when: thresholdLabel(rules, i, fmt),
    steps: r.automatic
      ? [noStepsText(r, fmt.say)]
      : stepNames(r.steps, nameOf).map((names) => names.join(fmt.say("whoApproves.approva.e"))),
  }));
  const same = cases.every((c) => c.steps.join("\n") === cases[0].steps.join("\n"));
  return same && cases.length > 0 ? [{ when: "", steps: cases[0].steps }] : cases;
}

export const TOPICS = [
  "request",
  "project",
  "release",
  "risk",
  "rules",
  "people",
  "work",
  "architecture",
  "documents",
  "parts",
  "other",
] as const;
export type Topic = (typeof TOPICS)[number];

const BY_KIND: Partial<Record<ItemKind, Topic>> = {
  module: "parts",
  body: "people",
  unit: "people",
  team: "people",
  catalog: "rules",
  waiver_class: "rules",
  gate_rule: "release",
  change_model: "release",
  plan_template: "project",
  document_plan: "project",
  review_type: "project",
  board: "work",
  work_space: "work",
  space: "documents",
};

// L'inizio della chiave di tipi e processi dice di che cosa parlano; il primo che corrisponde vince.
const BY_KEY: [RegExp, Topic][] = [
  [/^(change_request|project|program|work_package|plan_|milestone|deliverable|progress_claim)/, "project"],
  [/^(change|release)/, "release"],
  [/^(business_request|demand|impact)/, "request"],
  [/^(risk|incident|ict_provider|problem)/, "risk"],
  [/^(control|requirement|exception|bia|resilience_test|security_test|review)/, "rules"],
  [/^(application|logical_asset|capability|service)/, "architecture"],
  [/^page/, "documents"],
  [/^(task|bug|story|epic|sprint|idea|feature|test_case)/, "work"],
];

/** Di che cosa parla una voce dell'elenco completo. `fields` dice i nomi dei campi di ogni argomento. */
export function topicOf(it: SetupItem, fields: Partial<Record<Topic, string[]>>): Topic {
  const fixed = BY_KIND[it.kind];
  if (fixed) return fixed;
  if (it.kind === "field") return TOPICS.find((t) => fields[t]?.includes(it.name)) ?? "other";
  if (it.kind === "type" || it.kind === "process" || it.kind === "version")
    return BY_KEY.find(([re]) => re.test(it.key))?.[1] ?? "other";
  return "other";
}
