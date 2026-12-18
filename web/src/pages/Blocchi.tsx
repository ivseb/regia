// Blocchi per fase dei campi (internal/engine/fields_blocchi.go).
//
// Un campo «modificabile fino a» una fase, dopo quella fase è in sola lettura con il lucchetto e il motivo
// («Stima massima è bloccata perché DEM-12 è in Approvazione: si modifica fino a Prioritizzazione»). Il
// pulsante porta a «Correggi la fase» nella testata della scheda (ElementPage.tsx), già sulla fase giusta:
// dopo la correzione l'elemento ripassa dalle fasi successive, approvazione compresa. Chi non può
// correggere la fase legge a chi chiederlo. Nessuno scavalca il blocco, nemmeno l'amministratore.
//
// La configurazione per tipo (BlocchiTipo) sta nella pagina dei campi e nella scheda del processo; la
// proposta dei blocchi consigliati (PropostaBlocchi) arriva a chi amministra il processo nelle
// organizzazioni nate prima dei blocchi.
import { useEffect, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  blocchiApi,
  blocchiKeys,
  lockFromError,
  needFromError,
  type ClearNeed,
  type FieldLock,
  type TypeLockItem,
  type TypeLocks,
} from "../blocchiApi";
import { indietroApi } from "../indietroApi";
import { useT } from "../i18n/react";
import { Select } from "../select";
import { ErrorNote, SectionTitle } from "../ui";
import { announceRemedy } from "./Rimedio";

/** Il lucchetto, decorativo: il testo accanto dice che il campo è bloccato. */
export function Lucchetto({ className = "" }: { className?: string }) {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 16 16"
      width="12"
      height="12"
      className={`inline-block shrink-0 align-[-1px] ${className}`}
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
    >
      <rect x="3" y="7" width="10" height="7" rx="1" />
      <path d="M5.5 7V5a2.5 2.5 0 0 1 5 0v2" />
    </svg>
  );
}

/** «Correggi la fase» già sulla fase giusta: dalla scheda dell'elemento, o portandoci. */
function useRiporta(elementKey: string) {
  const navigate = useNavigate();
  return (until: string) => {
    const here = window.location.pathname.replace(/\/$/, "").endsWith(`/e/${elementKey}`);
    if (!here) void navigate({ to: "/e/$key", params: { key: elementKey } });
    announceRemedy({ kind: "correct_phase", target: until });
  };
}

/**
 * Il motivo del blocco e il rimedio. `compact` per le righe dei dati: solo il lucchetto e una riga.
 */
export function LockNote({
  lock,
  elementKey,
  compact = false,
}: {
  lock: FieldLock;
  elementKey: string;
  compact?: boolean;
}) {
  const t = useT();
  const riporta = useRiporta(elementKey);
  // Chi può correggere la fase (amministratore del processo, demand manager, PMO, PM…) e verso dove.
  const correction = useQuery({
    queryKey: ["element", elementKey, "correzione"],
    queryFn: () => indietroApi.correction(elementKey),
    retry: false,
    enabled: !lock.requester,
  });
  const canGoBack = !!correction.data?.targets.some((p) => p === lock.until);
  if (lock.requester) {
    return (
      <span className="flex items-start gap-1.5 text-[12.5px] text-muted" data-testid="blocco-richiedente">
        <Lucchetto className="mt-[3px]" />
        <span>{t("blocchi.richiedente", { phase: lock.phase, until: lock.until })}</span>
      </span>
    );
  }
  return (
    <span
      className={`flex ${compact ? "items-baseline" : "flex-col"} flex-wrap gap-x-2 gap-y-1 text-[12.5px]`}
      data-testid={`blocco-${lock.key}`}
    >
      <span className="flex items-start gap-1.5 text-muted">
        <Lucchetto className="mt-[3px]" />
        <span>{t("blocchi.motivo", { key: elementKey, phase: lock.phase, until: lock.until })}</span>
      </span>
      {canGoBack ? (
        <button
          type="button"
          className="self-start text-[12.5px] font-semibold text-accent underline"
          onClick={() => riporta(lock.until)}
        >
          {t("blocchi.riporta", { until: lock.until })}
        </button>
      ) : (
        !compact && <span className="text-muted">{t("blocchi.chiedi", { key: elementKey, until: lock.until })}</span>
      )}
    </span>
  );
}

/**
 * Perché un dato non si può svuotare e che cosa fare: il processo lo chiede da una fase già raggiunta, quindi
 * si cambia ma non si toglie; per toglierlo si riporta l'elemento alla fase prima. `compact` sotto il campo,
 * `named` quando la riga sta sotto più campi e deve dire di quale parla.
 */
