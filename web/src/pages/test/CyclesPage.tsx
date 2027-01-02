// Cicli di test (/test/cycles?status=&q=): i casi da eseguire assegnati a me, i cicli aperti e quelli
// chiusi o importati da ALM, con i numeri. «Nuovo ciclo» chiede applicazione, versione, ambiente e
// numero di change, gli stessi dati con cui certificazione e gate trovano i test.
import { useState } from "react";
import { api } from "../../api";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { PageHeader, useMe } from "../../shell";
import { Dialog } from "../../components/work-ui";
import { testingApi, type CycleBrief, type CycleInput } from "../../api/testingApi";
import { CountsBar, OutcomeTag, RoleNote, TestNav } from "./ui";
import { KindProjectFields, kindName } from "./Acceptance";
import { CYCLE_KINDS } from "../../api/testingApi";
import type { Key } from "../../i18n/core";
import { environmentName } from "../../components/environments";
import { usePages } from "../../components/Pages";
import { useAddressDraft } from "../../lib/useAddressDraft";
import { cyclesEmpty, type CyclesEmpty } from "./cyclesEmpty";

export type CyclesSearch = {
  status?: string;
  q?: string;
  kind?: string;
  app?: string;
  change?: string;
  version?: string;
  progetto?: string;
};
const EMPTY_TEXT: Record<CyclesEmpty, Key> = {
  filtered: "testing.cycles.none_filtered",
  open: "testing.cycles.none_open",
  closed: "testing.cycles.none_closed",
  none: "testing.cycles.empty",
};

/** Il server dice se il numero di change è noto (testmgmt/cycles.go, ChangeKnown). */
type Known = { change_known?: boolean };

