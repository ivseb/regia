// Che cosa si raggiunge da Internet (internal/api/devsecops/devsecops_reach.go): la mappa, ciò che manca per
// disegnarla, le piattaforme su cui girano le applicazioni e le protezioni che stanno davanti.
import { call, q } from "./";
import { queryString } from "../http";
import type { AIStatus } from "./aiApi";
import type { App, Ask } from "./postureApi";
import type { ExposureBlock } from "../components/environments";

export type Priority = "" | "now" | "soon" | "planned";
export type Why =
  | "open"
  | "inside"
  | "reached"
  | "data"
  | "important"
  | "kev"
  | "secret"
  | "shielded"
  | "restricted"
  | "unknown"
  | "unreleased"
  | "internal"
  | "isolated";
export type ReachProblem = {
  cve: string;
  package: string;
  summary: string;
  fixed_in: string;
  kev: boolean;
  open: boolean;
  shielded: boolean;
  due_at: string | null;
  /** Gli ambienti in cui gira; vuoto se sta solo in ciò che si sta costruendo. */
  where: string[];
  /** Non viene dal controllo di una versione: una prova di sicurezza, il codice. */
  loose: boolean;
  /** Un segreto nel codice che funziona ancora. */
  live_secret: boolean;
};
/** Un aggiornamento da fare, o una correzione nel codice se il pacchetto manca. */
export type Fix = {
  package: string;
  /** Il primo problema che chiude; senza pacchetto è l'unico. */
  problem: string;
  to: string;
  text: string;
  closes: number;
  kev: boolean;
  live_secret: boolean;
  where: string[];
  loose: boolean;
};
export type ReachApp = {
  application: App;
  reach: ExposureBlock;
  unknown: boolean;
  environments: string[];
  platforms: string[];
  protections: string[];
  idle: string[];
  data: boolean;
  priority: Priority;
  why: Why[];
  problems: ReachProblem[];
  grave: number;
  due_at: string | null;
  via: string[];
  ask: Ask | null;
  /** Non risulta pubblicata, ma ci si sta lavorando. */
  development: boolean;
  fixes: Fix[];
};
export type ReachNode = ReachApp & { reached: ReachNode[] };
export type ReachBranch = ReachNode & { frees: number; total: number };
export type ReachCounts = {
  now: number;
  soon: number;
  planned: number;
  open: number;
  unknown: number;
  reached: number;
};
export type ReachMap = {
  at: string;
  counts: ReachCounts;
  branches: ReachBranch[];
  others: ReachApp[];
  crossed: ReachApp[];
  healthy: ReachApp[];
  area_options: { id: string; name: string }[];
  supplier_options: string[];
  platforms: string[];
  secures: boolean;
};
export type ReachFilter = { area?: string; supplier?: string; scope?: "all"; platform?: string; mine?: boolean };

export type Undescribed = {
  id: string;
  service: string;
  environment: string;
  production: boolean;
  url: string;
  application_key: string;
  application: string;
  exposure: ExposureBlock;
  odd?: "private_address" | "public_address" | "isolated_called";
};
export type Source = "" | "private" | "network" | "public" | "same" | "card";
export type Group = {
  network: string;
  hosting: string;
  exposure: ExposureBlock;
  exposure_from: Source;
  platform_id: string;
  platform: string;
  platform_from: Source;
  no_exposure: boolean;
  no_platform: boolean;
  sure: boolean;
  items: Undescribed[];
};
/** Ciò che l'ultimo rilascio dice di diverso, uguale per tutte le installazioni elencate. */
export type Difference = {
  key: string;
  changes: { from: ExposureBlock; to: ExposureBlock; gone: boolean }[];
  platform_from: string;
  platform_to: string;
  /** Regia non conosce ancora quel nome: può essere un altro nome della stessa piattaforma. */
  platform_new: boolean;
  /** Il rilascio la dice aperta a Internet, e finora non risultava. */
  opens: boolean;
  items: Undescribed[];
};
export type Missing = {
  groups: Group[];
  differences: Difference[];
  odd: Undescribed[];
  no_exposure: number;
  no_platform: number;
  total: number;
  can_manage: boolean;
};

export const PLATFORM_KINDS = ["openshift", "kubernetes", "vm", "physical", "cloud_service", "saas", "other"] as const;
export const PROVIDERS = ["on_premises", "aws", "azure", "google", "proxmox", "vmware", "supplier", "other"] as const;
export type PlatformInput = {
  name: string;
  kind: (typeof PLATFORM_KINDS)[number];
  provider: "" | (typeof PROVIDERS)[number];
  location: string;
  patched_by: "" | "us" | "provider";
  team_id: string;
  end_of_support: string;
  note: string;
};
export type Platform = PlatformInput & {
  id: string;
  team: string;
  installations: number;
  applications: number;
  open: number;
  /** Gli altri nomi con cui la chiamano le pipeline. */
  aliases: string[];
  /** Nata da un rilascio: nessuno l'ha ancora descritta. */
  from_pipeline: boolean;
};

