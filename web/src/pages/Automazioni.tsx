// Configurazione → Automazioni (docs/automazioni.md): le impostazioni delle automazioni
// dell'organizzazione e il registro delle esecuzioni delle regole dei processi, con i filtri per
// esito, processo e periodo. Solo per chi amministra i processi (process.admin).
import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, processEditorApi, type AutomationOutcome, type AutomationRun, type AutomationSettings } from "../api";
import { PageHeader } from "../shell";
import { ErrorNote, Loading, SectionTitle } from "../ui";
import { Select } from "../select";
import { useT } from "../i18n/react";
import type { Key } from "../i18n/core";
import { fmtDateTime } from "../i18n/format";
import { eventPhrase } from "./processEditor/rulePhrases";

/** Filtri della pagina, anche nell'indirizzo: ?esito=…&processo=…&giorni=… */
export type AutomazioniSearch = { esito?: Esito; processo?: string; giorni?: number };
export const ESITI = ["problems", "applied", "not_applied", "error"] as const;
export type Esito = (typeof ESITI)[number];
export const PERIODI = [1, 7, 30, 90, 0] as const;
const PERIODO_PREDEFINITO = 30;

const OUTCOME: Record<AutomationOutcome, Key> = {
  applied: "configurazione.automazioni.esito.applied",
  not_applied: "configurazione.automazioni.esito.not_applied",
  error: "configurazione.automazioni.esito.error",
};
const OUTCOME_CLASS: Record<AutomationOutcome, string> = {
  applied: "text-ok",
  not_applied: "font-semibold",
  error: "font-semibold text-danger",
};

export function AutomazioniPage({ search }: { search: AutomazioniSearch }) {
  const t = useT();
  return (
    <>
      <PageHeader
        path={t("configurazione.path.processes")}
        title={t("configurazione.automazioni.titolo")}
        actions={
          <Link to="/processi" className="btn no-underline">
            {t("configurazione.automazioni.processi")}
          </Link>
        }
      />
      <div className="flex min-w-0 flex-col gap-8 px-4 pb-12 md:px-7">
        <p className="m-0 max-w-3xl text-muted">{t("configurazione.automazioni.intro")}</p>
        <Impostazioni />
        <Esecuzioni search={search} />
      </div>
    </>
  );
}

// ---------------------------------------------------------------------------
// Impostazioni

function Impostazioni() {
  const t = useT();
  const q = useQuery({ queryKey: ["automation-settings"], queryFn: processEditorApi.automationSettings, retry: false });
  return (
    <section
      className="flex min-w-0 flex-col gap-4"
      aria-labelledby="automazioni-impostazioni"
      data-testid="automazioni-impostazioni"
    >
      <SectionTitle>
        <span id="automazioni-impostazioni">{t("configurazione.automazioni.impostazioni")}</span>
      </SectionTitle>
      <ErrorNote error={q.error} />
      {!q.data && !q.error && <Loading rows={3} />}
      {q.data && <ImpostazioniForm s={q.data} />}
    </section>
  );
}

const ORE = Array.from({ length: 24 }, (_, h) => h);

