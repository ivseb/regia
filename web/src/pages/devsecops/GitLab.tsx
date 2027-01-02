import { proposals } from "./linkProposals";
import { TabRail } from "../../components/TabRail";
// Configurazione → Integrazioni → GitLab (DevSecOps, fase 5b): integrazioni con gitlab.com e
// GitLab self-managed, prova di connessione con gli scope del token, progetti dei gruppi
// con la proposta di associazione alle applicazioni, profili di pipeline con l'anteprima,
// stato delle sincronizzazioni. Solo classi e variabili del tema.
import { Select } from "../../components/select";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, api } from "../../api";
import {
  githubApi,
  type Preview,
  type Profile,
  type ProfileProblem,
  type Repository,
  type SyncStatus,
} from "../../api/githubApi";
import {
  gitlabApi,
  type GLIntegration,
  type GLIntegrationInput,
  type GLIntegrationList,
  type GLProject,
  type GLRun,
  type GLTestResult,
} from "../../api/gitlabApi";
import { PageHeader } from "../../shell";
import { ErrorNote, SectionTitle, ago, useSingleSubmission } from "../../components/ui";
import { ConfirmButton, CopyBox, KV, MutError, SidePanel, Tag, dateTime } from "../../components/adminUi";
import { DeleteIntegration } from "./DeleteIntegration";
import { useT } from "../../i18n/react";
import { ToolAccess } from "../connections/ToolAccess";
import { Trans } from "../../i18n/Trans";
import type { Key } from "../../i18n/core";
import { fmtNumber, fmtTime } from "../../i18n/format";

export type GitLabTab = "integrations" | "projects" | "profiles" | "syncs";
export const GITLAB_TABS: GitLabTab[] = ["integrations", "projects", "profiles", "syncs"];
const TAB_LABELS: Record<GitLabTab, Key> = {
  integrations: "gitlab.tab.integrazioni",
  projects: "gitlab.tab.progetti",
  profiles: "gitlab.tab.profili",
  syncs: "gitlab.tab.syncs",
};
const NEW = "nuovo";
const PATH = "/settings/integrations/gitlab";

const SYNC: Record<SyncStatus, { label: Key; tone: "ok" | "flag" | "danger" | "muted" }> = {
  running: { label: "gitlab.sync.running", tone: "muted" },
  ok: { label: "gitlab.sync.ok", tone: "ok" },
  partial: { label: "gitlab.sync.partial", tone: "flag" },
  error: { label: "gitlab.sync.error", tone: "danger" },
  rate_limited: { label: "gitlab.sync.rate_limited", tone: "flag" },
};
const TRIGGER: Record<GLRun["trigger"], Key> = {
  schedule: "gitlab.trigger.schedule",
  manual: "gitlab.trigger.manual",
  webhook: "gitlab.trigger.webhook",
};

type Search = { tab?: GitLabTab; sel?: string; integration?: string };

type PageProps = { tab: GitLabTab; sel?: string; integration?: string };

export function GitLabPage(p: PageProps) {
  const t = useT();
  return (
    <ToolAccess path={t("gitlab.path")} title="GitLab" /* i18n-ok: nome del prodotto */>
      <GitLabIntegrations {...p} />
    </ToolAccess>
  );
}

function GitLabIntegrations({ tab, sel, integration }: PageProps) {
  const t = useT();
  const navigate = useNavigate();
  const go = (s: Search) => navigate({ to: PATH, search: { tab, ...s } });
  const list = useQuery({ queryKey: ["gl-integrations"], queryFn: gitlabApi.list, refetchInterval: 10_000 });
  const items = list.data?.items ?? [];
  const current = items.find((i) => i.id === integration) ?? items[0];
  return (
    <>
      <PageHeader
        path={t("gitlab.path")}
        title="GitLab" /* i18n-ok: nome del prodotto */
        actions={
          tab === "integrations" ? (
            <button className="btn btn-primary" onClick={() => go({ sel: NEW })}>
              {t("gitlab.newIntegration")}
            </button>
          ) : undefined
        }
      />
      <TabRail>
        <div
          role="tablist"
          aria-label={t("gitlab.sections")}
          className="flex gap-6 overflow-x-auto border-b border-hair px-4 md:px-7"
        >
          {GITLAB_TABS.map((k) => (
            <Link
              key={k}
              to={PATH}
              search={{ tab: k, integration: integration }}
              role="tab"
              aria-selected={tab === k}
              className={`shrink-0 pb-2.5 no-underline ${tab === k ? "border-b-2 border-fg font-semibold text-fg" : "text-muted hover:text-fg"}`}
            >
              {t(TAB_LABELS[k])}
            </Link>
          ))}
        </div>
      </TabRail>
      {list.data && !list.data.storing && (
        <p className="mx-4 mt-4 max-w-[760px] border-l-2 border-flag pl-3 text-[13px] md:mx-7">
          {t("gitlab.notStoring")}
        </p>
      )}
      <ErrorNote error={list.error} />
      {tab === "integrations" && list.data && (
        <IntegrationsTab data={list.data} selected={sel} onSelect={(s) => go({ sel: s })} />
      )}
      {tab !== "integrations" && tab !== "profiles" && list.data && items.length === 0 && (
        <p className="px-4 py-6 text-muted md:px-7">
          <Trans
            k="gitlab.noIntegrationYet"
            slots={{
              link: (
                <Link to={PATH} search={{ tab: "integrations", sel: NEW }}>
                  {t("gitlab.tab.integrazioni")}
                </Link>
              ),
            }}
          />
        </p>
      )}
      {tab === "projects" && current && (
        <IntegrationPicker items={items} current={current} onPick={(id) => go({ integration: id })}>
          <ProjectsTab key={current.id} it={current} />
        </IntegrationPicker>
      )}
      {tab === "syncs" && current && (
        <IntegrationPicker items={items} current={current} onPick={(id) => go({ integration: id })}>
          <SyncTab key={current.id} it={current} />
        </IntegrationPicker>
      )}
      {tab === "profiles" && <ProfilesTab integrations={items} selected={sel} onSelect={(s) => go({ sel: s })} />}
    </>
  );
}

function IntegrationPicker({
  items,
  current,
  onPick,
  children,
}: {
  items: GLIntegration[];
  current: GLIntegration;
  onPick: (id: string) => void;
  children: ReactNode;
}) {
  const t = useT();
  return (
    <div className="flex flex-col gap-4 px-4 py-5 md:px-7">
      {items.length > 1 && (
        <label className="flex max-w-[420px] flex-col gap-1.5">
          <span className="label">{t("gitlab.integration")}</span>
          <Select className="field" value={current.id} onChange={(e) => onPick(e.target.value)}>
            {items.map((i) => (
              <option key={i.id} value={i.id}>
                {i.name}
              </option>
            ))}
          </Select>
        </label>
      )}
      {children}
    </div>
  );
}

function SyncTag({ status }: { status: SyncStatus | null }) {
  const t = useT();
  if (!status) return <Tag>{t("gitlab.neverSynced")}</Tag>;
  const s = SYNC[status];
  return <Tag tone={s.tone}>{t(s.label)}</Tag>;
}

