// La matrice incrocia le applicazioni e gli ambienti dove girano i loro servizi.
import { call, q, queryString } from "../http";

/** Un ambiente come lo vede Regia nei deploy, con il suo nome: Regia non impone int, pre o prod. */
export type EnvColumn = { name: string; production: boolean };

/** La versione che gira in un ambiente. analyzed falso: «mai analizzata», non «pulita». */
export type MatrixCell = {
  version: string;
  since: string;
  release_id: string | null;
  analyzed: boolean;
  scanned_at: string | null;
  critical: number;
  high: number;
  kev: number;
  fixable_critical: number;
  /** Un deploy fallito dopo quello che gira: lì gira ancora la versione precedente. */
  failed: { version: string; at: string } | null;
  /** Solo se questa versione non è mai stata analizzata ma un'altra sì: l'ultima analisi del servizio. */
  other_scan?: { version: string; scanned_at: string } | null;
  /** Chi ha detto che gira qui (pipeline, gitops, inventory, scan, manual) e quando l'ha detto l'ultima volta. */
  source?: string;
  signal_at?: string | null;
  health?: "" | "healthy" | "degraded" | "unknown";
  exposure?: ExposureBlock;
  url?: string | null;
  /** La versione approvata, o in arrivo, che qui non è ancora installata. */
  waiting?: { version: string; at: string; approved_at: string | null; note: string } | null;
  /** L'ambiente che nel percorso viene prima e ha una versione più nuova. */
  behind?: string;
  /** Il ramo della correzione urgente da cui viene questa versione, se il ramo principale non ce l'ha. */
  hotfix?: string;
};
/** Un ambiente nato da un ramo: non conta nei numeri. forgotten: perché non serve più. */
export type TemporaryEnvironment = {
  id: string;
  name: string;
  service_id: string;
  service: string;
  application_ref: string | null;
  version: string;
  branch: string;
  branch_state: string;
  last_at: string;
  expires_at: string | null;
  forgotten: "" | "branch" | "expired";
};

/** L'ultima analisi di un ramo: cosa sta arrivando, fuori dai numeri degli ambienti. */
export type BranchCell = { branch: string; version: string; scanned_at: string; critical: number; high: number };
/**
 * Una riga della matrice. published: l'ultima versione pubblicata (since è la data di pubblicazione),
 * solo se non gira in nessun ambiente e ciò che gira non è arrivato dopo.
 */
export type MatrixService = {
  id: string;
  name: string;
  cells: Record<string, MatrixCell>;
  branches: BranchCell[];
  published?: MatrixCell | null;
};
/** id vuoto: i servizi senza applicazione (in fondo). */
export type MatrixApp = {
  id: string;
  ref: string | null;
  title: string;
  team_id: string | null;
  team: string | null;
  origin?: Origine;
  services: MatrixService[];
};
export type EnvMatrix = {
  envs: EnvColumn[];
  apps: MatrixApp[];
  has_branches: boolean;
  has_published?: boolean;
  truncated: boolean;
  temporary?: TemporaryEnvironment[];
  no_data?: { ref: string; title: string; origin?: Origine }[];
};
export type MatrixFilters = { team?: string; application?: string; mine?: boolean; q?: string; origin?: Origine };

/** L'origine di un'applicazione: sviluppata da noi o software di terze parti; vuoto nei filtri: tutte. */
export type Origine = "internal" | "third_party";

/** Da dove si raggiunge; vuoto: non lo sappiamo. restricted: da Internet, ma solo con una VPN o un accesso. */
export type ExposureBlock = "" | "internet" | "restricted" | "internal" | "isolated";
export type InstallationAddress = {
  url: string;
  exposure: ExposureBlock;
  note: string;
  /** Chi ha dato l'indirizzo e chi ha detto da dove si raggiunge; assente: una persona. */
  from?: "pipeline";
  said?: "pipeline";
};