export function CyclesPage({ search }: { search: CyclesSearch }) {
  const t = useT();
  const nav = useNavigate();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canWrite = perms.includes("*") || perms.includes("testing.write");
  const canExecute = perms.includes("*") || perms.includes("testing.execute");
  const status = search.status ?? "open";
  const [text, setText] = useAddressDraft(search.q ?? "");
  const list = useQuery({
    queryKey: ["testing", "cycles", status, search.q ?? "", search.kind ?? "", search.app ?? "", search.progetto ?? ""],
    queryFn: () =>
      testingApi.cycles({
        project: search.progetto,
        status: status === "all" ? "" : status,
        q: search.q,
        kind: search.kind,
        application: search.app,
      }),
  });
  const mine = useQuery({ queryKey: ["testing", "mine"], queryFn: testingApi.mine });
  const [creating, setCreating] = useState(false);
  const go = (patch: Partial<CyclesSearch>) =>
    nav({ to: "/test/cycles", search: { ...search, ...patch }, replace: true });
  const my = mine.data?.items ?? [];
  const myPage = usePages(my, "", 20);
  const [issuesOnly, setIssuesOnly] = useState(false);
  const [review, setReview] = useState(false);
  const [limit, setLimit] = useState(50);
  const today = new Date();
  const day = [
    today.getFullYear(),
    String(today.getMonth() + 1).padStart(2, "0"),
    String(today.getDate()).padStart(2, "0"),
  ].join("-");
  const context = !!search.app && !!search.version;
  // Dal pannello rilasci arriva una chiave (ARC-…), dal gate un id.
  // Il selettore lavora con id e deve riconoscere entrambi anche senza cicli precedenti.
  const source = useQuery({
    queryKey: ["element", search.app],
    queryFn: () => api.element(search.app!),
    enabled: context,
    retry: false,
  });
  const app = source.data?.element.type === "application" ? source.data.element : undefined;
  const label = app?.title ?? (search.app && !/^[0-9a-f]{8}-/i.test(search.app) ? search.app : "");
  const rank = (c: CycleBrief) =>
    !context
      ? 0
      : c.version.toLowerCase() !== search.version!.toLowerCase()
        ? 2
        : search.change && c.change_number !== search.change
          ? 1
          : 0;
  const cycles = [...(list.data?.items ?? [])].sort((a, b) => rank(a) - rank(b));
  const pending = cycles.filter(
    (c) =>
      c.status === "open" &&
      (!c.kind ||
        !c.change_number ||
        (c.ends_on && c.ends_on < day) ||
        (c.kind === "acceptance" && c.acceptance_status !== "signed")),
  );
  const initial: CycleInput | undefined = context
    ? {
        application: app?.id ?? search.app,
        change_number: search.change,
        version: search.version,
        kind: CYCLE_KINDS.find((k) => k === search.kind) ?? "",
      }
    : undefined;
  const issues = cycles.filter((c) => c.counts.failed > 0 || c.counts.blocked > 0);
  const shown = review ? pending : issuesOnly ? issues : cycles;
  return (
    <div>
      <PageHeader
        path={t("testing.path")}
        title={t("testing.cycles.title")}
        actions={
          canWrite ? (
            <button type="button" className="btn btn-primary" onClick={() => setCreating(true)}>
              {t("testing.cycle.new")}
            </button>
          ) : undefined
        }
      />
      <div className="flex flex-col gap-5 px-4 pb-8 md:px-7">
        {search.progetto && (
          <button className="btn self-start" onClick={() => go({ progetto: undefined })}>
            {t("knowledge.source.project", { key: search.progetto })} ×
          </button>
        )}
        <TestNav active="cicli" />
        {context ? (
          <section
            className="flex flex-col gap-2 rounded border border-rule bg-sel/30 p-4"
            data-testid="release-test-scope"
          >
            <strong>
              {label && label + " · "}
              {t("testing.qa.context", { version: search.version!, change: search.change || "—" })}
            </strong>
            <span>{t("testing.qa.scope")}</span>
            <div className="flex flex-wrap gap-4">
              {search.change && (
                <Link to="/change/$number/certification" params={{ number: search.change }}>
                  {t("testing.qa.cert")}
                </Link>
              )}
              <Link to="/test/cycles" search={{}}>
                {t("testing.qa.clear")}
              </Link>
            </div>
          </section>
        ) : (
          <p className="m-0 max-w-3xl text-muted">{t("testing.cycles.intro")}</p>
        )}
        {!canWrite && (
          <RoleNote text={canExecute ? t("testing.plans.cicli.onlyNew") : t("testing.plans.cicli.viewOnly")} />
        )}

        {!context && my.length > 0 && (
          <section className="flex flex-col gap-2" aria-label={t("testing.mine.title")}>
            <SectionTitle aside={<span className="text-[12px] text-muted tabular">{my.length}</span>}>
              {t("testing.mine.title")}
            </SectionTitle>
            <ul className="m-0 flex list-none flex-col p-0">
              {myPage.items.map((it) => (
                <li key={it.id} className="flex flex-wrap items-baseline gap-x-3 gap-y-1 border-b border-hair py-2">
                  <span className="font-mono text-[12px] text-accent">{it.case_key}</span>
                  <span className="min-w-0 flex-[1_1_12rem] break-words">{it.case_title}</span>
                  <Link to="/test/cycles/$id" params={{ id: it.cycle.id }} className="text-[12px] text-muted">
                    {it.cycle.name}
                  </Link>
                  <OutcomeTag outcome={it.status} />
                  <StartButton itemId={it.id} resume={!!it.open_run_id} />
                </li>
              ))}
            </ul>
            {myPage.controls}
          </section>
        )}

        <div className="flex flex-wrap items-end gap-2">
          <label className="flex flex-col gap-1">
            <span className="label">{t("testing.cycles.status")}</span>
            <Select className="field" value={status} onChange={(e) => go({ status: e.target.value })}>
              <option value="open">{t("testing.cycles.open")}</option>
              <option value="closed">{t("testing.cycles.closed")}</option>
              <option value="all">{t("testing.cycles.all")}</option>
            </Select>
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{t("test.kind.label")}</span>
            <Select
              className="field"
              value={search.kind ?? ""}
              onChange={(e) => go({ kind: e.target.value || undefined })}
            >
              <option value="">{t("test.kind.any")}</option>
              {CYCLE_KINDS.map((k) => (
                <option key={k} value={k}>
                  {t(`test.kind.${k}` as Key)}
                </option>
              ))}
              <option value="none">{t("test.kind.none")}</option>
            </Select>
          </label>
          <form
            className="flex flex-1 flex-wrap items-end gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              go({ q: text.trim() || undefined });
            }}
          >
            <label className="flex min-w-[12rem] flex-1 flex-col gap-1">
              <span className="label">{t("testing.plan.search")}</span>
              <input
                className="field"
                type="search"
                value={text}
                onChange={(e) => setText(e.target.value)}
                placeholder={t("testing.cycles.searchHint")}
              />
            </label>
            <button className="btn">{t("testing.plan.find")}</button>
          </form>
        </div>
        {list.isPending && <Loading />}
        <ErrorNote error={list.error ?? mine.error} />
        {list.data && (
          <section className="flex flex-col gap-2" aria-label={t("testing.cycles.list")}>
            <div className="ux-switch flex-wrap" role="group" aria-label={t("testing.cycles.list")}>
              <button
                type="button"
                aria-pressed={!issuesOnly && !review}
                onClick={() => {
                  setReview(false);
                  setIssuesOnly(false);
                }}
              >
                {t("ux.allCycles")} · {cycles.length}
              </button>
              <button
                type="button"
                aria-pressed={issuesOnly}
                onClick={() => {
                  setReview(false);
                  setIssuesOnly(true);
                }}
              >
                {t("ux.testIssues")} · {issues.length}
              </button>
              <button
                type="button"
                aria-pressed={review}
                onClick={() => {
                  setReview(true);
                  setIssuesOnly(false);
                }}
              >
                {t("testing.qa.review")} · {pending.length}
              </button>
            </div>
            {shown.length === 0 && cycles.length > 0 && <p role="status">{t("ux.none")}</p>}
            {cycles.length === 0 && (
              <div className="flex flex-wrap items-center gap-x-3 gap-y-2 text-muted">
                <span>{t(EMPTY_TEXT[cyclesEmpty(search, status)])}</span>
                {status === "open" && (
                  <button type="button" className="btn" onClick={() => go({ status: "all" })}>
                    {t("testing.cycles.look_all")}
                  </button>
                )}
              </div>
            )}
            {cycles.length > 0 && issuesOnly && !issues.length && (
              <p role="status" className="m-0 text-muted">
                {t("ux.none")}
              </p>
            )}
            <ul className="m-0 flex list-none flex-col p-0">
              {shown.slice(0, limit).map((c) => (
                <CycleRow
                  key={c.id}
                  c={c}
                  badge={
                    context
                      ? t(
                          rank(c) === 0
                            ? "testing.qa.exact"
                            : rank(c) === 1
                              ? "testing.qa.check"
                              : "testing.qa.previous",
                        )
                      : c.status !== "open"
                        ? ""
                        : c.ends_on && c.ends_on < day
                          ? t("testing.qa.due")
                          : !c.kind || !c.change_number
                            ? t("testing.qa.missing")
                            : ""
                  }
                />
              ))}
            </ul>
            {shown.length > limit && (
              <button className="btn self-start" onClick={() => setLimit((n) => n + 50)}>
                {t("testing.qa.more")} · {shown.length - limit}
              </button>
            )}
          </section>
        )}
      </div>
      {creating && (
        <CycleDialog initial={initial} sourceKey={search.app} sourceApp={app} onClose={() => setCreating(false)} />
      )}
    </div>
  );
}

