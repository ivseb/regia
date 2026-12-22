// Configurazione della gestione dei test (/settings/test): lo strumento dei test
// dell'organizzazione (ALM, Regia o entrambi) con le eccezioni per applicazione, lo spazio dei
// casi automatici e come mandare i risultati JUnit dalla pipeline.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { PageHeader } from "../../shell";
import { CYCLE_KINDS, testingApi, type CycleKind, type ExitCriteria, type TestSource } from "../../api/testingApi";
import type { Key } from "../../i18n/core";

const SOURCES: TestSource[] = ["alm", "native", "both"];

export function TestConfigPage() {
  return <TestConfigPageForm />;
}

export function TestConfigPageForm({ embedded = false }: { embedded?: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const st = useQuery({ queryKey: ["testing", "settings"], queryFn: testingApi.settings });
  const spaces = useQuery({ queryKey: ["testing", "spaces"], queryFn: testingApi.spaces });
  const save = useMutation({
    mutationFn: (p: { source?: TestSource; junit_space?: string }) => testingApi.saveSettings(p),
    onSuccess: (r) => qc.setQueryData(["testing", "settings"], r),
  });
  const d = st.data;
  const admin = !!d?.can.admin;
  return (
    <div>
      {!embedded && (
        <PageHeader
          path={t("testing.config.path")}
          title={t("testing.config.title")}
          aiuto={t("testing.config.intro")}
        />
      )}
      <div className="flex max-w-[860px] flex-col gap-6 px-4 pb-8 md:px-7">
        {st.isPending && <Loading />}
        <ErrorNote error={st.error ?? save.error} />
        {d && (
          <>
            <section className="flex flex-col gap-2" aria-label={t("testing.config.source")}>
              <SectionTitle>{t("testing.config.source")}</SectionTitle>
              <fieldset className="m-0 flex flex-col gap-2 border-0 p-0" disabled={!admin || save.isPending}>
                <legend className="sr-only">{t("testing.config.source")}</legend>
                {SOURCES.map((s) => (
                  <label
                    key={s}
                    className={`flex items-start gap-3 border p-3 ${d.source === s ? "border-fg" : "border-hair"}`}
                  >
                    <input
                      type="radio"
                      name="source"
                      className="mt-1"
                      checked={d.source === s}
                      onChange={() => save.mutate({ source: s })}
                    />
                    <span className="flex flex-col gap-0.5">
                      <span className="font-semibold">{t(`testing.config.src.${s}`)}</span>
                      <span className="text-[12.5px] text-muted">{t(`testing.config.src.${s}.d`)}</span>
                    </span>
                  </label>
                ))}
              </fieldset>
              <p className="m-0 text-[12.5px] text-muted">
                {t("testing.config.now", {
                  integrations: d.alm.integrations,
                  sets: d.alm.test_sets,
                  cases: d.native.cases,
                  cycles: d.native.cycles,
                })}{" "}
                <Link to="/settings/integrations/alm">{t("testing.config.almLink")}</Link>
              </p>
            </section>

            <AppOverrides admin={admin} />

            <ExitDefaults admin={admin} defaults={d.exit_defaults ?? {}} />

            <section className="flex flex-col gap-2" aria-label={t("testing.config.junit")}>
              <SectionTitle>{t("testing.config.junit")}</SectionTitle>
              <p className="m-0">{t("testing.config.junitIntro")}</p>
              <label className="flex max-w-sm flex-col gap-1">
                <span className="label">{t("testing.config.junitSpace")}</span>
                <Select
                  className="field"
                  disabled={!admin || save.isPending}
                  value={d.junit_space ?? ""}
                  onChange={(e) => save.mutate({ junit_space: e.target.value })}
                >
                  <option value="">{t("testing.config.junitSpaceAuto")}</option>
                  {(spaces.data?.items ?? []).map((s) => (
                    <option key={s.key} value={s.key}>
                      {s.name} ({s.key})
                    </option>
                  ))}
                </Select>
              </label>
              <pre className="m-0 overflow-x-auto border border-hair bg-sel p-3 font-mono text-[12px] leading-relaxed">
                {t("testing.config.curl", { origin: window.location.origin })}
              </pre>
              <p className="m-0 text-[12.5px] text-muted">{t("testing.config.junitHint")}</p>
            </section>
          </>
        )}
      </div>
    </div>
  );
}

function AppOverrides({ admin }: { admin: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const st = useQuery({ queryKey: ["testing", "settings"], queryFn: testingApi.settings });
  const [app, setApp] = useState("");
  const [source, setSource] = useState<TestSource>("native");
  const m = useMutation({
    mutationFn: ({ ref, src }: { ref: string; src: TestSource | "" }) => testingApi.setAppSource(ref, src),
    onSuccess: (r) => {
      qc.setQueryData(["testing", "settings"], r);
      setApp("");
    },
  });
  const items = st.data?.applications ?? [];
  return (
    <section className="flex flex-col gap-2" aria-label={t("testing.config.apps")}>
      <SectionTitle>{t("testing.config.apps")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("testing.config.appsIntro")}</p>
      {items.length === 0 && <p className="m-0 text-muted">{t("testing.config.appsNone")}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((a) => (
          <li key={a.application.id} className="flex flex-wrap items-center gap-3 border-b border-hair py-2">
            <Link to="/e/$key" params={{ key: a.application.key }} className="min-w-0 flex-1 break-words text-fg">
              {a.application.title}
            </Link>
            <span className="text-[13px]">{t(`testing.config.src.${a.source}`)}</span>
            {admin && (
              <button
                type="button"
                className="text-[12px] text-muted underline hover:text-danger"
                onClick={() => m.mutate({ ref: a.application.id, src: "" })}
              >
                {t("testing.config.appsRemove")}
              </button>
            )}
          </li>
        ))}
      </ul>
      {admin && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (app) m.mutate({ ref: app, src: source });
          }}
        >
          <label className="flex min-w-[14rem] flex-1 flex-col gap-1">
            <span className="label">{t("testing.case.application")}</span>
            <EntitySelect kind="application" className="field" value={app} onChange={(v) => setApp(v)} />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{t("testing.config.source")}</span>
            <Select className="field" value={source} onChange={(e) => setSource(e.target.value as TestSource)}>
              {SOURCES.map((s) => (
                <option key={s} value={s}>
                  {t(`testing.config.src.${s}`)}
                </option>
              ))}
            </Select>
          </label>
          <button className="btn" disabled={!app || m.isPending}>
            {t("testing.config.appsAdd")}
          </button>
        </form>
      )}
      <ErrorNote error={m.error} />
    </section>
  );
}