function rateText(
  t: ReturnType<typeof useT>,
  r: { remaining: number; limit: number; reset: string } | null | undefined,
) {
  if (!r) return t("gitlab.rateNone");
  return t("gitlab.rate", {
    remaining: fmtNumber(r.remaining),
    limit: fmtNumber(r.limit),
    time: fmtTime(r.reset, { hour: "2-digit", minute: "2-digit" }),
  });
}

function lines(s: string): string[] {
  return s
    .split(/[\n,]/)
    .map((x) => x.trim())
    .filter(Boolean);
}

// ---------------------------------------------------------------------
// Integrazioni
// ---------------------------------------------------------------------

function IntegrationsTab({
  data,
  selected,
  onSelect,
}: {
  data: GLIntegrationList;
  selected?: string;
  onSelect: (s?: string) => void;
}) {
  const t = useT();
  const panel = useRef<HTMLDivElement>(null);
  const [secret, setSecret] = useState<string | null>(null);
  useEffect(() => {
    if (!selected || window.innerWidth >= 768) return;
    const t = setTimeout(() => panel.current?.scrollIntoView({ block: "start" }), 80);
    return () => clearTimeout(t);
  }, [selected]);
  const it = data.items.find((i) => i.id === selected);
  return (
    <div className="flex flex-wrap">
      <div className="flex min-w-0 flex-[999_1_480px] flex-col gap-5 px-4 py-5 md:px-7">
        <p className="m-0 max-w-[680px] text-muted">{t("gitlab.intro")}</p>
        {secret && (
          <CopyBox
            title={t("gitlab.secretTitle")}
            value={secret}
            note={t("gitlab.secretNote")}
            onDone={() => setSecret(null)}
          />
        )}
        <ul className="m-0 flex list-none flex-col p-0">
          {data.items.map((i) => (
            <li key={i.id} className={`border-b border-hair py-2.5 ${i.id === selected ? "bg-sel" : ""}`}>
              <button
                className="flex w-full flex-wrap items-baseline gap-x-2 text-left"
                aria-current={i.id === selected ? "true" : undefined}
                onClick={() => onSelect(i.id)}
              >
                <span className="font-medium hover:underline">{i.name}</span>
                {!i.active && <Tag>{t("gitlab.inactive")}</Tag>}
                <SyncTag status={i.sync.last_status} />
                {i.projects.suggested > 0 && (
                  <Tag tone="accent">{t("gitlab.toLink", { count: i.projects.suggested })}</Tag>
                )}
                <span className="ml-auto text-[12px] text-muted">
                  {i.sync.last_finished_at
                    ? t("gitlab.lastRead", { when: ago(i.sync.last_finished_at) })
                    : t("gitlab.neverRead")}
                </span>
              </button>
              <span
                className="block min-w-0 [overflow-wrap:anywhere] font-mono text-[11.5px] text-muted"
                title={i.config.base_url}
              >
                {i.config.base_url} · {[...(i.config.groups ?? []), ...(i.config.projects ?? [])].join(", ")}
              </span>
              <span className="block text-[12px] text-muted tabular">
                {t("gitlab.summary", { confirmed: i.projects.confirmed, total: i.projects.total })}
                {i.profile_name && (
                  <> · {t("gitlab.profileOf", { name: i.profile_name, version: i.profile_version ?? "" })}</>
                )}
              </span>
            </li>
          ))}
          {data.items.length === 0 && <li className="py-8 text-muted">{t("gitlab.noIntegrations")}</li>}
        </ul>
        <TokenHelp />
      </div>
      {selected && (
        <div ref={panel} className="flex min-w-0 scroll-mt-14 flex-[1_1_460px]">
          <SidePanel label={t("gitlab.panelLabel")} onClose={() => onSelect(undefined)}>
            {selected === NEW ? (
              <IntegrationForm data={data} onSaved={(id) => onSelect(id)} onCancel={() => onSelect(undefined)} />
            ) : it ? (
              <IntegrationPanel
                key={it.id}
                it={it}
                data={data}
                onSecret={setSecret}
                onDeleted={() => onSelect(undefined)}
              />
            ) : (
              <p className="text-muted">{t("gitlab.notFound")}</p>
            )}
          </SidePanel>
        </div>
      )}
    </div>
  );
}

function TokenHelp() {
  const t = useT();
  return (
    <section className="flex max-w-[680px] flex-col gap-2">
      <SectionTitle>{t("gitlab.tokenHelpTitle")}</SectionTitle>
      <ol className="m-0 flex list-decimal flex-col gap-1 pl-5">
        <li>
          <Trans k="gitlab.tokenHelp1" slots={{ add: <span className="font-medium">{t("gitlab.tokenAdd")}</span> }} />
        </li>
        <li>
          <Trans
            /* i18n-ok: nomi tecnici */ k="gitlab.tokenHelp2"
            slots={{
              role: <span className="font-mono text-[12px]">Reporter</span>,
              scope: <span className="font-mono text-[12px]">read_api</span>,
            }}
          />
        </li>
        <li>{t("gitlab.tokenHelp3")}</li>
        <li>{t("gitlab.tokenHelp4")}</li>
      </ol>
      <p className="m-0 text-muted">{t("gitlab.tokenHelpGuide")}</p>
    </section>
  );
}

