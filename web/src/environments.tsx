// Viste per ambiente di DevSecOps: tipi e chiamate della matrice applicazioni × ambienti
// (GET /devsecops/env-matrix) e il
// selettore «Stai guardando», ricordato solo per la sessione del browser (internal/modules/devsecops/envmatrix.go).
import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { call } from "./api";
import { Select } from "./select";
import { tr } from "./i18n/core";

const PRODUZIONE = /^(production|prod|produzione)$/i;

/**
 * L'ambiente di un rilascio; vuoto è una versione pubblicata, di cui il rilascio non dice dove gira.
 * Un ambiente si legge in un modo solo in tutta l'interfaccia. La chiave resta quella dei dati, delle API
 * e dei file delle pipeline («production»); a schermo la produzione si chiama «Produzione». Gli altri
 * nomi restano come li ha scritti chi li ha creati.
 */
export const nomeAmbiente = (environment: string): string =>
  PRODUZIONE.test(environment.trim())
    ? tr("panels.amb.produzione")
    : environment || tr("environments.pubblicata.breve");

/** Vero se, oltre al nome, serve dire che è produzione (un ambiente di produzione con un altro nome, per esempio «live»). */
export const serveEtichettaProduzione = (name: string, production: boolean | undefined): boolean =>
  !!production && nomeAmbiente(name).toLowerCase() !== tr("panels.amb.produzione").toLowerCase();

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
export type AmbienteTemporaneo = {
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
  temporary?: AmbienteTemporaneo[];
  no_data?: { ref: string; title: string; origin?: Origine }[];
};
export type MatrixFilters = { team?: string; application?: string; mine?: boolean; q?: string; origin?: Origine };

/** L'origine di un'applicazione: sviluppata da noi o software di terze parti; vuoto nei filtri: tutte. */
export type Origine = "internal" | "third_party";

/** Esposizione di un'installazione; vuota: non indicata. */
export type ExposureBlock = "" | "internal" | "internet";

