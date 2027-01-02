// Test di sicurezza (/security/test): le scadenze secondo la criticità delle applicazioni, con la prenotazione di un
// test, e l'elenco dei test con la richiesta di uno nuovo.
import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { PageHeader } from "../../shell";
import { DevsecopsTabs } from "../../components/portfolio-ui";
import { sectestApi, TEST_KINDS, type TestKind } from "../../api/sectestApi";

const STAGES = ["requested", "preparing", "planned", "running", "concluded", "cancelled"] as const;

/** Tipo e stato scelti stanno nell'indirizzo: aprendo un test e tornando indietro l'elenco è come lo si era lasciato. */
export type SecurityListSearch = { kind?: string; stage?: string };

export function SecurityTestList({ search }: { search: SecurityListSearch }) {
  const t = useT();
  const nav = useNavigate();
  const kind = TEST_KINDS.find((k) => k === search.kind) ?? "";
  const stage = STAGES.find((s) => s === search.stage) ?? "";
  const go = (patch: SecurityListSearch) =>
    void nav({ to: "/security/test", search: { ...search, ...patch }, replace: true });
  const list = useQuery({
    queryKey: ["sectest", "list", kind, stage],
    queryFn: () => sectestApi.list({ kind, stage }),
  });
  return (
    <div>
      <PageHeader path={t("security.path")} title={t("security.title")} aiuto={t("security.intro")} />
      <DevsecopsTabs />
      <div className="flex max-w-[980px] flex-col gap-6 px-4 pt-5 pb-8 md:px-7">
        <Due />
        <section className="flex flex-col gap-2" aria-label={t("security.list")}>
          <SectionTitle>{t("security.list")}</SectionTitle>
          <div className="flex flex-wrap gap-3">
            <label className="flex flex-col gap-1">
              <span className="label">{t("security.f.kind")}</span>
              <Select className="field" value={kind} onChange={(e) => go({ kind: e.target.value || undefined })}>
                <option value="">{t("security.all")}</option>
                {TEST_KINDS.map((k) => (
                  <option key={k} value={k}>
                    {t(`security.kind.${k}`)}
                  </option>
                ))}
              </Select>
            </label>
            <label className="flex flex-col gap-1">
              <span className="label">{t("security.f.stage")}</span>
              <Select className="field" value={stage} onChange={(e) => go({ stage: e.target.value || undefined })}>
                <option value="">{t("security.all")}</option>
                {STAGES.map((s) => (
                  <option key={s} value={s}>
                    {t(`security.stage.${s}`)}
                  </option>
                ))}
              </Select>
            </label>
          </div>
          {list.isPending && <Loading />}
          <ErrorNote error={list.error} />
          {list.data && list.data.items.length === 0 && (
            <p className="m-0 text-muted">{t(kind || stage ? "security.list.none_filtered" : "security.list.none")}</p>
          )}
          <ul className="m-0 flex list-none flex-col p-0">
            {(list.data?.items ?? []).map((x) => (
              <li key={x.id} className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b border-hair py-2">
                <Link to="/security/test/$key" params={{ key: x.key }} className="font-mono text-[12.5px]">
                  {x.key}
                </Link>
                <span className="min-w-0 flex-[1_1_12rem] break-words">
                  {t(`security.kind.${x.kind}`)} · {x.applications.map((a) => a.code ?? a.key).join(", ")}
                </span>
                <span className="flex flex-wrap items-baseline gap-x-3 gap-y-1 text-[12.5px]">
                  <span>{t(`security.stage.${x.stage}`)}</span>
                  {x.outcome && <span className="text-muted">{t(`security.outcome.${x.outcome}`)}</span>}
                  {x.open_findings > 0 && (
                    <span className="text-danger">{t("security.list.openFindings", { n: x.open_findings })}</span>
                  )}
                </span>
              </li>
            ))}
          </ul>
        </section>
        <NewTest />
      </div>
    </div>
  );
}

