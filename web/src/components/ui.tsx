import { useCallback, useEffect, useRef, useState, type Dispatch, type ReactNode, type SetStateAction } from "react";
import { CriticalFunctionLabel } from "./CriticalFunctionLabel";
import { useRegulations } from "../lib/regulations";
import { useBlocker } from "@tanstack/react-router";
import { useMutation, type DefaultError, type UseMutationOptions, type UseMutationResult } from "@tanstack/react-query";
import { confirmExit, firma, readDraft, writeDraft } from "../lib/formDraft";
export { firma } from "../lib/formDraft";
import type { State } from "../api";
import { critLabel, useCriticalityLabels } from "../lib/criticality";
import { tr } from "../i18n/core";
import { useT } from "../i18n/react";
import { fmtDate, fmtRelative } from "../i18n/format";
import { moneyShort, moneyShortRange } from "../lib/money";
import { useStateName } from "../lib/stateLabels";
import { ConfidentialMark } from "./confidentiality";

// Fasi fuori dal percorso principale dello stage-gate (sospensioni, esiti negativi):
// le decide il processo (off_path); i nomi sono il ripiego per i workflow semplici.
const OFF_PATH = new Set(["Sospesa", "Respinta", "Ritirata"]);

export function mainPath(states: State[] | null | undefined): State[] {
  if (!states) return [];
  const anyFlag = states.some((s) => s.off_path !== undefined && s.off_path);
  return states.filter((s) => !(anyFlag ? !!s.off_path : OFF_PATH.has(s.name)));
}

/** Barra a segmenti dello stage-gate: fasi completate in --fg, corrente in --accent, future in --hair. */
export function StageGate({
  states,
  current,
  size = "sm",
  names = false,
}: {
  states: State[];
  current: string;
  size?: "sm" | "lg";
  names?: boolean;
}) {
  const t = useT();
  const stateName = useStateName();
  const path = mainPath(states);
  const idx = path.findIndex((s) => s.name === current);
  const offPath = idx < 0;
  const h = size === "lg" ? "h-1.5" : "h-[5px]";
  const w = size === "lg" ? "flex-1" : "w-2.5";
  const showNames = names && size === "lg" && !offPath;
  return (
    <span
      role="group"
      className={`${showNames ? "flex w-full" : "inline-flex"} flex-col gap-1`}
      aria-label={t("common.phaseLabel", { name: stateName(current, path[idx]?.labels) })}
    >
      <span className="flex gap-0.5" aria-hidden="true">
        {path.map((s, i) => (
          <span
            key={s.id}
            title={stateName(s.name, s.labels)}
            className={`${w} ${h} ${offPath ? "bg-hair" : i < idx ? "bg-fg" : i === idx ? "bg-accent" : "bg-hair"}`}
          />
        ))}
      </span>
      {showNames && (
        <>
          {/* Con spazio: il nome di ogni fase sotto il suo segmento. */}
          <span className="hidden gap-0.5 md:flex" aria-hidden="true">
            {path.map((s, i) => (
              <span
                key={s.id}
                className={`min-w-0 flex-1 truncate text-[11.5px] ${i === idx ? "font-semibold text-fg" : "text-muted"}`}
                title={stateName(s.name, s.labels)}
              >
                {stateName(s.name, s.labels)}
              </span>
            ))}
          </span>
          {/* Sul telefono: dove sei, quante fasi, e la prossima. */}
          <span className="text-[12.5px] md:hidden">
            {t("common.phase")}{" "}
            <span className="font-semibold tabular">{t("common.phaseOf", { n: idx + 1, total: path.length })}</span>
            {path[idx + 1] && (
              <span className="text-muted">
                {" "}
                · {t("common.phaseNext", { name: stateName(path[idx + 1].name, path[idx + 1].labels) })}
              </span>
            )}
          </span>
        </>
      )}
      {size === "sm" && (
        <span className="text-[12px]">
          {!offPath && <span className="font-mono text-muted tabular">{String(idx + 1).padStart(2, "0")} </span>}
          <span className={offPath ? "font-semibold text-flag" : ""}>{current}</span>
        </span>
      )}
    </span>
  );
}

/** Importo in forma breve (riquadri, sintesi): «129 k€», «1,2 M€». Il valore esatto va nel title. */
export function euro(cents: number | null | undefined): string {
  return moneyShort(cents);
}

export function euroRange(low: number | null, high: number | null): string {
  return moneyShortRange(low, high);
}

/** «2 ore fa», «2 hours ago»: tempo relativo nella lingua della persona; oltre un mese, la data. */
export function ago(iso: string): string {
  return fmtRelative(iso);
}

export function date(iso: string | null | undefined): string {
  return fmtDate(iso);
}

export const DRIVERS: Record<string, string> = {
  get strategic() {
    return tr("common.driver.strategic");
  },
  get regulatory() {
    return tr("common.driver.regulatory");
  },
  get operational() {
    return tr("common.driver.operational");
  },
  get efficiency() {
    return tr("common.driver.efficiency");
  },
  get risk() {
    return tr("common.driver.risk");
  },
};