function IntegrationForm({
  it,
  data,
  onSaved,
  onCancel,
}: {
  it?: GLIntegration;
  data: GLIntegrationList;
  onSaved: (id: string) => void;
  onCancel?: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const profiles = useQuery({ queryKey: ["gh-profiles"], queryFn: githubApi.profiles });
  const c = it?.config;
  const [name, setName] = useState(it?.name ?? "GitLab");
  const [baseURL, setBaseURL] = useState(c?.base_url.replace(/\/api\/v4$/, "") ?? "https://gitlab.com");
  const [groups, setGroups] = useState((c?.groups ?? []).join(", "));
  const [projects, setProjects] = useState((c?.projects ?? []).join("\n"));
  const [token, setToken] = useState("");
  const [hook, setHook] = useState("");
  const [interval, setInterval] = useState(c?.interval_minutes ?? 30);
  const [profileID, setProfileID] = useState(c?.profile_id ?? "");
  const [verdict, setVerdict] = useState(c?.verdict_check ?? "");
  const [env, setEnv] = useState(c?.release_environment ?? "");
  const [jobs, setJobs] = useState((c?.artifact_jobs ?? []).join(", "));
  const [priv, setPriv] = useState(c?.private_network ?? false);
  const [ca, setCA] = useState(c?.ca_certificate ?? "");
  const [archived, setArchived] = useState(c?.include_archived ?? false);
  const [active, setActive] = useState(it?.active ?? true);
  const [byProject, setByProject] = useState((c?.projects ?? []).length > 0 && (c?.groups ?? []).length === 0);
  const save = useSingleSubmission({
    mutationFn: async () => {
      const body: GLIntegrationInput = {
        name,
        active,
        base_url: baseURL,
        groups: byProject ? [] : lines(groups),
        projects: byProject ? lines(projects) : [],
        token: token || undefined,
        webhook_secret: hook || undefined,
        interval_minutes: Number(interval) || 30,
        profile_id: profileID,
        verdict_check: verdict,
        release_environment: env,
        artifact_jobs: lines(jobs),
        private_network: priv,
        ca_certificate: ca,
        include_archived: archived,
      };
      if (it) {
        await gitlabApi.update(it.id, body);
        return it.id;
      }
      return (await gitlabApi.create(body)).id;
    },
    onSuccess: (id) => {
      qc.invalidateQueries({ queryKey: ["gl-integrations"] });
      setToken("");
      setHook("");
      onSaved(id);
    },
  });
  const err = save.error instanceof ApiError ? save.error : null;
  const bad = (f: string) => err?.field === f;
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      {!it && <SectionTitle>{t("gitlab.newIntegration")}</SectionTitle>}
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("gitlab.name")}</span>
        <input
          className="field"
          required
          maxLength={80}
          value={name}
          aria-invalid={bad("name")}
          onChange={(e) => setName(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("gitlab.address")}</span>
        <input
          className="field font-mono"
          required
          value={baseURL}
          aria-invalid={bad("base_url")}
          onChange={(e) => setBaseURL(e.target.value)}
        />
        <span className="text-[12px] text-muted">{t("gitlab.addressHelp")}</span>
      </label>
      <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
        <legend className="label mb-1.5 p-0">{t("gitlab.what")}</legend>
        <label className="flex items-center gap-2">
          <input type="radio" name="scope" checked={!byProject} onChange={() => setByProject(false)} />{" "}
          {t("gitlab.scopeGroups")}
        </label>
        <label className="flex items-center gap-2">
          <input type="radio" name="scope" checked={byProject} onChange={() => setByProject(true)} />{" "}
          {t("gitlab.scopeProjects")}
        </label>
      </fieldset>
      {!byProject ? (
        <label className="flex flex-col gap-1.5">
          <span className="label">{t("gitlab.groups")}</span>
          <input
            className="field font-mono"
            required
            placeholder={t("gitlab.groupsPh")}
            value={groups}
            aria-invalid={bad("groups")}
            onChange={(e) => setGroups(e.target.value)}
          />
        </label>
      ) : (
        <label className="flex flex-col gap-1.5">
          <span className="label">{t("gitlab.projects")}</span>
          <textarea
            className="field min-h-12 font-mono text-[12px]"
            required
            placeholder={t("gitlab.projectsPh")}
            value={projects}
            aria-invalid={bad("projects")}
            onChange={(e) => setProjects(e.target.value)}
          />
        </label>
      )}
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("gitlab.tokenLabel")}</span>
        <input
          className="field font-mono"
          type="password"
          autoComplete="off"
          required={!it?.has_token}
          placeholder={it?.has_token ? t("gitlab.savedKeep") : "glpat-…"}
          value={token}
          aria-invalid={bad("token")}
          onChange={(e) => setToken(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("gitlab.profile")}</span>
        <Select
          className="field"
          value={profileID}
          aria-invalid={bad("profile_id")}
          onChange={(e) => setProfileID(e.target.value)}
        >
          <option value="">{t("gitlab.noProfile")}</option>
          {(profiles.data?.items ?? []).map((p) => (
            <option key={p.id} value={p.id}>
              {p.name} (v{p.version})
            </option>
          ))}
        </Select>
        <span className="text-[12px] text-muted">
          <Trans
            k="gitlab.profileHelp"
            slots={{
              link: (
                <Link to={PATH} search={{ tab: "profiles" }}>
                  {t("gitlab.profileHelpLink")}
                </Link>
              ),
            }}
          />
        </span>
      </label>
      <div className="flex flex-wrap gap-3">
        <label className="flex min-w-[140px] flex-1 flex-col gap-1.5">
          <span className="label">{t("gitlab.interval")}</span>
          <input
            className="field tabular"
            type="number"
            min={5}
            max={1440}
            value={interval}
            aria-invalid={bad("interval_minutes")}
            onChange={(e) => setInterval(Number(e.target.value))}
          />
        </label>
        <label className="flex min-w-[140px] flex-1 flex-col gap-1.5">
          <span className="label">{t("gitlab.verdictJob")}</span>
          <input
            className="field font-mono"
            placeholder={t("gitlab.verdictPh")}
            value={verdict}
            onChange={(e) => setVerdict(e.target.value)}
          />
        </label>
        <label className="flex min-w-[140px] flex-1 flex-col gap-1.5">
          <span className="label">{t("gitlab.env")}</span>
          <input
            className="field font-mono"
            placeholder={t("environments.pubblicata.field_empty")}
            title={t("environments.pubblicata.field_help")}
            value={env}
            aria-invalid={bad("release_environment")}
            onChange={(e) => setEnv(e.target.value)}
          />
        </label>
      </div>
      <details className="flex flex-col gap-3">
        <summary className="cursor-pointer text-muted">{t("gitlab.advanced")}</summary>
        <div className="mt-3 flex flex-col gap-3">
          <label className="flex flex-col gap-1.5">
            <span className="label">{t("gitlab.jobs")}</span>
            <input
              className="field font-mono"
              placeholder={t("gitlab.jobsPh")}
              value={jobs}
              aria-invalid={bad("artifact_jobs")}
              onChange={(e) => setJobs(e.target.value)}
            />
            <span className="text-[12px] text-muted">{t("gitlab.jobsHelp")}</span>
          </label>
          <label className="flex items-start gap-2">
            <input
              type="checkbox"
              className="mt-0.5"
              checked={priv}
              disabled={!data.allow_private && !priv}
              onChange={(e) => setPriv(e.target.checked)}
            />
            <span>
              {t("gitlab.internalNet")}
              <span className="block text-[12px] text-muted">
                {data.dev ? t("gitlab.devMode") : data.allow_private ? t("gitlab.allowPriv") : t("gitlab.noPriv")}
              </span>
            </span>
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="label">{t("gitlab.ca")}</span>
            <textarea
              className="field min-h-12 font-mono text-[12px]"
              placeholder="-----BEGIN CERTIFICATE-----"
              value={ca}
              aria-invalid={bad("ca_certificate")}
              onChange={(e) => setCA(e.target.value)}
            />
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="label">{t("gitlab.hook")}</span>
            <input
              className="field font-mono"
              type="password"
              autoComplete="off"
              placeholder={it?.has_webhook_secret ? t("gitlab.savedKeep") : t("gitlab.hookPh")}
              value={hook}
              aria-invalid={bad("webhook_secret")}
              onChange={(e) => setHook(e.target.value)}
            />
          </label>
          <label className="flex items-center gap-2">
            <input type="checkbox" checked={archived} onChange={(e) => setArchived(e.target.checked)} />{" "}
            {t("gitlab.archived")}
          </label>
        </div>
      </details>
      <label className="flex items-center gap-2">
        <input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} />{" "}
        {t("gitlab.auth.active")}
      </label>
      <ErrorNote error={save.error} />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {it ? t("gitlab.save") : t("gitlab.create")}
        </button>
        {onCancel && (
          <button type="button" className="btn" onClick={onCancel}>
            {t("gitlab.cancel")}
          </button>
        )}
      </div>
    </form>
  );
}