function ImpostazioniForm({ s }: { s: AutomationSettings }) {
  const t = useT();
  const qc = useQueryClient();
  const [enabled, setEnabled] = useState(s.enabled);
  const [hour, setHour] = useState(s.run_hour);
  const [max, setMax] = useState(String(s.max_per_run));
  const save = useMutation({
    mutationFn: () =>
      processEditorApi.setAutomationSettings({ enabled, run_hour: hour, max_per_run: Number.parseInt(max, 10) || 0 }),
    onSuccess: (res) => qc.setQueryData(["automation-settings"], res),
  });
  return (
    <form
      className="flex min-w-0 max-w-3xl flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <label className="flex items-start gap-3">
        <input
          type="checkbox"
          role="switch"
          className="mt-0.5 size-5 shrink-0 accent-[var(--accent)]"
          checked={enabled}
          onChange={(e) => setEnabled(e.target.checked)}
        />
        <span className="flex min-w-0 flex-col">
          <span className="font-semibold">{t("configurazione.automazioni.accese")}</span>
          <span className="text-[12px] text-muted">{t("configurazione.automazioni.acceseAiuto")}</span>
        </span>
      </label>
      {!enabled && (
        <p className="m-0 border-l-4 border-rule pl-3 text-[13px]" role="status">
          {t("configurazione.automazioni.sospese")}
        </p>
      )}
      <div className="flex flex-wrap gap-4">
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("configurazione.automazioni.ora")}</span>
          <Select
            aria-label={t("configurazione.automazioni.ora")}
            className="field w-32"
            value={String(hour)}
            onChange={(e) => setHour(Number(e.target.value))}
          >
            {ORE.map((h) => (
              <option key={h} value={String(h)}>
                {`${String(h).padStart(2, "0")}:00`}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("configurazione.automazioni.tetto")}</span>
          <input
            type="number"
            min={1}
            max={5000}
            step={1}
            className="field w-32"
            value={max}
            onChange={(e) => setMax(e.target.value)}
          />
        </label>
      </div>
      <p className="m-0 text-[12px] text-muted">{t("configurazione.automazioni.oraAiuto")}</p>
      <span className="flex items-center gap-3">
        <button className="btn btn-primary" disabled={save.isPending}>
          {t("configurazione.automazioni.salva")}
        </button>
        {save.isSuccess && (
          <span role="status" className="text-[12.5px] text-ok">
            {t("configurazione.automazioni.salvate")}
          </span>
        )}
      </span>
      <ErrorNote error={save.error} />
    </form>
  );
}

// ---------------------------------------------------------------------------
// Esecuzioni

function Esecuzioni({ search }: { search: AutomazioniSearch }) {
  const t = useT();
  const nav = useNavigate();
  const esito = search.esito ?? "";
  const processo = search.processo ?? "";
  const giorni = search.giorni ?? PERIODO_PREDEFINITO;
  const set = (patch: Partial<AutomazioniSearch>) =>
    nav({
      to: "/configurazione/automazioni",
      search: (prev: AutomazioniSearch) => {
        const next: AutomazioniSearch = { ...prev, ...patch };
        if (!next.esito) delete next.esito;
        if (!next.processo) delete next.processo;
        if (next.giorni === PERIODO_PREDEFINITO) delete next.giorni;
        return next;
      },
      replace: true,
    });
  const processes = useQuery({ queryKey: ["processes"], queryFn: api.processes, retry: false });
  const list = useInfiniteQuery({
    queryKey: ["automation-runs", esito, processo, giorni],
    queryFn: ({ pageParam }) =>
      processEditorApi.automationRuns({
        status: esito || undefined,
        process: processo || undefined,
        days: giorni,
        before: pageParam,
        limit: 50,
      }),
    initialPageParam: undefined as number | undefined,
    getNextPageParam: (last) => (last.more ? last.items.at(-1)?.id : undefined),
    retry: false,
  });
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  const procs = processes.data?.items ?? [];
  return (
    <section
      className="flex min-w-0 flex-col gap-4"
      aria-labelledby="automazioni-esecuzioni"
      data-testid="automazioni-esecuzioni"
    >
      <SectionTitle>
        <span id="automazioni-esecuzioni">{t("configurazione.automazioni.esecuzioni")}</span>
      </SectionTitle>
      <div className="flex flex-wrap gap-3" role="group" aria-label={t("configurazione.automazioni.filtri")}>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("configurazione.automazioni.filtroEsito")}</span>
          <Select
            aria-label={t("configurazione.automazioni.filtroEsito")}
            className="field w-56 max-w-full"
            value={esito}
            onChange={(e) => set({ esito: (e.target.value || undefined) as Esito | undefined })}
          >
            <option value="">{t("configurazione.automazioni.tutti")}</option>
            {ESITI.map((x) => (
              <option key={x} value={x}>
                {t(`configurazione.automazioni.filtro.${x}`)}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("configurazione.automazioni.filtroProcesso")}</span>
          <Select
            aria-label={t("configurazione.automazioni.filtroProcesso")}
            className="field w-64 max-w-full"
            value={processo}
            onChange={(e) => set({ processo: e.target.value || undefined })}
          >
            <option value="">{t("configurazione.automazioni.tutti")}</option>
            {!!processo && !procs.some((p) => p.key === processo) && <option value={processo}>{processo}</option>}
            {procs.map((p) => (
              <option key={p.key} value={p.key}>
                {p.name}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("configurazione.automazioni.filtroPeriodo")}</span>
          <Select
            aria-label={t("configurazione.automazioni.filtroPeriodo")}
            className="field w-48 max-w-full"
            value={String(giorni)}
            onChange={(e) => set({ giorni: Number(e.target.value) })}
          >
            {PERIODI.map((d) => (
              <option key={d} value={String(d)}>
                {d === 0
                  ? t("configurazione.automazioni.periodoSempre")
                  : t("configurazione.automazioni.periodo", { count: d })}
              </option>
            ))}
          </Select>
        </label>
      </div>
      <ErrorNote error={list.error} />
      {list.isPending && <Loading rows={4} />}
      {list.isSuccess && items.length === 0 && (
        <p className="m-0 text-muted" role="status" data-testid="automazioni-vuoto">
          {t("configurazione.automazioni.vuoto")}
        </p>
      )}
      {items.length > 0 && (
        <ul className="m-0 flex min-w-0 list-none flex-col p-0" data-testid="automazioni-elenco">
          {items.map((r) => (
            <Riga key={r.id} r={r} />
          ))}
        </ul>
      )}
      {list.hasNextPage && (
        <button
          type="button"
          className="btn self-start"
          disabled={list.isFetchingNextPage}
          onClick={() => list.fetchNextPage()}
        >
          {t("configurazione.automazioni.altre")}
        </button>
      )}
    </section>
  );
}

function Riga({ r }: { r: AutomationRun }) {
  const t = useT();
  const chi = r.system
    ? t("configurazione.automazioni.giro")
    : r.actor
      ? t("configurazione.automazioni.causataDa", { name: r.actor })
      : "";
  return (
    <li className="flex min-w-0 flex-col gap-1 border-b border-hair py-2.5" data-testid="automazioni-esecuzione">
      <span className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-0.5">
        <span className={`text-[13px] ${OUTCOME_CLASS[r.status]}`} data-testid="automazioni-esito">
          {t(OUTCOME[r.status])}
        </span>
        <span className="min-w-0 font-semibold [overflow-wrap:anywhere]">{r.rule_name || r.rule_key}</span>
        {r.process_key && (
          <Link
            to="/processi/$key"
            params={{ key: r.process_key }}
            search={{ regola: r.rule_key }}
            className="min-w-0 text-[12.5px] text-accent [overflow-wrap:anywhere]"
          >
            {r.process_name || r.process_key}
          </Link>
        )}
      </span>
      <span className="flex min-w-0 flex-wrap items-baseline gap-x-2">
        <Link
          to="/e/$key"
          params={{ key: r.element_key }}
          className="inline-flex min-w-0 items-center font-mono text-[12.5px] text-accent max-md:min-h-10"
        >
          {r.element_key}
        </Link>
        <span className="min-w-0 [overflow-wrap:anywhere]">{r.element_title}</span>
      </span>
      <span className="flex min-w-0 flex-wrap gap-x-3 text-[12px] text-muted">
        <span>{fmtDateTime(r.at)}</span>
        <span className="[overflow-wrap:anywhere]">
          {t("configurazione.automazioni.quando", { event: eventPhrase(t, r.event) })}
        </span>
        {r.occurrence && <span>{t("configurazione.automazioni.occorrenza", { date: r.occurrence })}</span>}
        {chi && <span className="[overflow-wrap:anywhere]">{chi}</span>}
      </span>
      {r.note && <span className="text-[12.5px] [overflow-wrap:anywhere]">{r.note}</span>}
    </li>
  );
}