export const DECISIONS: Record<string, string> = {
  get pending() {
    return tr("common.decision.pending");
  },
  get approved() {
    return tr("common.decision.approved");
  },
  get approved_with_conditions() {
    return tr("common.decision.approved_with_conditions");
  },
  get rejected() {
    return tr("common.decision.rejected");
  },
  get deferred() {
    return tr("common.decision.deferred");
  },
  get skipped() {
    return tr("common.decision.skipped");
  },
};

export { ErrorNote } from "./ErrorNote";

/** Caricamento: righe grigie al posto della pagina vuota; il testo resta per i lettori di schermo. */
export function Loading({ className = "", rows = 3, label }: { className?: string; rows?: number; label?: string }) {
  const t = useT();
  const widths = ["w-2/3", "w-full", "w-5/6", "w-1/2"];
  return (
    <div role="status" className={className}>
      <span className="sr-only">{label ?? t("common.loading")}</span>
      <div aria-hidden="true" className="flex max-w-3xl animate-pulse flex-col gap-2.5">
        {Array.from({ length: rows }, (_, i) => (
          <div key={i} className={`h-3.5 ${widths[i % widths.length]} bg-hair`} />
        ))}
      </div>
    </div>
  );
}

export function SectionTitle({ children, aside }: { children: ReactNode; aside?: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between border-b-2 border-rule pb-1.5">
      <h3 className="label m-0">{children}</h3>
      {aside}
    </div>
  );
}

/**
 * Titolo da mostrare. Il titolo salvato di un impatto è «applicazione · richiesta» (serve alla
 * ricerca): nelle liste e nelle notifiche l'applicazione fa da titolo e la richiesta da
 * etichetta di contesto, senza ripetere la stessa cosa due volte.
 */
export function titleParts(type: string | undefined, title: string): { main: string; context?: string } {
  if (type !== "impact") return { main: title };
  const i = title.indexOf(" · ");
  if (i <= 0) return { main: title };
  return { main: title.slice(0, i), context: title.slice(i + 3) };
}

/** Titolo di un elemento con, se serve, l'etichetta di contesto (vedi titleParts). */
export function ElementTitle({ type, title, confidential }: { type?: string; title: string; confidential?: boolean }) {
  const t = useT();
  const { main, context } = titleParts(type, title);
  return (
    <>
      {main}
      {confidential && <ConfidentialMark />}
      {context && (
        <span className="ml-2 text-[12px] font-normal text-muted">{t("common.contextRequest", { name: context })}</span>
      )}
    </>
  );
}

export function Initials({ name }: { name: string }) {
  const ini = name
    .split(/\s+/)
    .slice(0, 2)
    .map((p) => p[0])
    .join("")
    .toUpperCase();
  return (
    <span className="inline-flex size-6 shrink-0 items-center justify-center rounded-full bg-accent text-[10.5px] font-bold text-accent-fg">
      {ini}
    </span>
  );
}

/** Nomi dei ruoli sugli oggetti del pacchetto di partenza (i ruoli del tenant arriveranno dall'API). */
export const ROLE_NAMES: Record<string, string> = {
  get requester() {
    return tr("common.role.requester");
  },
  get business_owner() {
    return tr("common.role.business_owner");
  },
  get sponsor() {
    return tr("common.role.sponsor");
  },
  get demand_manager() {
    return tr("common.role.demand_manager");
  },
  get pmo() {
    return tr("common.role.pmo");
  },
  get project_manager() {
    return tr("common.role.project_manager");
  },
  get architect() {
    return tr("common.role.architect");
  },
  get finance() {
    return tr("common.role.finance");
  },
  get compliance() {
    return tr("common.role.compliance");
  },
  get technical_analyst() {
    return tr("common.role.technical_analyst");
  },
  get team_lead() {
    return tr("common.role.team_lead");
  },
  get review_owner() {
    return tr("common.role.review_owner");
  },
  get review_compiler() {
    return tr("common.role.review_compiler");
  },
  get reviewer() {
    return tr("common.role.reviewer");
  },
  get review_lead() {
    return tr("common.role.review_lead");
  },
};

export const CRITICALITY: Record<string, string> = {
  get low() {
    return critLabel("low", tr("common.criticality.low"));
  },
  get medium() {
    return critLabel("medium", tr("common.criticality.medium"));
  },
  get high() {
    return critLabel("high", tr("common.criticality.high"));
  },
  get critical() {
    return critLabel("critical", tr("common.criticality.critical"));
  },
};
export const CHANGE_KINDS: Record<string, string> = {
  get new() {
    return tr("common.changeKind.new");
  },
  get change() {
    return tr("common.changeKind.change");
  },
  get config() {
    return tr("common.changeKind.config");
  },
  get decommission() {
    return tr("common.changeKind.decommission");
  },
  get none() {
    return tr("common.changeKind.none");
  },
};