// Il percorso guidato: cosa è fatto e cosa manca, con il prossimo passo a un clic.
function Steps({ it, tested }: { it: GLIntegration; tested: GLTestResult | null }) {
  const t = useT();
  const steps: { done: boolean; label: string; to?: { tab: GitLabTab }; hint: string }[] = [
    { done: it.has_token, label: t("gitlab.step.token"), hint: t("gitlab.step.tokenHint") },
    {
      done: tested ? tested.ok : it.projects.total > 0,
      label: t("gitlab.step.tested"),
      hint: t("gitlab.step.testedHint"),
    },
    {
      done: it.projects.total > 0,
      label: t("gitlab.step.found"),
      to: { tab: "projects" },
      hint: t("gitlab.step.foundHint"),
    },
    {
      done: it.projects.confirmed > 0,
      label: t("gitlab.step.linked"),
      to: { tab: "projects" },
      hint: t("gitlab.step.linkedHint"),
    },
    {
      done: !!it.sync.last_finished_at && it.sync.last_status !== "error",
      label: t("gitlab.step.synced"),
      to: { tab: "syncs" },
      hint: t("gitlab.step.syncedHint"),
    },
  ];
  const next = steps.findIndex((s) => !s.done);
  if (next < 0) return null;
  return (
    <ol className="m-0 flex list-none flex-col gap-1 p-0" aria-label={t("gitlab.progress")}>
      {steps.map((s, i) => (
        <li key={s.label} className="flex items-baseline gap-2 text-[13px]">
          <span
            className={`w-4 shrink-0 text-center font-mono ${s.done ? "text-ok" : i === next ? "text-accent" : "text-muted"}`}
            aria-hidden
          >
            {s.done ? "✓" : i + 1}
          </span>
          <span className={s.done ? "text-muted" : i === next ? "font-medium" : "text-muted"}>
            {s.label}
            {i === next && (
              <>
                {" "}
                <span className="font-normal text-muted">
                  —{" "}
                  {s.to ? (
                    <Link to={PATH} search={{ tab: s.to.tab, integration: it.id }}>
                      {s.hint}
                    </Link>
                  ) : (
                    s.hint
                  )}
                </span>
              </>
            )}
          </span>
        </li>
      ))}
    </ol>
  );
}

function IntegrationPanel({
  it,
  data,
  onSecret,
  onDeleted,
}: {
  it: GLIntegration;
  data: GLIntegrationList;
  onSecret: (s: string) => void;
  onDeleted: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [result, setResult] = useState<GLTestResult | null>(null);
  const test = useMutation({ mutationFn: () => gitlabApi.test(it.id), onSuccess: setResult });
  const secret = useMutation({
    mutationFn: () => gitlabApi.webhookSecret(it.id),
    onSuccess: (r) => {
      onSecret(r.secret);
      qc.invalidateQueries({ queryKey: ["gl-integrations"] });
    },
  });
  const del = useMutation({
    mutationFn: () => gitlabApi.remove(it.id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["gl-integrations"] });
      onDeleted();
    },
  });
  const webhookURL = (data.base_url || window.location.origin) + it.webhook_path;
  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-col gap-1">
        <h2 className="m-0 text-[22px] font-bold">{it.name}</h2>
        <span className="text-[12px] text-muted">
          {t("gitlab.created", { date: dateTime(it.created_at), when: ago(it.updated_at) })}
        </span>
      </div>
      <Steps it={it} tested={result} />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary py-1.5" disabled={test.isPending} onClick={() => test.mutate()}>
          {test.isPending ? t("gitlab.testing") : t("gitlab.test")}
        </button>
        <Link className="btn py-1.5 no-underline" to={PATH} search={{ tab: "projects", integration: it.id }}>
          {t("gitlab.tab.progetti")}
        </Link>
        <Link className="btn py-1.5 no-underline" to={PATH} search={{ tab: "syncs", integration: it.id }}>
          {t("gitlab.tab.syncs")}
        </Link>
      </div>
      {result && (
        <div
          role="status"
          className={`flex flex-col gap-1 border-l-2 pl-3 ${result.ok ? "border-ok" : "border-danger"}`}
        >
          <span className={`font-semibold ${result.ok ? "text-ok" : "text-danger"}`}>{result.message}</span>
          {result.scopes.length > 0 && (
            <span className="flex flex-wrap gap-1">
              {result.scopes.map((s) => (
                <Tag key={s} tone={s === "read_api" ? "ok" : s.startsWith("read_") ? "muted" : "flag"}>
                  {s}
                </Tag>
              ))}
            </span>
          )}
          {result.details.map((d) => (
            <span key={d} className="text-[12.5px] text-muted">
              {d}
            </span>
          ))}
          {result.warnings.map((w) => (
            <span key={w} className="text-[12.5px] text-flag">
              {w}
            </span>
          ))}
        </div>
      )}
      <MutError errors={[test.error, secret.error, del.error]} />
      <dl className="m-0">
        <KV label={t("gitlab.tokenLabelShort")}>{it.has_token ? t("gitlab.tokenLine") : t("gitlab.tokenMissing")}</KV>
        <KV label="Webhook">
          <span className="block break-all font-mono text-[12px]">{webhookURL}</span>
          <span className="text-[12px] text-muted">
            {it.has_webhook_secret ? t("gitlab.secretSet") : t("gitlab.noSecret")}
          </span>
        </KV>
        <KV label={t("gitlab.lastReadLabel")}>
          <SyncTag status={it.sync.last_status} /> {it.sync.last_finished_at && dateTime(it.sync.last_finished_at)}
          {it.sync.last_error && <span className="block text-[12px] text-danger">{it.sync.last_error}</span>}
        </KV>
        <KV label={t("gitlab.rateLimits")}>{rateText(t, it.sync.rate_limit)}</KV>
      </dl>
      <div className="flex flex-wrap gap-2">
        <ConfirmButton
          label={it.has_webhook_secret ? t("gitlab.newSecret") : t("gitlab.genSecret")}
          confirm={it.has_webhook_secret ? t("gitlab.replaceSecret") : t("gitlab.generate")}
          pending={secret.isPending}
          onConfirm={() => secret.mutate()}
        />
        <DeleteIntegration
          name={it.name}
          active={it.active}
          contents={{ kind: "projects", links: it.projects }}
          pending={del.isPending}
          onConfirm={() => del.mutate()}
        />
      </div>
      <IntegrationForm key={it.updated_at} it={it} data={data} onSaved={() => undefined} />
    </div>
  );
}

// ---------------------------------------------------------------------
// Progetti
// ---------------------------------------------------------------------