function CycleRow({ c, badge }: { c: CycleBrief; badge: string }) {
  const t = useT();
  const where = [
    c.application?.title,
    c.version && t("testing.cycle.versionShort", { v: c.version }),
    c.environment && environmentName(c.environment),
    c.change_number,
  ]
    .filter(Boolean)
    .join(" · ");
  return (
    <li className="grid gap-x-4 gap-y-1 border-b border-hair py-2.5 md:grid-cols-[minmax(0,1fr)_16rem]">
      <span className="flex min-w-0 flex-col">
        <span className="flex flex-wrap items-baseline gap-2">
          <Link
            to="/test/cycles/$id"
            params={{ id: c.id }}
            className="inline-flex min-h-8 items-center font-semibold text-accent no-underline hover:underline"
          >
            {c.name}
          </Link>
          {c.origin === "import" && (
            <span className="border border-hair px-1 text-[10.5px] text-muted">{t("testing.origin.import")}</span>
          )}
          {c.kind && (
            <span className="border border-hair px-1 text-[10.5px] text-muted" data-testid="ciclo-tipo">
              {kindName(t, c.kind)}
            </span>
          )}
          {c.acceptance_status === "signed" && (
            <span className="border border-ok px-1 text-[10.5px] text-ok">{t("test.acc.status.signed")}</span>
          )}
          {c.status === "closed" && c.origin !== "import" && (
            <span className="border border-hair px-1 text-[10.5px] text-muted">{t("testing.cycles.closedTag")}</span>
          )}
          {c.mine > 0 && (
            <span className="text-[11.5px] text-accent">{t("testing.cycles.mine", { count: c.mine })}</span>
          )}
        </span>
        {badge && <span className="text-[13px] font-semibold text-muted">{badge}</span>}
        <span className="text-[12px] text-muted">
          {where || "—"}
          {(c.starts_on || c.ends_on) && (
            <>
              {" "}
              · {date(c.starts_on)} → {date(c.ends_on)}
            </>
          )}
        </span>
      </span>
      <CountsBar c={c.counts} />
    </li>
  );
}