export function NeedNote({
  need,
  elementKey,
  compact = false,
  named = false,
}: {
  need: ClearNeed;
  elementKey: string;
  compact?: boolean;
  named?: boolean;
}) {
  const t = useT();
  const riporta = useRiporta(elementKey);
  const correction = useQuery({
    queryKey: ["element", elementKey, "correzione"],
    queryFn: () => indietroApi.correction(elementKey),
    retry: false,
    enabled: !!need.until && !compact,
  });
  const canGoBack = !!need.until && !!correction.data?.targets.some((p) => p === need.until);
  if (need.by_admin) {
    return (
      <span className="text-[12px] text-muted" data-testid={`serve-${need.key}`}>
        {named
          ? t("blocchi.serve.ufficioCampo", { field: need.name, since: need.since })
          : t("blocchi.serve.ufficio", { since: need.since })}
      </span>
    );
  }
  if (compact) {
    return (
      <span className="text-[12px] text-muted" data-testid={`serve-${need.key}`}>
        {named
          ? t("blocchi.serve.breveCampo", { field: need.name, since: need.since })
          : t("blocchi.serve.breve", { since: need.since })}
      </span>
    );
  }
  return (
    <span className="flex flex-col gap-1 text-[12.5px]" data-testid={`serve-${need.key}`}>
      <span className="text-muted">
        {need.until
          ? t("blocchi.serve.motivo", { key: elementKey, phase: need.phase, since: need.since, gate: need.gate })
          : t("blocchi.serve.sempre", { key: elementKey, since: need.since, gate: need.gate })}
      </span>
      {canGoBack ? (
        <button
          type="button"
          className="self-start text-[12.5px] font-semibold text-accent underline"
          onClick={() => riporta(need.until)}
        >
          {t("blocchi.serve.riporta", { until: need.until })}
        </button>
      ) : (
        need.until && (
          <span className="text-muted">{t("blocchi.serve.chiedi", { key: elementKey, until: need.until })}</span>
        )
      )}
    </span>
  );
}

/** L'errore di un salvataggio: se è un campo bloccato, o un dato che non si può svuotare, il motivo con il rimedio; altrimenti l'errore. */
export function BloccoErrore({ error, elementKey }: { error: unknown; elementKey: string }) {
  const t = useT();
  const l = lockFromError(error);
  const n = needFromError(error);
  if (n) {
    return (
      <div role="alert" className="flex flex-col gap-1 border-l-[3px] border-flag pl-3" data-testid="serve-errore">
        <span className="text-[13px] font-semibold">{t("blocchi.serve.errore", { field: n.name || n.key })}</span>
        <NeedNote need={n} elementKey={n.elementKey ?? elementKey} />
      </div>
    );
  }
  if (!l) return <ErrorNote error={error} />;
  return (
    <div role="alert" className="flex flex-col gap-1 border-l-[3px] border-flag pl-3" data-testid="blocco-errore">
      <span className="text-[13px] font-semibold">
        {l.requester ? t("blocchi.erroreRichiedente") : t("blocchi.errore", { field: l.name || l.key })}
      </span>
      <LockNote lock={l} elementKey={l.elementKey ?? elementKey} />
      {!l.requester && (
        <span className="text-[12px] text-muted">{t("blocchi.dopo", { key: l.elementKey ?? elementKey })}</span>
      )}
    </div>
  );
}

/** Ascolta «Correggi la fase» chiesto da un campo bloccato: chi mostra la correzione lo apre sulla fase. */
export function useCorreggiDaBlocco(enabled: boolean, open: (to: string) => void) {
  useEffect(() => {
    if (!enabled) return;
    const on = (e: Event) => {
      const r = (e as CustomEvent<{ kind: string; target?: string }>).detail;
      if (r?.kind === "correct_phase" && r.target) open(r.target);
    };
    window.addEventListener("regia:rimedio", on);
    return () => window.removeEventListener("regia:rimedio", on);
  });
}

// ---------------------------------------------------------------------------
// Configurazione per tipo