const PROJECT_STATUS: Record<Repository["status"], { label: Key; tone: "ok" | "accent" | "muted" | "fg" }> = {
  confirmed: { label: "gitlab.status.confirmed", tone: "ok" },
  suggested: { label: "gitlab.status.suggested", tone: "accent" },
  none: { label: "gitlab.status.none", tone: "fg" },
  ignored: { label: "gitlab.status.ignored", tone: "muted" },
};

function ProjectsTab({ it }: { it: GLIntegration }) {
  const t = useT();
  const qc = useQueryClient();
  const projects = useQuery({ queryKey: ["gl-projects", it.id], queryFn: () => gitlabApi.projects(it.id) });
  const apps = useQuery({ queryKey: ["applications", ""], queryFn: () => api.applications("") });
  const [filter, setFilter] = useState<"tutti" | GLProject["status"]>("tutti");
  const [text, setText] = useState("");
  const [chosen, setChosen] = useState<string[]>([]);
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["gl-projects", it.id] });
    qc.invalidateQueries({ queryKey: ["gl-integrations"] });
  };
  const discover = useMutation({ mutationFn: () => gitlabApi.discover(it.id), onSuccess: refresh });
  const accept = useMutation({
    mutationFn: () => gitlabApi.accept(it.id, picked),
    onSuccess: () => {
      setChosen([]);
      refresh();
    },
  });
  const all = projects.data?.items ?? [];
  const items = all.filter(
    (r) =>
      (filter === "tutti" || r.status === filter) && (!text || r.full_name.toLowerCase().includes(text.toLowerCase())),
  );
  const { proposed, picked } = proposals(items, chosen);
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <button className="btn btn-primary py-1.5" disabled={discover.isPending} onClick={() => discover.mutate()}>
          {discover.isPending ? t("gitlab.reading") : t("gitlab.discover")}
        </button>
        <button
          className="btn py-1.5"
          disabled={accept.isPending || picked.length === 0}
          onClick={() => accept.mutate()}
        >
          {t("gitlab.confirmChosen", { count: picked.length })}
        </button>
        {proposed.length > 0 && (
          <button type="button" className="text-[12px] text-accent underline" onClick={() => setChosen(proposed)}>
            {t("gitlab.chooseAll")}
          </button>
        )}
        <input
          className="field ml-auto w-auto min-w-[140px]"
          type="search"
          aria-label={t("gitlab.searchAria")}
          placeholder={t("gitlab.searchPh")}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
        <Select
          className="field w-auto"
          aria-label={t("gitlab.filter")}
          value={filter}
          onChange={(e) => setFilter(e.target.value as typeof filter)}
        >
          <option value="tutti">{t("gitlab.f.all")}</option>
          <option value="suggested">{t("gitlab.f.suggested")}</option>
          <option value="none">{t("gitlab.f.none")}</option>
          <option value="confirmed">{t("gitlab.f.confirmed")}</option>
          <option value="ignored">{t("gitlab.f.ignored")}</option>
        </Select>
      </div>
      {discover.data && (
        <p role="status" className="m-0 text-[13px] text-muted">
          {t("gitlab.discovered", {
            found: discover.data.found,
            new: discover.data.new,
            suggested: discover.data.suggested,
          })}
          {discover.data.missing > 0 && t("gitlab.discoveredMissing", { missing: discover.data.missing })}.
        </p>
      )}
      <MutError errors={[discover.error, accept.error, projects.error]} />
      <p className="m-0 max-w-[720px] text-[13px] text-muted">{t("gitlab.projectsNote")}</p>
      <ul className="m-0 flex list-none flex-col border-t-2 border-rule p-0">
        {items.map((r) => (
          <ProjectRow
            key={r.id + r.status + (r.application?.id ?? "")}
            it={it}
            r={r}
            apps={(apps.data?.items ?? []).map((a) => ({
              id: a.id,
              label: `${a.name}${a.code ? ` · ${a.code}` : ""}`,
            }))}
            checked={chosen.includes(r.id)}
            onCheck={(on) => setChosen((c) => (on ? [...c, r.id] : c.filter((x) => x !== r.id)))}
            onChanged={refresh}
          />
        ))}
        {projects.data && items.length === 0 && (
          <li className="py-6 text-muted">
            {t(projects.data.items.length > 0 ? "connections.none_filtered" : "gitlab.noProjects")}
          </li>
        )}
      </ul>
    </div>
  );
}

function ProjectRow({
  it,
  r,
  apps,
  checked,
  onCheck,
  onChanged,
}: {
  it: GLIntegration;
  r: GLProject;
  apps: { id: string; label: string }[];
  checked: boolean;
  onCheck: (on: boolean) => void;
  onChanged: () => void;
}) {
  const t = useT();
  const [app, setApp] = useState(r.application?.id ?? r.suggestion?.application.id ?? "");
  const [svc, setSvc] = useState(r.service_name);
  const map = useMutation({
    mutationFn: (status: "confirmed" | "ignored" | "none") =>
      gitlabApi.mapProject(
        it.id,
        r.id,
        status === "confirmed" ? { status, application_id: app, service_name: svc } : { status },
      ),
    onSuccess: onChanged,
  });
  const st = PROJECT_STATUS[r.status];
  return (
    <li className={`flex flex-col gap-2 border-b border-hair py-3 ${r.missing ? "opacity-60" : ""}`}>
      <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        {r.status === "suggested" && (
          <input
            type="checkbox"
            aria-label={t("gitlab.choose", { name: r.full_name })}
            checked={checked}
            onChange={(e) => onCheck(e.target.checked)}
          />
        )}
        <a className="break-all font-mono text-[13px] font-medium" href={r.html_url} target="_blank" rel="noreferrer">
          {r.full_name}
        </a>
        <Tag tone={st.tone}>{t(st.label)}</Tag>
        {r.archived && <Tag>{t("gitlab.archivedTag")}</Tag>}
        {r.missing && <Tag tone="flag">{t("gitlab.missingTag")}</Tag>}
        {r.last_error && (
          <Tag tone="danger" title={r.last_error}>
            {t("gitlab.errorTag")}
          </Tag>
        )}
        <span className="ml-auto text-[12px] text-muted">
          {r.last_synced_at ? t("gitlab.readAgo", { when: ago(r.last_synced_at) }) : ""}
        </span>
      </div>
      {r.description && <span className="text-[12.5px] text-muted">{r.description}</span>}
      {r.status === "confirmed" && r.application && (
        <span className="text-[13px]">
          <Trans
            k="gitlab.confirmedLine"
            slots={{
              name: <span className="font-medium">{r.application.name}</span>,
              code: (
                <span className="font-mono text-[11.5px] text-muted">{r.application.code || r.application.key}</span>
              ),
              service: <span className="font-mono text-[12px]">{r.service_name}</span>,
            }}
          />
        </span>
      )}
      {r.status === "suggested" && r.suggestion && (
        <span className="text-[13px]">
          <Trans
            k="gitlab.suggestionLine"
            slots={{
              name: <span className="font-medium">{r.suggestion.application.name}</span>,
              score: (
                <span className="font-mono text-[11.5px] text-muted tabular">
                  {Math.round(r.suggestion.score * 100)}%
                </span>
              ),
              reason: <span className="text-muted">· {r.suggestion.reason}</span>,
            }}
          />
        </span>
      )}
      {r.last_error && <span className="break-words text-[12px] text-danger">{r.last_error}</span>}
      {r.status !== "confirmed" ? (
        <div className="flex flex-wrap items-end gap-2">
          <label className="flex min-w-[200px] flex-[2_1_220px] flex-col gap-1">
            <span className="label">{t("gitlab.application")}</span>
            <Select className="field" value={app} onChange={(e) => setApp(e.target.value)}>
              <option value="">{t("gitlab.pick")}</option>
              {apps.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.label}
                </option>
              ))}
            </Select>
          </label>
          <label className="flex min-w-[140px] flex-[1_1_160px] flex-col gap-1">
            <span className="label">{t("gitlab.service")}</span>
            <input className="field font-mono" value={svc} onChange={(e) => setSvc(e.target.value)} />
          </label>
          <button
            className="btn btn-primary py-1.5"
            disabled={!app || map.isPending}
            onClick={() => map.mutate("confirmed")}
          >
            {t("gitlab.link")}
          </button>
          {r.status !== "ignored" ? (
            <button className="btn py-1.5" disabled={map.isPending} onClick={() => map.mutate("ignored")}>
              {t("gitlab.ignore")}
            </button>
          ) : (
            <button className="btn py-1.5" disabled={map.isPending} onClick={() => map.mutate("none")}>
              {t("gitlab.resume")}
            </button>
          )}
        </div>
      ) : (
        <div>
          <button
            type="button"
            className="text-[12px] text-muted underline"
            disabled={map.isPending}
            onClick={() => map.mutate("none")}
          >
            {t("gitlab.unlink")}
          </button>
        </div>
      )}
      <MutError errors={[map.error]} />
    </li>
  );
}