const nz = (x: string): number | undefined => (x.trim() === "" ? undefined : Math.max(0, Math.floor(Number(x))));

/** Criteri di uscita predefiniti dell'organizzazione, uno per tipo di ciclo. */
function ExitDefaults({ admin, defaults }: { admin: boolean; defaults: Record<string, ExitCriteria> }) {
  const t = useT();
  return (
    <section className="flex flex-col gap-2" aria-label={t("test.exit.title")} data-testid="criteri-predefiniti">
      <SectionTitle>{t("test.exit.defaultsTitle")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("test.exit.defaultsIntro")}</p>
      {CYCLE_KINDS.map((k) => (
        <KindDefaults
          key={`${k}-${JSON.stringify(defaults[k] ?? {})}`}
          kind={k}
          admin={admin}
          value={defaults[k] ?? {}}
        />
      ))}
    </section>
  );
}

function KindDefaults({ kind, admin, value }: { kind: CycleKind; admin: boolean; value: ExitCriteria }) {
  const t = useT();
  const qc = useQueryClient();
  const [v, setV] = useState({
    pct: value.min_executed_pct?.toString() ?? "",
    failed: value.max_failed?.toString() ?? "",
    blocked: value.max_blocked?.toString() ?? "",
    crit: value.max_open_defects?.critical?.toString() ?? "",
    high: value.max_open_defects?.high?.toString() ?? "",
    med: value.max_open_defects?.medium?.toString() ?? "",
    req: !!value.requirements_covered,
  });
  const m = useMutation({
    mutationFn: (c: ExitCriteria) => testingApi.saveSettings({ exit_defaults: { [kind]: c } }),
    onSuccess: (r) => qc.setQueryData(["testing", "settings"], r),
  });
  const set = (k: keyof typeof v, x: string) => setV((o) => ({ ...o, [k]: x }));
  const f = (k: "pct" | "failed" | "blocked" | "crit" | "high" | "med", label: string) => (
    <label className="flex flex-col gap-1">
      <span className="label">{label}</span>
      <input
        className="field"
        type="number"
        min={0}
        inputMode="numeric"
        disabled={!admin}
        value={v[k]}
        onChange={(e) => set(k, e.target.value)}
      />
    </label>
  );
  return (
    <details className="border border-hair p-3">
      <summary className="cursor-pointer font-semibold">{t(`test.kind.${kind}` as Key)}</summary>
      <form
        className="mt-3 flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          m.mutate({
            min_executed_pct: Math.min(100, nz(v.pct) ?? 100),
            max_failed: nz(v.failed),
            max_blocked: nz(v.blocked),
            max_open_defects: { critical: nz(v.crit), high: nz(v.high), medium: nz(v.med) },
            requirements_covered: v.req,
          });
        }}
      >
        <div className="grid gap-3 md:grid-cols-3">
          {f("pct", t("test.exit.minExecuted"))}
          {f("failed", t("test.exit.maxFailed"))}
          {f("blocked", t("test.exit.maxBlocked"))}
          {f("crit", t("test.exit.defectsCritical"))}
          {f("high", t("test.exit.defectsHigh"))}
          {f("med", t("test.exit.defectsMedium"))}
        </div>
        <label className="flex items-center gap-2 text-[13px]">
          <input
            type="checkbox"
            disabled={!admin}
            checked={v.req}
            onChange={(e) => setV((o) => ({ ...o, req: e.target.checked }))}
          />
          {t("test.exit.requirements")}
        </label>
        <ErrorNote error={m.error} />
        {admin && (
          <div className="flex flex-wrap gap-2">
            <button className="btn" disabled={m.isPending}>
              {t("testing.common.save")}
            </button>
            <button type="button" className="btn" disabled={m.isPending} onClick={() => m.mutate({})}>
              {t("test.exit.reset")}
            </button>
          </div>
        )}
      </form>
    </details>
  );
}