function Due() {
  const t = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const due = useQuery({ queryKey: ["sectest", "due"], queryFn: () => sectestApi.due(60) });
  const book = useMutation({
    mutationFn: (p: { app: string; kind: TestKind }) => sectestApi.book(p.app, p.kind),
    onSuccess: (v) => {
      void qc.invalidateQueries({ queryKey: ["sectest"] });
      void nav({ to: "/security/test/$key", params: { key: v.key } });
    },
  });
  const items = (due.data?.items ?? []).filter((x) => x.status !== "ok");
  return (
    <section className="flex flex-col gap-2" aria-label={t("security.due")}>
      <SectionTitle>{t("security.due")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("security.due.intro")}</p>
      {due.isPending && <Loading />}
      <ErrorNote error={due.error ?? book.error} />
      {due.data && items.length === 0 && <p className="m-0 text-muted">{t("security.due.none")}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((x) => (
          <li
            key={`${x.application.id}-${x.kind}`}
            className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b border-hair py-2"
          >
            <Link to="/e/$key" params={{ key: x.application.key }} className="min-w-0 flex-[1_1_12rem] break-words">
              {x.application.code ?? x.application.key} · {t(`security.kind.${x.kind}`)}
            </Link>
            <span className={`text-[12.5px] ${x.status === "overdue" ? "text-danger" : "text-muted"}`}>
              {t(`security.due.${x.status}`, { date: x.due_on ?? "", days: x.days_left ?? 0 })}
            </span>
            {x.booked ? (
              <Link to="/security/test/$key" params={{ key: x.booked.key }} className="text-[12.5px]">
                {t("security.due.booked", { key: x.booked.key })}
              </Link>
            ) : (
              <button
                type="button"
                className="btn"
                disabled={book.isPending}
                onClick={() => book.mutate({ app: x.application.id, kind: x.kind })}
              >
                {t("security.due.book")}
              </button>
            )}
          </li>
        ))}
      </ul>
    </section>
  );
}

function NewTest() {
  const t = useT();
  const nav = useNavigate();
  const qc = useQueryClient();
  const [kind, setKind] = useState<TestKind>("pentest");
  const [apps, setApps] = useState<string[]>([]);
  const [provider, setProvider] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const m = useMutation({
    mutationFn: () =>
      sectestApi.create({
        kind,
        applications: apps,
        provider,
        window_from: from || undefined,
        window_to: to || undefined,
      }),
    onSuccess: (v) => {
      void qc.invalidateQueries({ queryKey: ["sectest"] });
      void nav({ to: "/security/test/$key", params: { key: v.key } });
    },
  });
  return (
    <section className="flex flex-col gap-2" aria-label={t("security.new")}>
      <SectionTitle>{t("security.new")}</SectionTitle>
      <form
        className="grid grid-cols-1 gap-3 md:grid-cols-2"
        onSubmit={(e) => {
          e.preventDefault();
          m.mutate();
        }}
      >
        <label className="flex flex-col gap-1">
          <span className="label">{t("security.f.kind")}</span>
          <Select className="field" value={kind} onChange={(e) => setKind(e.target.value as TestKind)}>
            {TEST_KINDS.map((k) => (
              <option key={k} value={k}>
                {t(`security.kind.${k}`)}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("security.f.applications")}</span>
          <EntitySelect kind="application" multiple value={apps} onChange={setApps} className="field" />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("security.f.provider")}</span>
          <input className="field" value={provider} onChange={(e) => setProvider(e.target.value)} />
        </label>
        <div className="grid grid-cols-2 gap-2">
          <label className="flex flex-col gap-1">
            <span className="label">{t("security.f.windowFrom")}</span>
            <input className="field" type="date" value={from} onChange={(e) => setFrom(e.target.value)} />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{t("security.f.windowTo")}</span>
            <input className="field" type="date" value={to} onChange={(e) => setTo(e.target.value)} />
          </label>
        </div>
        <div className="md:col-span-2">
          <button className="btn btn-primary" disabled={apps.length === 0 || m.isPending}>
            {t("security.new.submit")}
          </button>
        </div>
      </form>
      <ErrorNote error={m.error} />
    </section>
  );
}