// ---------------------------------------------------------------------
// Sincronizzazioni
// ---------------------------------------------------------------------

function SyncTab({ it }: { it: GLIntegration }) {
  const t = useT();
  const qc = useQueryClient();
  const runs = useQuery({
    queryKey: ["gl-runs", it.id],
    queryFn: () => gitlabApi.runs(it.id),
    refetchInterval: it.sync.running ? 2_000 : 10_000,
  });
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["gl-runs", it.id] });
    qc.invalidateQueries({ queryKey: ["gl-integrations"] });
  };
  const sync = useMutation({
    mutationFn: (full: boolean) => gitlabApi.sync(it.id, full),
    onSuccess: () => setTimeout(refresh, 600),
  });
  return (
    <div className="flex flex-col gap-5">
      <dl className="m-0 max-w-[760px]">
        <KV label={t("gitlab.state")}>
          <SyncTag status={it.sync.running ? "running" : it.sync.last_status} />{" "}
          {it.sync.last_finished_at && (
            <span className="text-muted">{t("gitlab.lastShort", { when: dateTime(it.sync.last_finished_at) })}</span>
          )}
          {it.sync.last_error && (
            <span className="block break-words text-[12px] text-danger">{it.sync.last_error}</span>
          )}
        </KV>
        <KV label={t("gitlab.next")}>
          {it.active
            ? it.sync.next_run_at
              ? dateTime(it.sync.next_run_at)
              : t("gitlab.withinMinute")
            : t("gitlab.deactivated")}
        </KV>
        <KV label={t("gitlab.intervalLabel")}>{t("gitlab.everyMinutes", { count: it.config.interval_minutes })}</KV>
        <KV label={t("gitlab.rateLimits")}>{rateText(t, it.sync.rate_limit)}</KV>
      </dl>
      <div className="flex flex-wrap gap-2">
        <button
          className="btn btn-primary py-1.5"
          disabled={sync.isPending || it.sync.running || !it.active}
          onClick={() => sync.mutate(false)}
        >
          {t("gitlab.syncNow")}
        </button>
        <ConfirmButton
          label={t("gitlab.rereadAll")}
          confirm={t("gitlab.rereadConfirm")}
          pending={sync.isPending}
          disabled={it.sync.running || !it.active}
          onConfirm={() => sync.mutate(true)}
        />
      </div>
      <MutError errors={[sync.error, runs.error]} />
      <section className="flex flex-col gap-2">
        <SectionTitle
          aside={<span className="font-mono text-[11.5px] text-muted tabular">{runs.data?.items.length ?? 0}</span>}
        >
          {t("gitlab.latest")}
        </SectionTitle>
        <ul className="m-0 flex list-none flex-col p-0">
          {(runs.data?.items ?? []).map((r) => (
            <RunRow key={r.id} r={r} />
          ))}
          {runs.data?.items.length === 0 && <li className="py-3 text-muted">{t("gitlab.noRuns")}</li>}
        </ul>
      </section>
    </div>
  );
}

function RunRow({ r }: { r: GLRun }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const s = r.stats;
  const notes = (s.errors?.length ?? 0) + (s.warnings?.length ?? 0);
  return (
    <li className="flex flex-col gap-0.5 border-b border-hair py-2">
      <div className="flex flex-wrap items-baseline gap-x-2">
        <SyncTag status={r.status} />
        <span className="font-medium">{t(TRIGGER[r.trigger])}</span>
        <span className="text-[12px] text-muted">{r.scope}</span>
        <span className="ml-auto font-mono text-[11.5px] text-muted tabular">{dateTime(r.started_at)}</span>
      </div>
      <span className="text-[12px] text-muted tabular">
        {t("gitlab.statsLine", {
          projects: s.projects,
          releases: s.releases,
          sboms: s.sboms,
          reports: s.vuln_reports,
          deployments: s.deployments,
          environments: s.environments,
          pipelines: s.pipelines,
          checks: s.check_runs,
          artifacts: s.artifacts,
          requests: s.requests,
          seconds: fmtNumber(s.duration_ms / 1000, { maximumFractionDigits: 1 }),
        })}
        {s.profile_version ? <> · {t("gitlab.profileVersion", { version: s.profile_version })}</> : null}
      </span>
      {r.error && <span className="break-words text-[12px] text-danger">{r.error}</span>}
      {notes > 0 && (
        <button
          type="button"
          className="self-start text-[12px] text-muted underline"
          aria-expanded={open}
          onClick={() => setOpen((o) => !o)}
        >
          {open ? t("gitlab.hideDetails") : t("gitlab.notes", { count: notes })}
        </button>
      )}
      {open && (
        <ul className="m-0 flex list-none flex-col gap-0.5 border-l-2 border-hair pl-3 text-[12px]">
          {(s.errors ?? []).map((e) => (
            <li key={e} className="break-words text-danger">
              {e}
            </li>
          ))}
          {(s.warnings ?? []).map((w) => (
            <li key={w} className="break-words text-muted">
              {w}
            </li>
          ))}
        </ul>
      )}
    </li>
  );
}