/** Criticità con il segnale arancione per le applicazioni critiche (regolamentate). */
export function Criticality({
  value,
  critical,
  wrap,
}: {
  value: string | null | undefined;
  critical?: boolean;
  wrap?: boolean;
}) {
  const t = useT();
  useCriticalityLabels();
  const norme = useRegulations();
  return (
    <span
      className={`inline-flex items-center gap-1.5 ${wrap ? "flex-wrap [overflow-wrap:anywhere]" : "whitespace-nowrap"}`}
    >
      <span className={value === "critical" || value === "high" ? "font-semibold" : ""}>
        {value ? (CRITICALITY[value] ?? value) : "—"}
      </span>
      {/* «DORA» solo se la norma vale per l'organizzazione, altrimenti «Funzione critica» (regulations.ts). */}
      {critical && <CriticalFunctionLabel title={norme.dora ? t("common.doraTitle") : t("common.criticalTitle")} />}
    </span>
  );
}

// ---------------------------------------------------------------------
// Difetti di interazione: bozze che restano, avviso prima di uscire, un invio solo.

/**
 * Avvisa «hai modifiche non salvate» prima di uscire dalla pagina: navigazione nell'app verso un
 * altro indirizzo (cambiare scheda, cioè solo la query, non conta), ricarica e chiusura della
 * scheda del browser. Se si esce lo stesso si chiama `onLeave` (per buttare la bozza).
 * Restituisce `libera`: da chiamare subito dopo un salvataggio riuscito che porta altrove, prima
 * che la pagina si ridisegni senza modifiche.
 */
export function useExitWarning(dirty: boolean, onLeave?: () => void): () => void {
  const stato = useRef({ dirty, liberato: false, onLeave });
  useEffect(() => {
    stato.current.dirty = dirty;
    stato.current.onLeave = onLeave;
    if (!dirty) stato.current.liberato = false;
  });
  const blocca = () => stato.current.dirty && !stato.current.liberato;
  useBlocker({
    shouldBlockFn: ({ current, next }) => {
      if (!blocca() || current.pathname === next.pathname) return false;
      if (!confirmExit(next.pathname + JSON.stringify(next.search ?? {}), tr("interactions.notSaved"))) return true;
      stato.current.onLeave?.();
      return false;
    },
    enableBeforeUnload: blocca,
  });
  return useCallback(() => {
    stato.current.liberato = true;
  }, []);
}

type DraftOptions<T> = {
  /** Quando la bozza conta come modifica da salvare (avviso); se manca, quando è diversa da `saved`. */
  modified?: (draft: T, saved: T) => boolean;
  /** false: niente avviso all'uscita (solo la bozza nella sessione). */
  notifies?: boolean;
};

/**
 * La bozza di un modulo. Parte da `saved` (i dati salvati, o il modulo vuoto per creare); con
 * `chiave` resta nella sessione del browser quando si cambia scheda o la sezione si rimonta, finché
 * si salva (`discard` dopo il salvataggio), si annulla o si esce confermando l'avviso. Se i dati
 * salvati cambiano mentre il modulo è aperto (salvataggio, un'altra persona), la bozza riparte da lì.
 */
export function useModuleDraft<T>(saved: T, chiave: string | null | undefined, opts: DraftOptions<T> = {}) {
  const sig = firma(saved);
  const [draft, setDraft] = useState<T>(() => readDraft<T>(chiave) ?? saved);
  const ultimo = useRef(sig);
  useEffect(() => {
    if (ultimo.current === sig) return;
    ultimo.current = sig;
    setDraft(saved);
    writeDraft(chiave, null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sig]);
  const different = firma(draft) !== sig;
  const dirty = opts.modified ? opts.modified(draft, saved) : different;
  useEffect(() => writeDraft(chiave, different ? draft : null), [draft, different, chiave]);
  const free = useExitWarning(opts.notifies !== false && dirty, () => writeDraft(chiave, null));
  const discard = () => {
    free();
    setDraft(saved);
    writeDraft(chiave, null);
  };
  return {
    draft,
    setDraft: setDraft as Dispatch<SetStateAction<T>>,
    patch: (p: Partial<T>) => setDraft((d) => ({ ...d, ...p })),
    dirty,
    /** Torna ai dati salvati e toglie la bozza (dopo un salvataggio riuscito, o «Annulla»). */
    discard,
  };
}

/**
 * useMutation per i moduli che creano qualcosa: un secondo invio mentre il primo è in corso (doppio
 * clic, Invio ripetuto) non parte. Il controllo è sincrono: `disabled={x.isPending}` arriva solo
 * quando la pagina si ridisegna, e il secondo clic di un doppio clic arriva prima.
 */
export function useSingleSubmission<TData = unknown, TError = DefaultError, TVariables = void, TContext = unknown>(
  options: UseMutationOptions<TData, TError, TVariables, TContext>,
): UseMutationResult<TData, TError, TVariables, TContext> {
  const m = useMutation(options);
  const corrente = useRef<Promise<TData> | null>(null);
  const mutateAsync: typeof m.mutateAsync = (...args) => {
    if (corrente.current) return corrente.current;
    const p = m.mutateAsync(...args).finally(() => {
      corrente.current = null;
    });
    corrente.current = p;
    return p;
  };
  const mutate: typeof m.mutate = (...args) => {
    mutateAsync(...args).catch(() => {});
  };
  return { ...m, mutate, mutateAsync } as typeof m;
}
