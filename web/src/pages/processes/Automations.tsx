// Configurazione → Automazioni (docs/automations.md): le impostazioni delle automazioni
// dell'organizzazione e il registro delle esecuzioni delle regole dei processi, con i filtri per
// esito, processo e periodo. Solo per chi amministra i processi (process.admin).
import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, processEditorApi, type AutomationOutcome, type AutomationRun, type AutomationSettings } from "../../api";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { fmtDateTime } from "../../i18n/format";
import { eventPhrase } from "../processEditor/rulePhrases";

/** Filtri della pagina, anche nell'indirizzo: ?outcome=…&process=…&days=… */
export type AutomationsSearch = { outcome?: Esito; process?: string; days?: number };
export const ESITI = ["problems", "applied", "not_applied", "error"] as const;
export type Esito = (typeof ESITI)[number];
export const PERIODI = [1, 7, 30, 90, 0] as const;
const PERIODO_PREDEFINITO = 30;

const OUTCOME: Record<AutomationOutcome, Key> = {
  applied: "settings.automazioni.esito.applied",
  not_applied: "settings.automazioni.esito.not_applied",
  error: "settings.automazioni.esito.error",
};
const OUTCOME_CLASS: Record<AutomationOutcome, string> = {
  applied: "text-ok",
  not_applied: "font-semibold",
  error: "font-semibold text-danger",
};

export function AutomazioniPage({ search }: { search: AutomationsSearch }) {
  const t = useT();
  return (
    <>
      <PageHeader
        path={t("settings.path.processes")}
        title={t("settings.automazioni.titolo")}
        actions={
          <Link to="/processes" className="btn no-underline">
            {t("settings.automazioni.processes")}
          </Link>
        }
      />
      <div className="flex min-w-0 flex-col gap-8 px-4 pb-12 md:px-7">
        <p className="m-0 max-w-3xl text-muted">{t("settings.automazioni.intro")}</p>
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
        <span id="automazioni-impostazioni">{t("settings.automazioni.impostazioni")}</span>
      </SectionTitle>
      <ErrorNote error={q.error} />
      {!q.data && !q.error && <Loading rows={3} />}
      {q.data && <SettingsForm s={q.data} />}
    </section>
  );
}

const ORE = Array.from({ length: 24 }, (_, h) => h);

function SettingsForm({ s }: { s: AutomationSettings }) {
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
          <span className="font-semibold">{t("settings.automazioni.turnedOn")}</span>
          <span className="text-[12px] text-muted">{t("settings.automazioni.onHelp")}</span>
        </span>
      </label>
      {!enabled && (
        <p className="m-0 border-l-4 border-rule pl-3 text-[13px]" role="status">
          {t("settings.automazioni.suspended_many")}
        </p>
      )}
      <div className="flex flex-wrap gap-4">
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("settings.automazioni.ora")}</span>
          <Select
            aria-label={t("settings.automazioni.ora")}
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
          <span className="label">{t("settings.automazioni.ceiling")}</span>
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
      <p className="m-0 text-[12px] text-muted">{t("settings.automazioni.timeHelp")}</p>
      <span className="flex items-center gap-3">
        <button className="btn btn-primary" disabled={save.isPending}>
          {t("settings.automazioni.salva")}
        </button>
        {save.isSuccess && (
          <span role="status" className="text-[12.5px] text-ok">
            {t("settings.automazioni.saved")}
          </span>
        )}
      </span>
      <ErrorNote error={save.error} />
    </form>
  );
}

// ---------------------------------------------------------------------------
// Esecuzioni

function Esecuzioni({ search }: { search: AutomationsSearch }) {
  const t = useT();
  const nav = useNavigate();
  const esito = search.outcome ?? "";
  const processo = search.process ?? "";
  const giorni = search.days ?? PERIODO_PREDEFINITO;
  const set = (patch: Partial<AutomationsSearch>) =>
    nav({
      to: "/settings/automations",
      search: (prev: AutomationsSearch) => {
        const next: AutomationsSearch = { ...prev, ...patch };
        if (!next.outcome) delete next.outcome;
        if (!next.process) delete next.process;
        if (next.days === PERIODO_PREDEFINITO) delete next.days;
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
        <span id="automazioni-esecuzioni">{t("settings.automazioni.executions")}</span>
      </SectionTitle>
      <div className="flex flex-wrap gap-3" role="group" aria-label={t("settings.automazioni.filtri")}>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("settings.automazioni.outcomeFilter")}</span>
          <Select
            aria-label={t("settings.automazioni.outcomeFilter")}
            className="field w-56 max-w-full"
            value={esito}
            onChange={(e) => set({ outcome: (e.target.value || undefined) as Esito | undefined })}
          >
            <option value="">{t("settings.automazioni.tutti")}</option>
            {ESITI.map((x) => (
              <option key={x} value={x}>
                {t(`settings.automazioni.filtro.${x}`)}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("settings.automazioni.processFilter")}</span>
          <Select
            aria-label={t("settings.automazioni.processFilter")}
            className="field w-64 max-w-full"
            value={processo}
            onChange={(e) => set({ process: e.target.value || undefined })}
          >
            <option value="">{t("settings.automazioni.tutti")}</option>
            {!!processo && !procs.some((p) => p.key === processo) && <option value={processo}>{processo}</option>}
            {procs.map((p) => (
              <option key={p.key} value={p.key}>
                {p.name}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("settings.automazioni.periodFilter")}</span>
          <Select
            aria-label={t("settings.automazioni.periodFilter")}
            className="field w-48 max-w-full"
            value={String(giorni)}
            onChange={(e) => set({ days: Number(e.target.value) })}
          >
            {PERIODI.map((d) => (
              <option key={d} value={String(d)}>
                {d === 0 ? t("settings.automazioni.periodAlways") : t("settings.automazioni.periodo", { count: d })}
              </option>
            ))}
          </Select>
        </label>
      </div>
      <ErrorNote error={list.error} />
      {list.isPending && <Loading rows={4} />}
      {list.isSuccess && items.length === 0 && (
        <p className="m-0 text-muted" role="status" data-testid="automazioni-vuoto">
          {t("settings.automazioni.vuoto")}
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
          {t("settings.automazioni.altre")}
        </button>
      )}
    </section>
  );
}

function Riga({ r }: { r: AutomationRun }) {
  const t = useT();
  const chi = r.system
    ? t("settings.automazioni.giro")
    : r.actor
      ? t("settings.automazioni.causedBy", { name: r.actor })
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
            to="/processes/$key"
            params={{ key: r.process_key }}
            search={{ rule: r.rule_key }}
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
          {t("settings.automazioni.quando", { event: eventPhrase(t, r.event) })}
        </span>
        {r.occurrence && <span>{t("settings.automazioni.occurrence", { date: r.occurrence })}</span>}
        {chi && <span className="[overflow-wrap:anywhere]">{chi}</span>}
      </span>
      {r.note && <span className="text-[12.5px] [overflow-wrap:anywhere]">{r.note}</span>}
    </li>
  );
}