// ---------------------------------------------------------------------
// Profili di pipeline
// ---------------------------------------------------------------------

function ProfilesTab({
  integrations,
  selected,
  onSelect,
}: {
  integrations: GLIntegration[];
  selected?: string;
  onSelect: (s?: string) => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ["gh-profiles"], queryFn: githubApi.profiles });
  const presets = useQuery({ queryKey: ["gl-presets"], queryFn: gitlabApi.presets });
  const create = useSingleSubmission({
    mutationFn: (i: number) => {
      const p = presets.data!.presets[i];
      return githubApi.createProfile({ name: p.name, description: p.description, definition: p.definition });
    },
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["gh-profiles"] });
      onSelect(r.id);
    },
  });
  const items = list.data?.items ?? [];
  const prof = items.find((p) => p.id === selected);
  return (
    <div className="flex flex-wrap">
      <div className="flex min-w-0 flex-[999_1_420px] flex-col gap-5 px-4 py-5 md:px-7">
        <p className="m-0 max-w-[680px] text-muted">{t("gitlab.profilesIntro")}</p>
        {(presets.data?.presets ?? []).map((p, i) => (
          <section key={p.key} className="flex max-w-[680px] flex-col gap-2 border-l-2 border-accent pl-3">
            <span className="font-medium">{p.name}</span>
            <span className="text-[12.5px] text-muted">{p.description}</span>
            <div>
              <button className="btn btn-primary py-1.5" disabled={create.isPending} onClick={() => create.mutate(i)}>
                {t("gitlab.createFromPreset")}
              </button>
            </div>
          </section>
        ))}
        <MutError errors={[create.error, list.error, presets.error]} />
        <ul className="m-0 flex list-none flex-col p-0">
          {items.map((p) => (
            <li key={p.id} className={`border-b border-hair py-2.5 ${p.id === selected ? "bg-sel" : ""}`}>
              <button
                className="flex w-full flex-wrap items-baseline gap-x-2 text-left"
                aria-current={p.id === selected ? "true" : undefined}
                onClick={() => onSelect(p.id)}
              >
                <span className="font-medium hover:underline">{p.name}</span>
                <span className="font-mono text-[11.5px] text-muted">{p.key}</span>
                <Tag tone="fg">v{p.version}</Tag>
                <span className="ml-auto text-[12px] text-muted">
                  {p.used_by.length ? t("gitlab.usedBy", { names: p.used_by.join(", ") }) : t("gitlab.unused")}
                </span>
              </button>
            </li>
          ))}
          {list.data && items.length === 0 && <li className="py-8 text-muted">{t("gitlab.noProfiles")}</li>}
        </ul>
        <p className="m-0 max-w-[680px] text-[12.5px] text-muted">
          {/* i18n-ok: nome del file */}
          <Trans
            k="gitlab.assetsHelp"
            slots={{
              star: <span className="font-mono">*</span>,
              q: <span className="font-mono">?</span>,
              example: <span className="font-mono">gl-sbom-*.cdx.json</span>,
            }}
          />
        </p>
      </div>
      {prof && (
        <div className="flex min-w-0 flex-[1_1_520px]">
          <SidePanel label={t("gitlab.editorLabel")} onClose={() => onSelect(undefined)}>
            <ProfileEditor key={prof.id + prof.version} p={prof} integrations={integrations} />
          </SidePanel>
        </div>
      )}
    </div>
  );
}

function ProfileEditor({ p, integrations }: { p: Profile; integrations: GLIntegration[] }) {
  const t = useT();
  const qc = useQueryClient();
  const [text, setText] = useState(() => JSON.stringify(p.definition, null, 2));
  const [note, setNote] = useState("");
  const [problems, setProblems] = useState<ProfileProblem[] | null>(null);
  const parsed = useMemo(() => {
    try {
      return { ok: true as const, value: JSON.parse(text) as unknown };
    } catch (e) {
      return { ok: false as const, error: (e as Error).message };
    }
  }, [text]);
  const validate = useMutation({
    mutationFn: () => githubApi.validate(parsed.ok ? parsed.value : null),
    onSuccess: (r) => setProblems(r.problems),
  });
  const save = useMutation({
    mutationFn: () =>
      githubApi.updateProfile(p.id, {
        name: p.name,
        description: p.description,
        definition: parsed.ok ? parsed.value : null,
        note,
      }),
    onSuccess: () => {
      setNote("");
      setProblems(null);
      qc.invalidateQueries({ queryKey: ["gh-profiles"] });
    },
    onError: (e) => {
      if (e instanceof ApiError && e.problems)
        setProblems(e.problems.map((x) => ({ path: x.path, message: x.message })));
    },
  });
  const dirty = parsed.ok && JSON.stringify(parsed.value) !== JSON.stringify(p.definition);
  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <h2 className="m-0 text-[22px] font-bold">{p.name}</h2>
        <span className="text-[12px] text-muted">
          <Trans
            k="gitlab.versionLine"
            params={{ version: p.version }}
            slots={{ key: <span className="font-mono">{p.key}</span> }}
          />
        </span>
      </div>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("gitlab.definition")}</span>
        <textarea
          className="field min-h-[280px] font-mono text-[12px] leading-[1.45]"
          spellCheck={false}
          value={text}
          aria-invalid={!parsed.ok || (problems?.length ?? 0) > 0}
          onChange={(e) => {
            setText(e.target.value);
            setProblems(null);
          }}
        />
      </label>
      {!parsed.ok && (
        <p role="alert" className="m-0 text-danger">
          {t("gitlab.invalidJson", { error: parsed.error })}
        </p>
      )}
      {problems && problems.length === 0 && (
        <p role="status" className="m-0 text-ok">
          {t("gitlab.valid")}
        </p>
      )}
      {problems && problems.length > 0 && (
        <ul role="alert" className="m-0 flex list-none flex-col gap-0.5 border-l-2 border-danger pl-3 text-[12.5px]">
          {problems.map((x) => (
            <li key={x.path + x.message}>
              <span className="font-mono">{x.path || t("gitlab.profileFallback")}</span>: {x.message}
            </li>
          ))}
        </ul>
      )}
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("gitlab.versionNote")}</span>
        <input
          className="field"
          maxLength={500}
          placeholder={t("gitlab.notePh")}
          value={note}
          onChange={(e) => setNote(e.target.value)}
        />
      </label>
      <div className="flex flex-wrap gap-2">
        <button
          className="btn btn-primary py-1.5"
          disabled={!parsed.ok || save.isPending}
          onClick={() => save.mutate()}
        >
          {dirty ? t("gitlab.saveNew") : t("gitlab.save")}
        </button>
        <button className="btn py-1.5" disabled={!parsed.ok || validate.isPending} onClick={() => validate.mutate()}>
          {t("gitlab.validate")}
        </button>
        <a className="btn py-1.5 no-underline" href={githubApi.exportURL(p.id)} download>
          {t("gitlab.export")}
        </a>
      </div>
      <MutError errors={[save.error, validate.error]} />
      <PreviewBox integrations={integrations} definition={parsed.ok ? parsed.value : null} />
    </div>
  );
}