export const PROTECTION_KINDS = ["waf", "firewall", "access"] as const;
export type ProtectionInput = {
  name: string;
  kind: (typeof PROTECTION_KINDS)[number];
  mode: "block" | "watch";
  team_id: string;
  note: string;
  verify_days: number;
  platforms: string[];
  installations: string[];
};
export type Chosen = { id: string; application: string; service: string; environment: string; url: string };
export type Protection = ProtectionInput & {
  id: string;
  team: string;
  works: boolean;
  /** Vale ancora, ma la prova sta per scadere. */
  soon: boolean;
  state: "" | "watching" | "never" | "expired";
  verified_at: string;
  verified_by: string;
  verified_note: string;
  valid_until: string;
  applications: number;
  blocks: { cve: string; note: string; by: string; at: string }[];
  /** Le installazioni scelte una per una che chi guarda può vedere. */
  chosen: Chosen[];
};
/** Una riga del foglio di calcolo: una cella vuota non cambia niente. */
export type SheetRow = {
  row: number;
  id: string;
  application: string;
  service: string;
  environment: string;
  address: string;
  exposure: string;
  platform: string;
};
export type SheetChange = {
  row: number;
  application: string;
  service: string;
  environment: string;
  address: string;
  exposure_from: ExposureBlock;
  exposure_to: ExposureBlock;
  platform_from: string;
  platform_to: string;
  address_to: string;
};
export type SheetProblem = {
  row: number;
  code: "unknown" | "ambiguous" | "repeated" | "exposure" | "address" | "addresses";
  name: string;
  detail: string;
};
export type SheetPlan = {
  changes: SheetChange[];
  problems: SheetProblem[];
  same: number;
  new_platforms: string[];
  saved: boolean;
};
type List<T> = { items: T[]; can_manage: boolean };

const B = "/devsecops/reach";
type Saved = { id: string };

export const reachApi = {
  map: (f: ReachFilter) => call<ReachMap>("GET", B + queryString(f, "1")),
  missing: (all: boolean) => call<Missing>("GET", `${B}/missing${queryString({ scope: all ? "all" : undefined })}`),
  describe: (installations: string[], exposure: ExposureBlock, platform_id: string) =>
    call<{ count: number }>("POST", `${B}/missing`, { installations, exposure, platform_id }),
  settle: (key: string, installations: string[], answer: "accept" | "same" | "keep") =>
    call<{ count: number }>("POST", `${B}/differences`, {
      key,
      installations,
      accept: answer === "accept",
      same: answer === "same",
    }),
  sheet: () => call<{ items: SheetRow[] }>("GET", `${B}/sheet`),
  fillSheet: (rows: SheetRow[], confirm: boolean) => call<SheetPlan>("POST", `${B}/sheet`, { rows, confirm }),
  platforms: () => call<List<Platform>>("GET", "/devsecops/platforms"),
  savePlatform: (id: string, p: PlatformInput) =>
    id ? call<Saved>("PUT", `/devsecops/platforms/${q(id)}`, p) : call<Saved>("POST", "/devsecops/platforms", p),
  mergePlatform: (id: string, into: string) => call<void>("POST", `/devsecops/platforms/${q(id)}/merge`, { into }),
  archivePlatform: (id: string) => call<void>("DELETE", `/devsecops/platforms/${q(id)}`),
  protections: () => call<List<Protection>>("GET", "/devsecops/protections"),
  saveProtection: (id: string, p: ProtectionInput) =>
    id ? call<Saved>("PUT", `/devsecops/protections/${q(id)}`, p) : call<Saved>("POST", "/devsecops/protections", p),
  archiveProtection: (id: string) => call<void>("DELETE", `/devsecops/protections/${q(id)}`),
  verify: (id: string, note: string, at?: string) =>
    call<void>("POST", `/devsecops/protections/${q(id)}/verify`, { note, at: at ?? "" }),
  block: (id: string, cve: string, stops: boolean, note: string) =>
    call<void>("POST", `/devsecops/protections/${q(id)}/blocks`, { cve, stops, note }),
  advice: (application: string) =>
    call<{ text: string; status: AIStatus }>("POST", "/ai/reach-advice", { application }),
};