/** La proposta dei blocchi consigliati: accettarla li mette in vigore, scartarla la toglie. */
export function PropostaBlocchi({
  typeKey,
  typeName,
  items,
  onDone,
}: {
  typeKey: string;
  typeName: string;
  items: TypeLockItem[];
  onDone?: (tl: TypeLocks) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const decide = useMutation({
    mutationFn: (accept: boolean) => blocchiApi.decide(typeKey, accept),
    onSuccess: (tl) => {
      qc.setQueryData(blocchiKeys.type(typeKey), tl);
      void qc.invalidateQueries({ queryKey: ["element"] });
      onDone?.(tl);
    },
  });
  if (items.length === 0) return null;
  return (
    <section
      aria-labelledby={`proposta-blocchi-${typeKey}`}
      className="flex max-w-3xl flex-col gap-2 border-l-[3px] border-accent bg-sel/40 px-3 py-2 text-[13px]"
      data-testid="proposta-blocchi"
    >
      <h3 id={`proposta-blocchi-${typeKey}`} className="m-0 text-[13px] font-semibold">
        {t("blocchi.proposta.title", { type: typeName })}
      </h3>
      <p className="m-0 text-muted">{t("blocchi.proposta.intro")}</p>
      <ul className="m-0 flex list-disc flex-col gap-0.5 pl-5">
        {items.map((it) => (
          <li key={it.key}>
            {it.requester
              ? t("blocchi.proposta.richiedente", { until: it.until })
              : t("blocchi.proposta.item", { name: it.name, until: it.until })}
          </li>
        ))}
      </ul>
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary"
          disabled={decide.isPending}
          onClick={() => decide.mutate(true)}
        >
          {t("blocchi.proposta.accept")}
        </button>
        <button type="button" className="btn" disabled={decide.isPending} onClick={() => decide.mutate(false)}>
          {t("blocchi.proposta.dismiss")}
        </button>
      </div>
      <ErrorNote error={decide.error} />
    </section>
  );
}

/** «Modificabile fino a» dei campi e dei dati di un tipo, con la proposta se c'è. */
export function BlocchiTipo({ typeKey, heading = true }: { typeKey: string; heading?: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: blocchiKeys.type(typeKey), queryFn: () => blocchiApi.type(typeKey), retry: false });
  const [savedKey, setSavedKey] = useState<string | null>(null);
  const set = useMutation({
    mutationFn: ({ key, until }: { key: string; until: string }) => blocchiApi.set(typeKey, key, until),
    onSuccess: (tl, v) => {
      qc.setQueryData(blocchiKeys.type(typeKey), tl);
      void qc.invalidateQueries({ queryKey: ["fields-admin"] });
      void qc.invalidateQueries({ queryKey: ["element"] });
      setSavedKey(v.key);
    },
  });
  if (q.error) return null; // chi non configura né campi né processi non la vede
  const tl = q.data;
  if (!tl || tl.items.length === 0 || tl.phases.length === 0) return null;
  return (
    <section
      className="flex max-w-4xl flex-col gap-3"
      aria-labelledby={`blocchi-${typeKey}`}
      data-testid="blocchi-tipo"
    >
      {heading ? (
        <SectionTitle>
          <span id={`blocchi-${typeKey}`}>{t("blocchi.config.title", { type: tl.type.name })}</span>
        </SectionTitle>
      ) : (
        <span id={`blocchi-${typeKey}`} className="sr-only">
          {t("blocchi.config.title", { type: tl.type.name })}
        </span>
      )}
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("blocchi.config.intro")}</p>
      {tl.can_edit && <PropostaBlocchi typeKey={typeKey} typeName={tl.type.name} items={tl.proposal} />}
      <table className="w-full max-w-3xl border-collapse text-[13px]">
        <thead>
          <tr className="label h-8 text-left">
            <th scope="col" className="border-b-2 border-rule pr-3">
              {t("blocchi.config.field")}
            </th>
            <th scope="col" className="border-b-2 border-rule px-3">
              {t("blocchi.config.until")}
            </th>
          </tr>
        </thead>
        <tbody>
          {tl.items.map((it) => {
            const id = `blocco-${typeKey}-${it.key}`;
            return (
              <tr key={it.kind + it.key} className="border-b border-hair align-top">
                <td className="py-2 pr-3">
                  <label htmlFor={id} className="font-medium">
                    {it.requester ? t("blocchi.config.richiedente") : it.name}
                  </label>
                  <span className="block text-[12px] text-muted">
                    {it.kind === "field" ? t("blocchi.config.kindField") : t("blocchi.config.kindData")}
                    {it.default ? ` · ${t("blocchi.config.default", { phase: it.default })}` : ""}
                  </span>
                  {it.problem && <span className="block text-[12px] text-flag">{it.problem}</span>}
                </td>
                <td className="px-3 py-2">
                  {tl.can_edit ? (
                    <span className="flex flex-wrap items-center gap-2">
                      <Select
                        id={id}
                        className="field w-auto"
                        value={it.until}
                        disabled={set.isPending}
                        onChange={(e) => set.mutate({ key: it.key, until: e.target.value })}
                      >
                        <option value="">{t("blocchi.config.always")}</option>
                        {tl.phases.map((p) => (
                          <option key={p} value={p}>
                            {t("blocchi.config.untilPhase", { phase: p })}
                          </option>
                        ))}
                      </Select>
                      {savedKey === it.key && !set.isPending && (
                        <span role="status" className="text-[12px] text-muted">
                          {t("blocchi.config.saved")}
                        </span>
                      )}
                    </span>
                  ) : (
                    <span id={id}>
                      {it.until ? t("blocchi.config.untilPhase", { phase: it.until }) : t("blocchi.config.always")}
                    </span>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
      <ErrorNote error={set.error} />
    </section>
  );
}

/** La proposta dei blocchi nella scheda di un elemento, per chi la può decidere. */
export function PropostaBlocchiElemento({
  elementKey,
  typeKey,
  typeName,
}: {
  elementKey: string;
  typeKey: string;
  typeName: string;
}) {
  const q = useQuery({
    queryKey: blocchiKeys.element(elementKey),
    queryFn: () => blocchiApi.element(elementKey),
    retry: false,
  });
  const [done, setDone] = useState(false);
  const items = q.data?.proposal ?? [];
  if (done || items.length === 0) return null;
  return <PropostaBlocchi typeKey={typeKey} typeName={typeName} items={items} onDone={() => setDone(true)} />;
}