function PreviewBox({ integrations, definition }: { integrations: GLIntegration[]; definition: unknown }) {
  const t = useT();
  const [picked, setInteg] = useState("");
  const integ = picked || integrations[0]?.id || "";
  const projects = useQuery({
    queryKey: ["gl-projects", integ],
    queryFn: () => gitlabApi.projects(integ),
    enabled: !!integ,
  });
  const [proj, setProj] = useState("");
  const [tag, setTag] = useState("");
  const run = useMutation({
    mutationFn: () => gitlabApi.preview(integ, { repository: proj, definition, tag: tag.trim() || undefined }),
  });
  const options = (projects.data?.items ?? []).filter((r) => !r.missing && r.status !== "ignored");
  useEffect(() => {
    if (!proj && options.length) setProj((options.find((r) => r.status === "confirmed") ?? options[0]).full_name);
  }, [proj, options]);
  if (!integrations.length) {
    return <p className="m-0 text-[12.5px] text-muted">{t("gitlab.needIntegration")}</p>;
  }
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle>{t("gitlab.tryTitle")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("gitlab.tryHelp")}</p>
      <div className="flex flex-wrap items-end gap-2">
        {integrations.length > 1 && (
          <label className="flex min-w-[160px] flex-1 flex-col gap-1">
            <span className="label">{t("gitlab.integration")}</span>
            <Select
              className="field"
              value={integ}
              onChange={(e) => {
                setInteg(e.target.value);
                setProj("");
              }}
            >
              {integrations.map((i) => (
                <option key={i.id} value={i.id}>
                  {i.name}
                </option>
              ))}
            </Select>
          </label>
        )}
        <label className="flex min-w-[200px] flex-[2_1_220px] flex-col gap-1">
          <span className="label">{t("gitlab.project")}</span>
          <Select className="field" value={proj} onChange={(e) => setProj(e.target.value)}>
            {options.map((r) => (
              <option key={r.id} value={r.full_name}>
                {r.full_name}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex min-w-[110px] flex-1 flex-col gap-1">
          <span className="label">{t("gitlab.tag")}</span>
          <input
            className="field font-mono"
            placeholder={t("gitlab.tagPh")}
            value={tag}
            onChange={(e) => setTag(e.target.value)}
          />
        </label>
        <button
          className="btn btn-primary py-1.5"
          disabled={!proj || !definition || run.isPending}
          onClick={() => run.mutate()}
        >
          {run.isPending ? t("gitlab.tryReading") : t("gitlab.try")}
        </button>
      </div>
      <MutError errors={[run.error]} />
      {run.data && <PreviewResult p={run.data} />}
    </section>
  );
}

function PreviewResult({ p }: { p: Preview }) {
  const t = useT();
  const r = p.release;
  const cves = r?.cves_at_release;
  return (
    <div className="flex flex-col gap-3 border-l-2 border-accent pl-3">
      <span className="text-[12px] text-muted">
        <Trans
          k="gitlab.headline"
          params={{ repository: p.repository, profile: p.profile, requests: p.requests }}
          slots={{
            service: <span className="font-mono">{p.service.name}</span>,
            app: p.service.application ? t("gitlab.appPart", { name: p.service.application }) : "",
          }}
        />
      </span>
      {r ? (
        <dl className="m-0">
          <KV label="Release">
            <Trans
              k={r.environment ? "gitlab.releaseLine" : "environments.pubblicata.connector"}
              params={{ environment: r.environment, date: dateTime(r.at) }}
              slots={{
                tag: <span className="font-mono">{p.release_tag}</span>,
                version: <span className="font-mono">{r.version}</span>,
              }}
            />
          </KV>
          <KV label={t("gitlab.source")}>
            {p.assets_read.length ? p.assets_read.join(", ") : t("gitlab.noFile")}
            {p.assets.length > 0 && (
              <span className="block text-[12px] text-muted">
                {t("gitlab.present", { names: p.assets.join(", ") })}
              </span>
            )}
          </KV>
          {r.commit && (
            <KV label="Commit">
              <span className="font-mono text-[12px]">{r.commit.slice(0, 12)}</span>
            </KV>
          )}
          <KV label={t("gitlab.who")}>{r.requested_by ? t("gitlab.publishedBy", { name: r.requested_by }) : "—"}</KV>
          {cves && (
            <KV label={t("gitlab.cves")}>
              <span className="tabular">
                {t("gitlab.cveLine", {
                  critical: cves.critical,
                  fixableCritical: cves.fixable_critical,
                  high: cves.high,
                  fixableHigh: cves.fixable_high,
                  medium: cves.medium,
                  low: cves.low,
                })}
              </span>
            </KV>
          )}
          {p.vulnerabilities && p.vulnerabilities.sample.length > 0 && (
            <KV label={t("gitlab.topVulns")}>
              <span className="flex flex-col gap-0.5 text-[12.5px]">
                {p.vulnerabilities.sample.slice(0, 5).map((v) => (
                  <span key={v.id + v.package}>
                    <span className="font-mono">{v.id}</span> {v.package} {v.version} · {v.severity}
                    {v.fixed_in && <span className="text-muted"> → {v.fixed_in}</span>}
                  </span>
                ))}
              </span>
            </KV>
          )}
          {p.sbom && <KV label="SBOM">{t("gitlab.sbom", { format: p.sbom.format, count: p.sbom.components })}</KV>}
        </dl>
      ) : (
        <span className="text-muted">{t("gitlab.noRelease")}</span>
      )}
      {p.check_run && (
        <div className="flex flex-col gap-1 text-[13px]">
          <span>
            <Trans
              k="gitlab.pipelineOn"
              slots={{
                ref: <span className="font-mono text-[12px]">{p.check_run.ref}</span>,
                commit: <span className="font-mono text-[12px]">{p.check_run.commit.slice(0, 12)}</span>,
                verdict: (
                  <span
                    className={p.check_run.verdict === "passed" ? "font-semibold text-ok" : "font-semibold text-danger"}
                  >
                    {p.check_run.verdict}
                  </span>
                ),
              }}
            />
          </span>
          <span className="flex flex-wrap gap-1">
            {p.check_run.checks.map((c) => (
              <Tag
                key={c.name}
                tone={c.outcome === "passed" ? "ok" : c.outcome === "failed" ? "danger" : "muted"}
                title={c.summary}
              >
                {c.name}: {c.outcome}
              </Tag>
            ))}
          </span>
        </div>
      )}
      {p.deployments.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0 text-[13px]">
          {p.deployments.map((d, i) => (
            <li key={i} className="border-b border-hair py-1">
              <span className="font-medium">{d.environment}</span>{" "}
              <span className="font-mono text-[12px]">{d.version}</span>{" "}
              <span className="text-muted">· {d.status}</span>
            </li>
          ))}
        </ul>
      )}
      {p.warnings.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-0.5 text-[12px] text-flag">
          {p.warnings.map((w) => (
            <li key={w} className="break-words">
              {w}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
