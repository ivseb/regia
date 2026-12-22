import type { ModuleKey } from "../../modules";
import type { ModelKey } from "../../api/setupApi";

export const goals = [
  "discovery",
  "demand",
  "projects",
  "work",
  "knowledge",
  "architecture",
  "devsecops",
  "grc",
  "testing",
  "continuity",
] as const satisfies readonly ModuleKey[];
export const profile = {
  sector: ["general", "finance", "public", "tech"],
  size: ["small", "medium", "large"],
  level: ["basic", "company", "regulated"],
  access: ["local", "oidc", "scim", "mixed"],
} as const;
export type Plan = { [K in keyof typeof profile]: (typeof profile)[K][number] } & {
  step: number;
  modules: ModuleKey[];
};
export type LaunchDraft = {
  revision: number;
  plan: Plan;
  oidc: boolean;
  local: boolean;
  mail: boolean;
  https: boolean;
};

export function suggest(p: Plan): ModuleKey[] {
  const items = new Set<ModuleKey>(p.sector === "tech" ? ["work", "knowledge", "devsecops"] : ["demand"]);
  if (p.level !== "basic" || p.size !== "small")
    for (const k of ["projects", "work", "knowledge"] as const) items.add(k);
  if (p.level === "regulated" || p.sector === "finance" || p.sector === "public") items.add("grc");
  if (p.level === "regulated")
    for (const k of ["demand", "projects", "architecture", "testing", "devsecops", "knowledge", "work"] as const)
      items.add(k);
  return goals.filter((k) => items.has(k));
}
export function template(p: Plan): ModelKey | undefined {
  if (!p.modules.includes("demand")) return;
  if (p.sector === "finance" && p.modules.includes("grc")) return "bank_insurance";
  if (!p.modules.includes("projects")) return;
  if (p.level === "regulated") return "regulated_sdlc";
  return p.level === "basic" ? "lean_demand" : "demand_project";
}
export function toggleGoal(items: ModuleKey[], k: ModuleKey) {
  const next = new Set(items);
  if (next.has(k)) next.delete(k);
  else next.add(k);
  if (next.has("continuity")) next.add("architecture");
  return goals.filter((x) => next.has(x));
}