/** Un servizio in un ambiente, con la versione che ci gira (se dismessa, l'ultima che ci girava). */
export type Installazione = {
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
  exposure: ExposureBlock;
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
export type InstallazioniFiltri = {
  team?: string;
  origin?: Origine;
  environment?: string;
  q?: string;
  exposure?: string;
  retired?: boolean;
};
export type InstallazioneInput = {
  url?: string;
  exposure?: ExposureBlock;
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

export function qs(f: Record<string, string | boolean | undefined>): string {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(f)) {
    if (v === undefined || v === "" || v === false) continue;
    p.set(k, v === true ? "1" : String(v));
  }
  const s = p.toString();
  return s ? `?${s}` : "";
}

export const envApi = {
  envs: () => call<{ items: EnvColumn[] }>("GET", "/devsecops/envs"),
  matrix: (f: MatrixFilters = {}) => call<EnvMatrix>("GET", `/devsecops/env-matrix${qs(f)}`),
  /** Stessi filtri del cruscotto delle vulnerabilità (team, application, severity, q, mine, kev). */
  installations: (application: string) =>
    call<{ items: Installazione[]; can_manage: boolean; grantors: string[] }>(
      "GET",
      `/devsecops/elements/${encodeURIComponent(application)}/installations`,
    ),
  allInstallations: (f: InstallazioniFiltri = {}) =>
    call<{ items: Installazione[]; envs: string[]; can_manage: boolean; truncated: boolean }>(
      "GET",
      `/devsecops/installations${qs(f)}`,
    ),
  newInstallation: (input: InstallazioneInput & { service: string; environment: string; version: string }) =>
    call<Installazione>("POST", "/devsecops/installations", input),
  updateInstallation: (id: string, input: InstallazioneInput) =>
    call<Installazione>("PATCH", `/devsecops/installations/${encodeURIComponent(id)}`, input),
  /** Cosa porta la promozione, servizio per servizio, tra un ambiente e il successivo. */
  promotion: (application: string) => call<{ items: Promotion[] }>("GET", `/devsecops/promotion${qs({ application })}`),
};

/** «*»: tutti gli ambienti. */
export const ALL_ENVS = "*";
const KEY = "regia.devsecops.ambiente";

// Solo per la sessione: a ogni nuova visita si riparte da «tutti gli ambienti», perché il numero
// di partenza sia quello completo e non quello di un ambiente scelto giorni prima.
function stored(): string {
  try {
    return sessionStorage.getItem(KEY) || ALL_ENVS;
  } catch {
    return ALL_ENVS;
  }
}

/**
 * L'ambiente che la persona sta guardando, ricordato tra le pagine finché la scheda resta aperta.
 * Se l'ambiente ricordato non c'è più si torna a «tutti gli ambienti».
 */
export function useAmbiente(): { env: string; setEnv: (e: string) => void; envs: EnvColumn[] } {
  const [env, setState] = useState(stored);
  const q = useQuery({ queryKey: ["devsecops", "envs"], queryFn: envApi.envs, staleTime: 60_000 });
  const envs = q.data?.items ?? [];
  // La scelta rimasta nel browser dalle versioni precedenti non vale più: si toglie.
  useEffect(() => {
    try {
      localStorage.removeItem(KEY);
    } catch {
      /* memoria del browser non disponibile */
    }
  }, []);
  const known = env === ALL_ENVS || !q.data || envs.some((e) => e.name.toLowerCase() === env.toLowerCase());
  const setEnv = (e: string) => {
    setState(e);
    try {
      sessionStorage.setItem(KEY, e);
    } catch {
      /* senza memoria vale per la pagina */
    }
  };
  return { env: known ? env : ALL_ENVS, setEnv, envs };
}

/** Il selettore «Stai guardando»: gli ambienti con una versione che ci gira, più «tutti». */
export function AmbienteScelto({
  env,
  setEnv,
  envs,
  className,
}: {
  env: string;
  setEnv: (e: string) => void;
  envs: EnvColumn[];
  className?: string;
}) {
  return (
    <label className={`flex items-center gap-2 ${className ?? ""}`} data-testid="ambiente-scelto">
      <span className="label text-muted">{tr("environments.stai_guardando")}</span>
      <Select
        className="field py-1.5"
        value={env}
        onChange={(e) => setEnv(e.target.value)}
        aria-label={tr("environments.stai_guardando")}
      >
        <option value={ALL_ENVS}>{tr("environments.tutti")}</option>
        {envs.map((e) => (
          <option key={e.name} value={e.name}>
            {e.production ? tr("environments.produzione_nome", { name: e.name }) : e.name}
          </option>
        ))}
      </Select>
    </label>
  );
}

const KEY_ORIGINE = "regia.devsecops.origine";

/**
 * L'origine scelta nel filtro: ricordata nel browser (per persona e per dispositivo). In partenza
 * vale `predefinito` («» = tutte). Una pagina con un predefinito diverso usa una chiave sua, così le
 * scelte non si pestano; la scelta uguale al predefinito non si scrive. Con `soloPagina` (la pagina
 * è stata aperta su un'applicazione precisa) si parte da «tutte» e la scelta non viene ricordata.
 */
export function useOrigine(opz?: { chiave?: string; predefinito?: "" | Origine; soloPagina?: boolean }): {
  origine: "" | Origine;
  setOrigine: (o: "" | Origine) => void;
  predefinito: "" | Origine;
} {
  const chiave = opz?.chiave ?? KEY_ORIGINE;
  const predefinito = opz?.predefinito ?? "";
  const soloPagina = !!opz?.soloPagina;
  const [origine, setState] = useState<"" | Origine>(() => {
    if (soloPagina) return "";
    try {
      const v = localStorage.getItem(chiave);
      if (v === "all") return "";
      return v === "internal" || v === "third_party" ? v : predefinito;
    } catch {
      return predefinito;
    }
  });
  const setOrigine = (o: "" | Origine) => {
    setState(o);
    if (soloPagina) return;
    try {
      if (o === predefinito) localStorage.removeItem(chiave);
      else localStorage.setItem(chiave, o || "all");
    } catch {
      /* senza memoria vale per la pagina */
    }
  };
  return { origine, setOrigine, predefinito };
}

/** Il filtro «Origine»: tutte, sviluppate da noi, di terze parti. */
export function FiltroOrigine({
  origine,
  setOrigine,
  className,
}: {
  origine: "" | Origine;
  setOrigine: (o: "" | Origine) => void;
  className?: string;
}) {
  return (
    <label className={`flex min-w-0 flex-col gap-1 ${className ?? ""}`} data-testid="filtro-origine">
      <span className="label text-muted">{tr("environments.origine.titolo")}</span>
      <Select className="field py-1.5" value={origine} onChange={(e) => setOrigine(e.target.value as "" | Origine)}>
        <option value="">{tr("environments.origine.tutte")}</option>
        <option value="internal">{tr("environments.origine.internal")}</option>
        <option value="third_party">{tr("environments.origine.third_party")}</option>
      </Select>
    </label>
  );
}

/** L'etichetta «Di terze parti» accanto al nome di un'applicazione; per le altre non c'è nulla. */
export function EtichettaTerzeParti({ origin }: { origin?: string | null }) {
  if (origin !== "third_party") return null;
  return (
    <span
      className="border border-hair px-1 text-[11px] font-normal whitespace-nowrap text-muted"
      title={tr("environments.origine.etichetta_title")}
      data-testid="etichetta-terze-parti"
    >
      {tr("environments.origine.third_party_etichetta")}
    </span>
  );
}