/** Un servizio in un ambiente, con la versione che ci gira (se dismessa, l'ultima che ci girava). */
export type Installation = {
  id: string;
  service_id: string;
  service: string;
  /** L'applicazione del servizio; null se non è associato. */
  application_ref: string | null;
  application: string | null;
  application_origin: Origine;
  team: string | null;
  environment: string;
  production: boolean;
  ignored: boolean;
  url: string | null;
  /** La più aperta fra gli indirizzi; url è il primo. */
  exposure: ExposureBlock;
  addresses: InstallationAddress[];
  platform_id: string | null;
  platform: string | null;
  platform_said: "" | "pipeline";
  /** Quando la pipeline ha detto l'ultima volta dove gira. */
  declared_at: string | null;
  note: string;
  version: string;
  since: string;
  source: string;
  release_id: string | null;
  change: string | null;
  requested_by: string | null;
  approved_by: string | null;
  approved_at: string | null;
  retired_at: string | null;
  retired_by: string | null;
  retired_note: string;
};
/** I filtri dell'elenco di tutte le installazioni; exposure «none»: non indicata. */
export type InstallationsFilters = {
  team?: string;
  origin?: Origine;
  environment?: string;
  q?: string;
  exposure?: string;
  platform?: string;
  retired?: boolean;
};
export type InstallationInput = {
  url?: string;
  exposure?: ExposureBlock;
  addresses?: InstallationAddress[];
  /** Vuoto: toglie la piattaforma. */
  platform_id?: string;
  note?: string;
  retired?: boolean;
  reason?: string;
};

/** Una CVE che cambia con la promozione; fixed_in vuoto: nessuna versione corretta nota. */
export type PromoCVE = { cve: string; severity: string; package: string; fixed_in: string; kev: boolean };
/** Un componente dell'SBOM; from c'è solo per i cambiati (la versione di prima). */
export type PromoComponent = { name: string; version: string; from?: string };
/**
 * Un passaggio del percorso di un servizio (GET /devsecops/promotion): from_version sale da `from`
 * a `to`, dove oggi gira to_version. analyzed falso: fixed e introduced non dicono nulla;
 * sbom falso: added, removed e changed non dicono nulla. Al più 60 voci per elenco.
 */
export type Promotion = {
  service_id: string;
  service: string;
  from: EnvColumn;
  to: EnvColumn;
  from_version: string;
  to_version: string;
  analyzed: boolean;
  /** Nella versione d'arrivo ma non in quella che sale: la promozione le toglie. */
  fixed: PromoCVE[];
  /** In quella che sale ma non nella versione d'arrivo: la promozione le porta. */
  introduced: PromoCVE[];
  sbom: boolean;
  added: PromoComponent[];
  removed: PromoComponent[];
  changed: PromoComponent[];
};

export const qs = (f: Parameters<typeof queryString>[0]) => queryString(f, "1");

export const envApi = {
  envs: () => call<{ items: EnvColumn[] }>("GET", "/devsecops/envs"),
  matrix: (f: MatrixFilters = {}) => call<EnvMatrix>("GET", `/devsecops/env-matrix${qs(f)}`),
  installations: (application: string) =>
    call<{ items: Installation[]; can_manage: boolean; grantors: string[] }>(
      "GET",
      `/devsecops/elements/${q(application)}/installations`,
    ),
  allInstallations: (f: InstallationsFilters = {}) =>
    call<{ items: Installation[]; envs: string[]; can_manage: boolean; truncated: boolean }>(
      "GET",
      `/devsecops/installations${qs(f)}`,
    ),
  newInstallation: (input: InstallationInput & { service: string; environment: string; version: string }) =>
    call<Installation>("POST", "/devsecops/installations", input),
  updateInstallation: (id: string, input: InstallationInput) =>
    call<Installation>("PATCH", `/devsecops/installations/${q(id)}`, input),
  /** Cosa porta la promozione, servizio per servizio, tra un ambiente e il successivo. */
  promotion: (application: string) => call<{ items: Promotion[] }>("GET", `/devsecops/promotion${qs({ application })}`),
};
