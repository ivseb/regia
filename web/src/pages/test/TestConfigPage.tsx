// Configurazione della gestione dei test (/configurazione/test): lo strumento dei test
// dell'organizzazione (ALM, Regia o entrambi) con le eccezioni per applicazione, lo spazio dei
// casi automatici e come mandare i risultati JUnit dalla pipeline.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect, Select } from "../../select";
import { ErrorNote, Loading, SectionTitle } from "../../ui";
import { useT } from "../../i18n/react";
import { PageHeader } from "../../shell";
import { testingApi, type TestSource } from "../../testingApi";

const SOURCES: TestSource[] = ["alm", "native", "both"];

export function TestConfigPage() {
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
      <PageHeader path={t("testing.config.path")} title={t("testing.config.title")} />
      <div className="flex max-w-[860px] flex-col gap-6 px-4 pb-8 md:px-7">
        <p className="m-0 text-muted">{t("testing.config.intro")}</p>
        {st.isPending && <Loading />}
        <ErrorNote error={st.error ?? save.error} />
        {d && (
          <>
            <section className="flex flex-col gap-2" aria-label={t("testing.config.source")}>
              <SectionTitle>{t("testing.config.source")}</SectionTitle>
              <fieldset className="m-0 flex flex-col gap-2 border-0 p-0" disabled={!admin || save.isPending}>
                <legend className="sr-only">{t("testing.config.source")}</legend>
                {SOURCES.map((s) => (
                  <label key={s} className={`flex items-start gap-3 border p-3 ${d.source === s ? "border-fg" : "border-hair"}`}>
                    <input type="radio" name="source" className="mt-1" checked={d.source === s} onChange={() => save.mutate({ source: s })} />
                    <span className="flex flex-col gap-0.5">
                      <span className="font-semibold">{t(`testing.config.src.${s}`)}</span>
                      <span className="text-[12.5px] text-muted">{t(`testing.config.src.${s}.d`)}</span>
                    </span>
                  </label>
                ))}
              </fieldset>
              <p className="m-0 text-[12.5px] text-muted">
                {t("testing.config.now", { integrations: d.alm.integrations, sets: d.alm.test_sets, cases: d.native.cases, cycles: d.native.cycles })}{" "}
                <Link to="/configurazione/integrazioni/alm">{t("testing.config.almLink")}</Link>
              </p>
            </section>

            <AppOverrides admin={admin} />

            <section className="flex flex-col gap-2" aria-label={t("testing.config.junit")}>
              <SectionTitle>{t("testing.config.junit")}</SectionTitle>
              <p className="m-0">{t("testing.config.junitIntro")}</p>
              <label className="flex max-w-sm flex-col gap-1">
                <span className="label">{t("testing.config.junitSpace")}</span>
                <Select className="field" disabled={!admin || save.isPending} value={d.junit_space ?? ""} onChange={(e) => save.mutate({ junit_space: e.target.value })}>
                  <option value="">{t("testing.config.junitSpaceAuto")}</option>
                  {(spaces.data?.items ?? []).map((s) => (
                    <option key={s.key} value={s.key}>
                      {s.name} ({s.key})
                    </option>
                  ))}
                </Select>
              </label>
              <pre className="m-0 overflow-x-auto border border-hair bg-sel p-3 font-mono text-[12px] leading-relaxed">{t("testing.config.curl", { origin: window.location.origin })}</pre>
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
              <button type="button" className="text-[12px] text-muted underline hover:text-danger" onClick={() => m.mutate({ ref: a.application.id, src: "" })}>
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