/** Avvia o riprende l'esecuzione e apre il runner. */
export function StartButton({ itemId, resume, small = true }: { itemId: string; resume: boolean; small?: boolean }) {
  const t = useT();
  const nav = useNavigate();
  const m = useSingleSubmission({
    mutationFn: () => testingApi.startRun(itemId),
    onSuccess: (r) => void nav({ to: "/test/runs/$id", params: { id: r.id } }),
  });
  return (
    <>
      <button
        type="button"
        className={`btn ${small ? "py-1 text-[12.5px]" : "btn-primary min-h-[44px]"}`}
        disabled={m.isPending}
        onClick={() => m.mutate()}
      >
        {resume ? t("testing.run.resume") : t("testing.run.start")}
      </button>
      {m.error && <ErrorNote error={m.error} />}
    </>
  );
}

/** Nuovo ciclo o modifica di quello esistente. */
export function CycleDialog({
  cycle,
  initial,
  sourceKey,
  sourceApp,
  onClose,
}: {
  sourceKey?: string;
  sourceApp?: { id: string; title: string };
  initial?: CycleInput;
  cycle?: import("../../api/testingApi").CycleView;
  onClose: () => void;
}) {
  const t = useT();
  const nav = useNavigate();
  const qc = useQueryClient();
  const [f, setF] = useState<CycleInput>({
    name: cycle?.name ?? "",
    application: cycle?.application?.id ?? "",
    version: cycle?.version ?? "",
    environment: cycle?.environment ?? "",
    change_number: cycle?.change_number ?? "",
    starts_on: cycle?.starts_on ?? "",
    ends_on: cycle?.ends_on ?? "",
    description: cycle?.description ?? "",
    kind: cycle?.kind ?? "",
    project: cycle?.project?.id ?? "",
    ...initial,
  });
  const application = f.application === sourceKey && sourceApp ? sourceApp.id : f.application;
  const set = (k: keyof CycleInput, v: string) => setF((x) => ({ ...x, [k]: v }));
  // Il numero di change che Regia non conosce: un refuso stacca i test da certificazione e gate.
  // Dopo il salvataggio il dialogo resta aperto con l'avviso, finché non si corregge o si conferma.
  const [unknown, setUnknown] = useState<{ id: string; number: string } | null>(
    cycle && (cycle as Known).change_known === false ? { id: cycle.id, number: cycle.change_number } : null,
  );
  const done = (id: string) => {
    onClose();
    if (!cycle) void nav({ to: "/test/cycles/$id", params: { id } });
  };
  const m = useSingleSubmission({
    mutationFn: () => {
      const input = { ...f, application };
      return cycle || unknown ? testingApi.updateCycle(cycle?.id ?? unknown!.id, input) : testingApi.createCycle(input);
    },
    onSuccess: (c) => {
      void qc.invalidateQueries({ queryKey: ["testing"] });
      if ((c as Known).change_known === false) setUnknown({ id: c.id, number: c.change_number });
      else done(c.id);
    },
  });
  const field = (k: keyof CycleInput, label: string, extra: Record<string, unknown> = {}) => (
    <label className="flex flex-col gap-1">
      <span className="label">{label}</span>
      <input className="field" value={(f[k] as string) ?? ""} onChange={(e) => set(k, e.target.value)} {...extra} />
    </label>
  );
  return (
    <Dialog title={cycle ? t("testing.cycle.editTitle") : t("testing.cycle.newTitle")} onClose={onClose} wide>
      <form
        className="flex flex-col gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          m.mutate();
        }}
      >
        {cycle && ["signed", "requested"].includes(cycle.acceptance_status) && (
          <p role="status">{t("testing.qa.locked")}</p>
        )}
        {field("name", t("testing.cycle.name"), { required: true, maxLength: 300 })}
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.case.application")}</span>
          <EntitySelect
            kind="application"
            className="field"
            noneLabel={t("testing.case.noApplication")}
            hints={
              cycle?.application
                ? { [cycle.application.id]: cycle.application.title }
                : sourceApp
                  ? { [sourceApp.id]: sourceApp.title }
                  : undefined
            }
            value={application ?? ""}
            onChange={(v) => set("application", v)}
          />
        </label>
        <KindProjectFields f={f} set={set} cycle={cycle} />
        <div className="grid gap-3 md:grid-cols-2">
          {field("version", t("testing.cycle.version"), { maxLength: 200 })}
          {field("environment", t("testing.cycle.environment"), { maxLength: 120 })}
        </div>
        {/* i18n-ok: classi CSS, non testo */}
        {field("change_number", t("testing.cycle.change"), {
          maxLength: 120,
          placeholder: "CHG0045120",
          className: "field font-mono uppercase",
        })}
        <span className="-mt-2 text-[12px] text-muted">{t("testing.cycle.changeHint")}</span>
        {unknown && unknown.number === (f.change_number ?? "").trim().toUpperCase() && (
          <div
            role="alert"
            className="-mt-1 flex flex-col gap-1.5 border-l-[3px] border-flag bg-sel/40 px-3 py-2"
            data-testid="change-sconosciuto"
          >
            <span className="text-[13px]">{t("selectors.ciclo.sconosciuto", { number: unknown.number })}</span>
            <button type="button" className="btn self-start" onClick={() => done(unknown.id)}>
              {t("selectors.ciclo.vaBene")}
            </button>
          </div>
        )}
        <div className="grid gap-3 md:grid-cols-2">
          {field("starts_on", t("testing.cycle.startsOn"), { type: "date" })}
          {field("ends_on", t("testing.cycle.endsOn"), { type: "date" })}
        </div>
        <label className="flex flex-col gap-1">
          <span className="label">{t("testing.cycle.description")}</span>
          <textarea
            className="field min-h-[3.5rem]"
            maxLength={20000}
            value={f.description ?? ""}
            onChange={(e) => set("description", e.target.value)}
          />
        </label>
        <ErrorNote error={m.error} />
        <div className="flex gap-2">
          <button className="btn btn-primary min-h-[44px]" disabled={m.isPending || !(f.name ?? "").trim()}>
            {cycle ? t("testing.common.save") : t("testing.cycle.create")}
          </button>
          <button type="button" className="btn min-h-[44px]" onClick={onClose}>
            {t("testing.common.cancel")}
          </button>
        </div>
      </form>
    </Dialog>
  );
}
