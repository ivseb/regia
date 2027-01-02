import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { envApi, type EnvColumn, type Origine } from "../api/environmentsApi";
import { Select } from "./select";
import { tr } from "../i18n/core";
import { readSource, writeSource } from "../lib/sourceMemory";

export * from "../api/environmentsApi";

const PRODUZIONE = /^(production|prod|produzione)$/i;

/**
 * L'ambiente di un rilascio; vuoto è una versione pubblicata, di cui il rilascio non dice dove gira.
 * Un ambiente si legge in un modo solo in tutta l'interfaccia. La chiave resta quella dei dati, delle API
 * e dei file delle pipeline («production»); a schermo la produzione si chiama «Produzione». Gli altri
 * nomi restano come li ha scritti chi li ha creati.
 */
export const environmentName = (environment: string): string =>
  PRODUZIONE.test(environment.trim())
    ? tr("panels.env.produzione")
    : environment || tr("environments.pubblicata.breve");

/** Vero se, oltre al nome, serve dire che è produzione (un ambiente di produzione con un altro nome, per esempio «live»). */
export const needsProductionLabel = (name: string, production: boolean | undefined): boolean =>
  !!production && environmentName(name).toLowerCase() !== tr("panels.env.produzione").toLowerCase();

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
export function useEnvironment(): { env: string; setEnv: (e: string) => void; envs: EnvColumn[] } {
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
export function ChosenEnvironment({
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
      <span className="label text-muted">{tr("environments.you_are_viewing")}</span>
      <Select
        className="field py-1.5"
        value={env}
        onChange={(e) => setEnv(e.target.value)}
        aria-label={tr("environments.you_are_viewing")}
      >
        <option value={ALL_ENVS}>{tr("environments.tutti")}</option>
        {envs.map((e) => (
          <option key={e.name} value={e.name}>
            {e.production ? tr("environments.production_name", { name: e.name }) : e.name}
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
 * scelte non si pestano. Se due pagine con predefiniti diversi dividono la chiave, la scelta si scrive anche
 * quando è uguale al predefinito: l'altra pagina deve trovare quella, non il suo. Con `soloPagina` (la pagina
 * è stata aperta su un'applicazione precisa) si parte da «tutte» e la scelta non viene ricordata.
 */
export function useSource(opz?: { chiave?: string; fallback?: "" | Origine; soloPagina?: boolean }): {
  origine: "" | Origine;
  setSource: (o: "" | Origine) => void;
  fallback: "" | Origine;
} {
  const chiave = opz?.chiave ?? KEY_ORIGINE;
  const fallback = opz?.fallback ?? "";
  // Conta com'è stata aperta: scegliere un'applicazione dal menu della pagina non cambia la regola a metà.
  const [soloPagina] = useState(!!opz?.soloPagina);
  const [origine, setState] = useState<"" | Origine>(() => {
    if (soloPagina) return "";
    try {
      return readSource(localStorage.getItem(chiave), fallback);
    } catch {
      return fallback;
    }
  });
  const setSource = (o: "" | Origine) => {
    setState(o);
    if (soloPagina) return;
    try {
      localStorage.setItem(chiave, writeSource(o));
    } catch {
      /* senza memoria vale per la pagina */
    }
  };
  return { origine, setSource, fallback };
}

/** Il filtro «Origine»: tutte, sviluppate da noi, di terze parti. */
export function SourceFilter({
  origine,
  setSource,
  className,
}: {
  origine: "" | Origine;
  setSource: (o: "" | Origine) => void;
  className?: string;
}) {
  return (
    <label className={`flex min-w-0 flex-col gap-1 ${className ?? ""}`} data-testid="filtro-origine">
      <span className="label text-muted">{tr("environments.origine.titolo")}</span>
      <Select className="field py-1.5" value={origine} onChange={(e) => setSource(e.target.value as "" | Origine)}>
        <option value="">{tr("environments.origine.tutte")}</option>
        <option value="internal">{tr("environments.origine.internal")}</option>
        <option value="third_party">{tr("environments.origine.third_party")}</option>
      </Select>
    </label>
  );
}

/** L'etichetta «Di terze parti» accanto al nome di un'applicazione; per le altre non c'è nulla. */
export function ThirdPartyLabel({ origin }: { origin?: string | null }) {
  if (origin !== "third_party") return null;
  return (
    <span
      className="border border-hair px-1 text-[11px] font-normal whitespace-nowrap text-muted"
      title={tr("environments.origine.label_title")}
      data-testid="etichetta-terze-parti"
    >
      {tr("environments.origine.third_party_etichetta")}
    </span>
  );
}
