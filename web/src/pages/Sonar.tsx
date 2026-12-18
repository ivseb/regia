import { TabRail } from "../TabRail";
// Configurazione → Integrazioni → Sonar (DevSecOps, sola lettura): integrazioni con SonarQube
// Server o SonarQube Cloud (token utente), prova di connessione, progetti Sonar con la proposta
// di associazione alle applicazioni e lo stato del quality gate, sincronizzazioni.
// Regia non scrive mai su Sonar. Solo classi e variabili del tema.
import { Select } from "../select";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, api } from "../api";
import type { SyncStatus } from "../githubApi";
import {
  SONAR_MIN_INTERVAL,
  sonarApi,
  type SonarIntegration,
  type SonarIntegrationInput,
  type SonarIntegrationList,
  type SonarProject,
  type SonarProjectStatus,
  type SonarRun,
  type SonarTestResult,
} from "../sonarApi";
import { PageHeader } from "../shell";
import { ErrorNote, SectionTitle, ago, useInvioUnico } from "../ui";
import { ConfirmButton, KV, MutError, SidePanel, Tag, dateTime } from "./adminUi";
import { SonarGateTag } from "./SonarQuality";
import { useT } from "../i18n/react";
import { Trans } from "../i18n/Trans";
import type { Key } from "../i18n/core";
import { fmtNumber } from "../i18n/format";

export type SonarTab = "integrazioni" | "progetti" | "sincronizzazioni";
export const SONAR_TABS: SonarTab[] = ["integrazioni", "progetti", "sincronizzazioni"];
const TAB_LABELS: Record<SonarTab, Key> = {
  integrazioni: "altro.sonar.tab.integrazioni",
  progetti: "altro.sonar.tab.progetti",
  sincronizzazioni: "altro.sonar.tab.sincronizzazioni",
};
const NEW = "nuovo";
const PATH = "/configurazione/integrazioni/sonar";
const TITLE = "SonarQube"; // i18n-ok: nome del prodotto

const SYNC: Record<SyncStatus, { label: Key; tone: "ok" | "flag" | "danger" | "muted" }> = {
  running: { label: "altro.sonar.sync.running", tone: "muted" },
  ok: { label: "altro.sonar.sync.ok", tone: "ok" },
  partial: { label: "altro.sonar.sync.partial", tone: "flag" },
  error: { label: "altro.sonar.sync.error", tone: "danger" },
  rate_limited: { label: "altro.sonar.sync.rate_limited", tone: "flag" },
};
const TRIGGER: Record<string, Key> = {
  schedule: "altro.sonar.trigger.schedule",
  manual: "altro.sonar.trigger.manual",
};

type Search = { tab?: SonarTab; sel?: string; integrazione?: string };

export function SonarPage({ tab, sel, integration }: { tab: SonarTab; sel?: string; integration?: string }) {
  const t = useT();
  const navigate = useNavigate();
  const go = (s: Search) => navigate({ to: PATH, search: { tab, ...s } });
  const list = useQuery({ queryKey: ["sonar-integrations"], queryFn: sonarApi.list, refetchInterval: 10_000 });
  if (list.error instanceof ApiError && list.error.status === 403) {
    return (
      <>
        <PageHeader path={t("altro.sonar.path")} title={TITLE} />
        <p className="px-4 text-muted md:px-7">{t("altro.sonar.needAdmin")}</p>
      </>
    );
  }
  const items = list.data?.items ?? [];
  const current = items.find((i) => i.id === integration) ?? items[0];
  return (
    <>
      <PageHeader
        path={t("altro.sonar.path")}
        title={TITLE}
        actions={
          tab === "integrazioni" ? (
            <button className="btn btn-primary" onClick={() => go({ sel: NEW })}>
              {t("altro.sonar.newIntegration")}
            </button>
          ) : undefined
        }
      />
      <TabRail>
        <div
          role="tablist"
          aria-label={t("altro.sonar.sections")}
          className="flex gap-6 overflow-x-auto border-b border-hair px-4 md:px-7"
        >
          {SONAR_TABS.map((k) => (
            <Link
              key={k}
              to={PATH}
              search={{ tab: k, integrazione: integration }}
              role="tab"
              aria-selected={tab === k}
              className={`shrink-0 pb-2.5 no-underline ${tab === k ? "border-b-2 border-fg font-semibold text-fg" : "text-muted hover:text-fg"}`}
            >
              {t(TAB_LABELS[k])}
            </Link>
          ))}
        </div>
      </TabRail>
      <ErrorNote error={list.error} />
      {tab === "integrazioni" && list.data && (
        <IntegrationsTab data={list.data} selected={sel} onSelect={(s) => go({ sel: s })} />
      )}
      {tab !== "integrazioni" && list.data && items.length === 0 && (
        <p className="px-4 py-6 text-muted md:px-7">
          <Trans
            k="altro.sonar.noIntegrationYet"
            slots={{
              link: (
                <Link to={PATH} search={{ tab: "integrazioni", sel: NEW }}>
                  {t("altro.sonar.tab.integrazioni")}
                </Link>
              ),
            }}
          />
        </p>
      )}
      {tab === "progetti" && current && (
        <IntegrationPicker items={items} current={current} onPick={(id) => go({ integrazione: id })}>
          <ProjectsTab key={current.id} it={current} />
        </IntegrationPicker>
      )}
      {tab === "sincronizzazioni" && current && (
        <IntegrationPicker items={items} current={current} onPick={(id) => go({ integrazione: id })}>
          <SyncTab key={current.id} it={current} />
        </IntegrationPicker>
      )}
    </>
  );
}

function IntegrationPicker({
  items,
  current,
  onPick,
  children,
}: {
  items: SonarIntegration[];
  current: SonarIntegration;
  onPick: (id: string) => void;
  children: ReactNode;
}) {
  const t = useT();
  return (
    <div className="flex min-w-0 flex-col gap-4 px-4 py-5 md:px-7">
      {items.length > 1 && (
        <label className="flex max-w-[420px] flex-col gap-1.5">
          <span className="label">{t("altro.sonar.integration")}</span>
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
  if (!status) return <Tag>{t("altro.sonar.neverSynced")}</Tag>;
  const s = SYNC[status] ?? SYNC.error;
  return <Tag tone={s.tone}>{t(s.label)}</Tag>;
}

const mono = (s: string) => <span className="font-mono text-[12px]">{s}</span>;

function where(c: SonarIntegration["config"]): string {
  return c.organization ? `${c.base_url} · ${c.organization}` : c.base_url;
}

// ---------------------------------------------------------------------
// Integrazioni
// ---------------------------------------------------------------------

function IntegrationsTab({
  data,
  selected,
  onSelect,
}: {
  data: SonarIntegrationList;
  selected?: string;
  onSelect: (s?: string) => void;
}) {
  const t = useT();
  const panel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!selected || window.innerWidth >= 768) return;
    const h = setTimeout(() => panel.current?.scrollIntoView({ block: "start" }), 80);
    return () => clearTimeout(h);
  }, [selected]);
  const it = data.items.find((i) => i.id === selected);
  return (
    <div className="flex flex-wrap">
      <div className="flex min-w-0 flex-[999_1_480px] flex-col gap-5 px-4 py-5 md:px-7">
        <p className="m-0 max-w-[680px] text-muted">{t("altro.sonar.intro")}</p>
        <ul className="m-0 flex list-none flex-col p-0">
          {data.items.map((i) => (
            <li key={i.id} className={`border-b border-hair py-2.5 ${i.id === selected ? "bg-sel" : ""}`}>
              <button
                className="flex w-full flex-wrap items-baseline gap-x-2 text-left"
                aria-current={i.id === selected ? "true" : undefined}
                onClick={() => onSelect(i.id)}
              >
                <span className="font-medium hover:underline">{i.name}</span>
                {!i.active && <Tag>{t("altro.sonar.inactive")}</Tag>}
                <SyncTag status={i.sync.last_status} />
                {i.projects.suggested > 0 && (
                  <Tag tone="accent">{t("altro.sonar.toLink", { count: i.projects.suggested })}</Tag>
                )}
                {i.records.failing > 0 && (
                  <Tag tone="danger">{t("altro.sonar.failingTag", { count: i.records.failing })}</Tag>
                )}
                <span className="ml-auto text-[12px] text-muted">
                  {i.sync.last_finished_at
                    ? t("altro.sonar.lastRead", { when: ago(i.sync.last_finished_at) })
                    : t("altro.sonar.neverRead")}
                </span>
              </button>
              <span className="block min-w-0 [overflow-wrap:anywhere] font-mono text-[11.5px] text-muted">
                {where(i.config)}
              </span>
              <span className="block text-[12px] text-muted tabular">
                {t("altro.sonar.summary", {
                  confirmed: i.projects.confirmed,
                  total: i.projects.total,
                  read: i.records.read,
                })}
              </span>
            </li>
          ))}
          {data.items.length === 0 && <li className="py-8 text-muted">{t("altro.sonar.noIntegrations")}</li>}
        </ul>
        <AccessHelp />
      </div>
      {selected && (
        <div ref={panel} className="flex min-w-0 scroll-mt-14 flex-[1_1_460px]">
          <SidePanel label={t("altro.sonar.panelLabel")} onClose={() => onSelect(undefined)}>
            {selected === NEW ? (
              <IntegrationForm data={data} onSaved={(id) => onSelect(id)} onCancel={() => onSelect(undefined)} />
            ) : it ? (
              <IntegrationPanel key={it.id} it={it} data={data} onDeleted={() => onSelect(undefined)} />
            ) : (
              <p className="text-muted">{t("altro.sonar.notFound")}</p>
            )}
          </SidePanel>
        </div>
      )}
    </div>
  );
}

function AccessHelp() {
  const t = useT();
  return (
    <section className="flex max-w-[680px] flex-col gap-2">
      <SectionTitle>{t("altro.sonar.helpTitle")}</SectionTitle>
      <ol className="m-0 flex list-decimal flex-col gap-1 pl-5">
        <li>{t("altro.sonar.help1")}</li>
        <li>{t("altro.sonar.help2")}</li>
        <li>{t("altro.sonar.help3")}</li>
        <li>{t("altro.sonar.help4")}</li>
      </ol>
    </section>
  );
}

function IntegrationForm({
  it,
  data,
  onSaved,
  onCancel,
}: {
  it?: SonarIntegration;
  data: SonarIntegrationList;
  onSaved: (id: string) => void;
  onCancel?: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const c = it?.config;
  const [name, setName] = useState(it?.name ?? "SonarQube");
  const [baseURL, setBaseURL] = useState(c?.base_url ?? "");
  const [organization, setOrganization] = useState(c?.organization ?? "");
  const [token, setToken] = useState("");
  const [keys, setKeys] = useState((c?.project_keys ?? []).join("\n"));
  const [branch, setBranch] = useState(c?.branch ?? "");
  const [interval, setInterval] = useState(c?.interval_minutes ?? 60);
  const [priv, setPriv] = useState(c?.private_network ?? false);
  const [proxy, setProxy] = useState(c?.use_proxy ?? false);
  const [ca, setCA] = useState(c?.ca_certificate ?? "");
  const [active, setActive] = useState(it?.active ?? true);
  const save = useInvioUnico({
    mutationFn: async () => {
      const body: SonarIntegrationInput = {
        name,
        active,
        base_url: baseURL,
        organization: organization.trim(),
        token: token.trim() || undefined,
        project_keys: keys
          .split(/[\s,]+/)
          .map((k) => k.trim())
          .filter(Boolean),
        branch: branch.trim(),
        interval_minutes: Number(interval) || 60,
        private_network: priv,
        use_proxy: proxy,
        ca_certificate: ca,
      };
      if (it) {
        await sonarApi.update(it.id, body);
        return it.id;
      }
      return (await sonarApi.create(body)).id;
    },
    onSuccess: (id) => {
      qc.invalidateQueries({ queryKey: ["sonar-integrations"] });
      setToken("");
      onSaved(id);
    },
  });
  const err = save.error instanceof ApiError ? save.error : null;
  const bad = (f: string) => err?.field === f;
  const savedToken = !!it?.has_token;
  return (
    <form
      className="flex flex-col gap-4"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      {!it && <SectionTitle>{t("altro.sonar.newIntegration")}</SectionTitle>}
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("altro.sonar.name")}</span>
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
        <span className="label">{t("altro.sonar.baseUrl")}</span>
        <input
          className="field font-mono"
          required
          placeholder={t("altro.sonar.baseUrlPh")}
          value={baseURL}
          aria-invalid={bad("base_url")}
          onChange={(e) => setBaseURL(e.target.value)}
        />
        <span className="text-[12px] text-muted">{t("altro.sonar.baseUrlHelp")}</span>
      </label>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("altro.sonar.organization")}</span>
        <input
          className="field font-mono"
          value={organization}
          aria-invalid={bad("organization")}
          onChange={(e) => setOrganization(e.target.value)}
        />
        <span className="text-[12px] text-muted">{t("altro.sonar.organizationHelp")}</span>
      </label>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("altro.sonar.token")}</span>
        <input
          className="field font-mono"
          type="password"
          autoComplete="new-password"
          required={!savedToken}
          placeholder={savedToken ? t("altro.sonar.savedKeep") : undefined}
          value={token}
          aria-invalid={bad("token")}
          onChange={(e) => setToken(e.target.value)}
        />
        <span className="text-[12px] text-muted">{t("altro.sonar.tokenHelp")}</span>
      </label>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("altro.sonar.projectKeys")}</span>
        <textarea
          className="field min-h-16 font-mono text-[12px]"
          value={keys}
          aria-invalid={bad("project_keys")}
          onChange={(e) => setKeys(e.target.value)}
        />
        <span className="text-[12px] text-muted">{t("altro.sonar.projectKeysHelp")}</span>
      </label>
      <div className="flex flex-wrap gap-3">
        <label className="flex min-w-[160px] flex-1 flex-col gap-1.5">
          <span className="label">{t("altro.sonar.branch")}</span>
          <input
            className="field font-mono"
            placeholder={t("altro.sonar.branchPh")}
            value={branch}
            aria-invalid={bad("branch")}
            onChange={(e) => setBranch(e.target.value)}
          />
        </label>
        <label className="flex min-w-[140px] flex-1 flex-col gap-1.5">
          <span className="label">{t("altro.sonar.interval")}</span>
          <input
            className="field tabular"
            type="number"
            min={SONAR_MIN_INTERVAL}
            max={1440}
            value={interval}
            aria-invalid={bad("interval_minutes")}
            onChange={(e) => setInterval(Number(e.target.value))}
          />
        </label>
      </div>
      <details
        className="flex flex-col gap-3"
        open={bad("private_network") || bad("use_proxy") || bad("ca_certificate") || undefined}
      >
        <summary className="cursor-pointer text-muted">{t("altro.sonar.advanced")}</summary>
        <div className="mt-3 flex flex-col gap-3">
          <label className="flex items-start gap-2">
            <input
              type="checkbox"
              className="mt-0.5"
              checked={priv}
              disabled={!data.allow_private && !priv}
              aria-invalid={bad("private_network")}
              onChange={(e) => setPriv(e.target.checked)}
            />
            <span>
              {t("altro.sonar.internalNet")}
              <span className="block text-[12px] text-muted">
                {data.dev
                  ? t("altro.sonar.devMode")
                  : data.allow_private
                    ? t("altro.sonar.allowPriv")
                    : t("altro.sonar.noPriv")}
              </span>
            </span>
          </label>
          <label className="flex items-start gap-2">
            <input
              type="checkbox"
              className="mt-0.5"
              checked={proxy}
              disabled={!data.proxy && !proxy}
              aria-invalid={bad("use_proxy")}
              onChange={(e) => setProxy(e.target.checked)}
            />
            <span>
              {t("altro.sonar.useProxy")}
              <span className="block break-all text-[12px] text-muted">
                {data.proxy ? (
                  <Trans k="altro.sonar.proxyVia" slots={{ proxy: mono(data.proxy) }} />
                ) : (
                  t("altro.sonar.noProxy")
                )}
              </span>
            </span>
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="label">{t("altro.sonar.ca")}</span>
            <textarea
              className="field min-h-12 font-mono text-[12px]"
              placeholder="-----BEGIN CERTIFICATE-----"
              value={ca}
              aria-invalid={bad("ca_certificate")}
              onChange={(e) => setCA(e.target.value)}
            />
            <span className="text-[12px] text-muted">{t("altro.sonar.caHelp")}</span>
          </label>
        </div>
      </details>
      <label className="flex items-center gap-2">
        <input type="checkbox" checked={active} onChange={(e) => setActive(e.target.checked)} />{" "}
        {t("altro.sonar.active")}
      </label>
      <ErrorNote error={save.error} />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {it ? t("altro.sonar.save") : t("altro.sonar.create")}
        </button>
        {onCancel && (
          <button type="button" className="btn" onClick={onCancel}>
            {t("altro.sonar.cancel")}
          </button>
        )}
      </div>
    </form>
  );
}

// Il percorso guidato: cosa è fatto e cosa manca, con il prossimo passo a un clic.
function Steps({ it, tested }: { it: SonarIntegration; tested: SonarTestResult | null }) {
  const t = useT();
  const steps: { done: boolean; label: string; to?: SonarTab; hint: string }[] = [
    { done: it.has_token, label: t("altro.sonar.step.creds"), hint: t("altro.sonar.step.credsHint") },
    { done: !!tested?.ok, label: t("altro.sonar.step.tested"), hint: t("altro.sonar.step.testedHint") },
    {
      done: it.projects.total > 0,
      label: t("altro.sonar.step.found"),
      to: "progetti",
      hint: t("altro.sonar.step.foundHint"),
    },
    {
      done: it.projects.confirmed > 0,
      label: t("altro.sonar.step.linked"),
      to: "progetti",
      hint: t("altro.sonar.step.linkedHint"),
    },
    {
      done: it.records.read > 0,
      label: t("altro.sonar.step.synced"),
      to: "sincronizzazioni",
      hint: t("altro.sonar.step.syncedHint"),
    },
  ];
  const next = steps.findIndex((s) => !s.done);
  return (
    <ol className="m-0 flex list-none flex-col gap-1 p-0" aria-label={t("altro.sonar.progress")}>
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
            {s.done && <span className="sr-only"> {t("altro.sonar.step.doneSr")}</span>}
            {i === next && (
              <>
                {" "}
                <span className="font-normal text-muted">
                  —{" "}
                  {s.to ? (
                    <Link to={PATH} search={{ tab: s.to, integrazione: it.id }}>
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

function TestResultBox({ r }: { r: SonarTestResult }) {
  const t = useT();
  const label = t("altro.sonar.projectsRead");
  return (
    <div
      role="status"
      className={`flex min-w-0 flex-col gap-1 border-l-2 pl-3 ${r.ok ? "border-ok" : "border-danger"}`}
    >
      <span className={`font-semibold ${r.ok ? "text-ok" : "text-danger"}`}>{r.message}</span>
      {r.version && (
        <span className="text-[12.5px] text-muted">{t("altro.sonar.version", { version: r.version })}</span>
      )}
      {r.details.map((d) => (
        <span key={d} className="text-[12.5px] text-muted">
          {d}
        </span>
      ))}
      {r.warnings.map((w) => (
        <span key={w} className="text-[12.5px] text-flag">
          {w}
        </span>
      ))}
      {r.projects.length > 0 && (
        <ul className="m-0 mt-1 flex list-none flex-col p-0" aria-label={label}>
          {r.projects.map((p) => (
            <li key={p.key} className="flex min-w-0 flex-col border-b border-hair py-1.5 text-[13px]">
              <span className="flex flex-wrap items-baseline gap-x-2">
                <span className="font-medium">{p.name}</span>
                <span className="min-w-0 [overflow-wrap:anywhere] font-mono text-[11.5px] text-muted">{p.key}</span>
                <span className="ml-auto">
                  {p.readable ? (
                    <SonarGateTag gate={p.gate ?? "none"} />
                  ) : (
                    <span className="font-semibold text-danger">{t("altro.sonar.notReadable")}</span>
                  )}
                </span>
              </span>
              {p.error && <span className="break-words text-[12px] text-danger">{p.error}</span>}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function IntegrationPanel({
  it,
  data,
  onDeleted,
}: {
  it: SonarIntegration;
  data: SonarIntegrationList;
  onDeleted: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [result, setResult] = useState<SonarTestResult | null>(null);
  const test = useMutation({ mutationFn: () => sonarApi.test(it.id), onSuccess: setResult });
  const del = useMutation({
    mutationFn: () => sonarApi.remove(it.id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["sonar-integrations"] });
      onDeleted();
    },
  });
  const c = it.config;
  return (
    <div className="flex min-w-0 flex-col gap-5">
      <div className="flex flex-col gap-1">
        <h2 className="m-0 break-words text-[22px] font-bold">{it.name}</h2>
        <span className="text-[12px] text-muted">
          {t("altro.sonar.created", { date: dateTime(it.created_at), when: ago(it.updated_at) })}
        </span>
      </div>
      <Steps it={it} tested={result} />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary py-1.5" disabled={test.isPending} onClick={() => test.mutate()}>
          {test.isPending ? t("altro.sonar.testing") : t("altro.sonar.test")}
        </button>
        <Link className="btn py-1.5 no-underline" to={PATH} search={{ tab: "progetti", integrazione: it.id }}>
          {t("altro.sonar.tab.progetti")}
        </Link>
        <Link className="btn py-1.5 no-underline" to={PATH} search={{ tab: "sincronizzazioni", integrazione: it.id }}>
          {t("altro.sonar.tab.sincronizzazioni")}
        </Link>
      </div>
      {result && <TestResultBox r={result} />}
      <MutError errors={[test.error, del.error]} />
      <dl className="m-0">
        <KV label={t("altro.sonar.baseUrlShort")}>
          <span className="block break-all font-mono text-[12px]">{c.base_url}</span>
          <span className="block text-[12px] text-muted">
            {c.cloud ? t("altro.sonar.kindCloud") : t("altro.sonar.kindServer")}
          </span>
        </KV>
        {c.organization && (
          <KV label={t("altro.sonar.organization")}>
            <span className="font-mono text-[12px]">{c.organization}</span>
          </KV>
        )}
        <KV label={t("altro.sonar.token")}>
          {it.has_token ? t("altro.sonar.secretSaved") : t("altro.sonar.secretMissing")}
        </KV>
        <KV label={t("altro.sonar.projectKeys")}>
          {c.project_keys.length > 0 ? (
            <span className="block break-words font-mono text-[12px]">{c.project_keys.join(", ")}</span>
          ) : (
            t("altro.sonar.allVisible")
          )}
        </KV>
        <KV label={t("altro.sonar.branch")}>
          {c.branch ? <span className="font-mono text-[12px]">{c.branch}</span> : t("altro.sonar.mainBranch")}
        </KV>
        <KV label={t("altro.sonar.lastReadLabel")}>
          <SyncTag status={it.sync.last_status} /> {it.sync.last_finished_at && dateTime(it.sync.last_finished_at)}
          {it.sync.last_error && (
            <span className="block break-words text-[12px] text-danger">{it.sync.last_error}</span>
          )}
        </KV>
      </dl>
      <div className="flex flex-wrap gap-2">
        <ConfirmButton
          label={t("altro.sonar.delete")}
          confirm={t("altro.sonar.deleteIntegration")}
          danger
          pending={del.isPending}
          onConfirm={() => del.mutate()}
        />
      </div>
      <IntegrationForm key={it.updated_at} it={it} data={data} onSaved={() => undefined} />
    </div>
  );
}

// ---------------------------------------------------------------------
// Progetti Sonar, associati alle applicazioni
// ---------------------------------------------------------------------

const PROJECT_STATUS: Record<SonarProjectStatus, { label: Key; tone: "ok" | "accent" | "muted" | "fg" }> = {
  confirmed: { label: "altro.sonar.status.confirmed", tone: "ok" },
  suggested: { label: "altro.sonar.status.suggested", tone: "accent" },
  none: { label: "altro.sonar.status.none", tone: "fg" },
  ignored: { label: "altro.sonar.status.ignored", tone: "muted" },
};

function ProjectsTab({ it }: { it: SonarIntegration }) {
  const t = useT();
  const qc = useQueryClient();
  const projects = useQuery({ queryKey: ["sonar-projects", it.id], queryFn: () => sonarApi.projects(it.id) });
  const apps = useQuery({ queryKey: ["applications", ""], queryFn: () => api.applications("") });
  const [filter, setFilter] = useState<"tutti" | SonarProjectStatus>("tutti");
  const [text, setText] = useState("");
  const [chosen, setChosen] = useState<string[]>([]);
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["sonar-projects", it.id] });
    qc.invalidateQueries({ queryKey: ["sonar-integrations"] });
  };
  const discover = useMutation({ mutationFn: () => sonarApi.discover(it.id), onSuccess: refresh });
  const accept = useMutation({
    mutationFn: () => sonarApi.accept(it.id, chosen),
    onSuccess: () => {
      setChosen([]);
      refresh();
    },
  });
  const all = projects.data?.items ?? [];
  const needle = text.trim().toLowerCase();
  const items = all.filter(
    (p) =>
      (filter === "tutti" || p.status === filter) &&
      (!needle || [p.name, p.key].some((v) => v.toLowerCase().includes(needle))),
  );
  const suggested = all.filter((p) => p.status === "suggested");
  const appOptions = (apps.data?.items ?? []).map((a) => ({
    id: a.id,
    label: `${a.name}${a.code ? ` · ${a.code}` : ""}`,
  }));
  return (
    <div className="flex min-w-0 flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2">
        <button className="btn btn-primary py-1.5" disabled={discover.isPending} onClick={() => discover.mutate()}>
          {discover.isPending ? t("altro.sonar.reading") : t("altro.sonar.discover")}
        </button>
        <button
          className="btn py-1.5"
          disabled={accept.isPending || chosen.length === 0}
          onClick={() => accept.mutate()}
        >
          {t("altro.sonar.confirmChosen", { count: chosen.length })}
        </button>
        {suggested.length > 0 && (
          <button
            type="button"
            className="text-[12px] text-accent underline"
            onClick={() => setChosen(suggested.map((p) => p.id))}
          >
            {t("altro.sonar.chooseAll")}
          </button>
        )}
        <input
          className="field ml-auto w-auto min-w-[140px] max-w-full"
          type="search"
          aria-label={t("altro.sonar.searchAria")}
          placeholder={t("altro.sonar.searchPh")}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
        <Select
          className="field w-auto"
          aria-label={t("altro.sonar.filterAria")}
          value={filter}
          onChange={(e) => setFilter(e.target.value as typeof filter)}
        >
          <option value="tutti">{t("altro.sonar.f.all")}</option>
          <option value="suggested">{t("altro.sonar.f.suggested")}</option>
          <option value="none">{t("altro.sonar.f.none")}</option>
          <option value="confirmed">{t("altro.sonar.f.confirmed")}</option>
          <option value="ignored">{t("altro.sonar.f.ignored")}</option>
        </Select>
      </div>
      {discover.data && (
        <p role="status" className="m-0 text-[13px] text-muted">
          {t("altro.sonar.discovered", {
            found: discover.data.found,
            new: discover.data.new,
            suggested: discover.data.suggested,
          })}
          {discover.data.missing > 0 && t("altro.sonar.discoveredMissing", { missing: discover.data.missing })}.
        </p>
      )}
      <MutError errors={[discover.error, accept.error, projects.error]} />
      <p className="m-0 max-w-[720px] text-[13px] text-muted">{t("altro.sonar.projectsNote")}</p>
      <ul className="m-0 flex list-none flex-col border-t-2 border-rule p-0">
        {items.map((p) => (
          <ProjectRow
            key={p.id + p.status + (p.application?.id ?? "")}
            it={it}
            p={p}
            apps={appOptions}
            checked={chosen.includes(p.id)}
            onCheck={(on) => setChosen((c) => (on ? [...c, p.id] : c.filter((x) => x !== p.id)))}
            onChanged={refresh}
          />
        ))}
        {projects.data && items.length === 0 && <li className="py-6 text-muted">{t("altro.sonar.noProjects")}</li>}
      </ul>
    </div>
  );
}

function ProjectRow({
  it,
  p,
  apps,
  checked,
  onCheck,
  onChanged,
}: {
  it: SonarIntegration;
  p: SonarProject;
  apps: { id: string; label: string }[];
  checked: boolean;
  onCheck: (on: boolean) => void;
  onChanged: () => void;
}) {
  const t = useT();
  const [app, setApp] = useState(p.application?.id ?? p.suggestion?.application.id ?? "");
  const map = useMutation({
    mutationFn: (status: "confirmed" | "ignored" | "none") =>
      sonarApi.mapProject(it.id, p.id, status === "confirmed" ? { status, application_id: app } : { status }),
    onSuccess: onChanged,
  });
  const st = PROJECT_STATUS[p.status] ?? PROJECT_STATUS.none;
  return (
    <li className={`flex min-w-0 flex-col gap-2 border-b border-hair py-3 ${p.missing ? "opacity-60" : ""}`}>
      <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        {p.status === "suggested" && (
          <input
            type="checkbox"
            aria-label={t("altro.sonar.choose", { name: p.name })}
            checked={checked}
            onChange={(e) => onCheck(e.target.checked)}
          />
        )}
        <span className="break-words font-medium">{p.name}</span>
        <Tag tone={st.tone}>{t(st.label)}</Tag>
        {p.status === "confirmed" && <SonarGateTag gate={p.gate} />}
        {p.missing && <Tag tone="flag">{t("altro.sonar.missingTag")}</Tag>}
        <span className="ml-auto text-[12px] text-muted">
          {p.last_synced_at ? t("altro.sonar.readAgo", { when: ago(p.last_synced_at) }) : ""}
        </span>
      </div>
      <span className="flex flex-wrap gap-x-3 gap-y-0.5 text-[12px] text-muted">
        <span className="min-w-0 [overflow-wrap:anywhere] font-mono">{p.key}</span>
        {p.analysis_at && <span>{t("altro.sonar.analyzed", { when: ago(p.analysis_at) })}</span>}
      </span>
      {p.last_error && <span className="break-words text-[12px] text-danger">{p.last_error}</span>}
      {p.status === "confirmed" && p.application && (
        <span className="text-[13px]">
          <Trans
            k="altro.sonar.confirmedLine"
            slots={{
              name: (
                <Link to="/e/$key" params={{ key: p.application.key || p.application.id }} className="font-medium">
                  {p.application.name}
                </Link>
              ),
              code: (
                <span className="font-mono text-[11.5px] text-muted">{p.application.code || p.application.key}</span>
              ),
            }}
          />
        </span>
      )}
      {p.status !== "confirmed" && p.suggestion && (
        <span className="text-[13px]">
          <Trans
            k="altro.sonar.suggestionLine"
            slots={{
              name: <span className="font-medium">{p.suggestion.application.name}</span>,
              score: (
                <span className="font-mono text-[11.5px] text-muted tabular">
                  {Math.round(p.suggestion.score * 100)}%
                </span>
              ),
              reason: <span className="text-muted">{p.suggestion.reason}</span>,
            }}
          />
        </span>
      )}
      {p.status !== "confirmed" ? (
        <div className="flex flex-wrap items-end gap-2">
          <label className="flex min-w-0 flex-[2_1_220px] flex-col gap-1">
            <span className="label">{t("altro.sonar.application")}</span>
            <Select className="field" value={app} onChange={(e) => setApp(e.target.value)}>
              <option value="">{t("altro.sonar.pick")}</option>
              {apps.map((a) => (
                <option key={a.id} value={a.id}>
                  {a.label}
                </option>
              ))}
            </Select>
          </label>
          <button
            className="btn btn-primary py-1.5"
            disabled={!app || map.isPending}
            onClick={() => map.mutate("confirmed")}
          >
            {p.suggestion && app === p.suggestion.application.id ? t("altro.sonar.confirm") : t("altro.sonar.link")}
          </button>
          {p.status !== "ignored" ? (
            <button className="btn py-1.5" disabled={map.isPending} onClick={() => map.mutate("ignored")}>
              {t("altro.sonar.ignore")}
            </button>
          ) : (
            <button className="btn py-1.5" disabled={map.isPending} onClick={() => map.mutate("none")}>
              {t("altro.sonar.resume")}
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
            {t("altro.sonar.unlink")}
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

function SyncTab({ it }: { it: SonarIntegration }) {
  const t = useT();
  const qc = useQueryClient();
  const runs = useQuery({
    queryKey: ["sonar-runs", it.id],
    queryFn: () => sonarApi.runs(it.id),
    refetchInterval: it.sync.running ? 2_000 : 10_000,
  });
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["sonar-runs", it.id] });
    qc.invalidateQueries({ queryKey: ["sonar-integrations"] });
    qc.invalidateQueries({ queryKey: ["sonar-projects", it.id] });
    qc.invalidateQueries({ queryKey: ["sonar-quality"] });
  };
  const sync = useMutation({ mutationFn: () => sonarApi.sync(it.id), onSuccess: () => setTimeout(refresh, 600) });
  return (
    <div className="flex min-w-0 flex-col gap-5">
      <dl className="m-0 max-w-[760px]">
        <KV label={t("altro.sonar.state")}>
          <SyncTag status={it.sync.running ? "running" : it.sync.last_status} />{" "}
          {it.sync.last_finished_at && (
            <span className="text-muted">
              {t("altro.sonar.lastShort", { when: dateTime(it.sync.last_finished_at) })}
            </span>
          )}
          {it.sync.last_error && (
            <span className="block break-words text-[12px] text-danger">{it.sync.last_error}</span>
          )}
        </KV>
        <KV label={t("altro.sonar.next")}>
          {it.active
            ? it.sync.next_run_at
              ? dateTime(it.sync.next_run_at)
              : t("altro.sonar.withinMinute")
            : t("altro.sonar.deactivated")}
        </KV>
        <KV label={t("altro.sonar.intervalLabel")}>
          {t("altro.sonar.everyMinutes", { count: it.config.interval_minutes })}
        </KV>
      </dl>
      <div className="flex flex-wrap gap-2">
        <button
          className="btn btn-primary py-1.5"
          disabled={sync.isPending || it.sync.running || !it.active}
          onClick={() => sync.mutate()}
        >
          {t("altro.sonar.syncNow")}
        </button>
      </div>
      {it.projects.confirmed === 0 && <p className="m-0 text-[13px] text-flag">{t("altro.sonar.noConfirmed")}</p>}
      <MutError errors={[sync.error, runs.error]} />
      <section className="flex flex-col gap-2">
        <SectionTitle
          aside={<span className="font-mono text-[11.5px] text-muted tabular">{runs.data?.items.length ?? 0}</span>}
        >
          {t("altro.sonar.latest")}
        </SectionTitle>
        <ul className="m-0 flex list-none flex-col p-0">
          {(runs.data?.items ?? []).map((r) => (
            <RunRow key={r.id} r={r} />
          ))}
          {runs.data?.items.length === 0 && <li className="py-3 text-muted">{t("altro.sonar.noRuns")}</li>}
        </ul>
      </section>
    </div>
  );
}

function RunRow({ r }: { r: SonarRun }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const s = r.stats;
  const notes = (s.errors?.length ?? 0) + (s.warnings?.length ?? 0);
  return (
    <li className="flex flex-col gap-0.5 border-b border-hair py-2">
      <div className="flex flex-wrap items-baseline gap-x-2">
        <SyncTag status={r.status} />
        <span className="font-medium">{TRIGGER[r.trigger] ? t(TRIGGER[r.trigger]) : r.trigger}</span>
        <span className="ml-auto font-mono text-[11.5px] text-muted tabular">{dateTime(r.started_at)}</span>
      </div>
      <span className="text-[12px] text-muted tabular">
        {t("altro.sonar.statsLine", {
          visible: s.visible,
          newUnits: s.new_units,
          read: s.read,
          confirmed: s.confirmed,
          failing: s.failing,
          requests: s.requests,
          seconds: fmtNumber(s.duration_ms / 1000, { maximumFractionDigits: 1 }),
        })}
      </span>
      {r.error && <span className="break-words text-[12px] text-danger">{r.error}</span>}
      {notes > 0 && (
        <button
          type="button"
          className="self-start text-[12px] text-muted underline"
          aria-expanded={open}
          onClick={() => setOpen((o) => !o)}
        >
          {open ? t("altro.sonar.hideDetails") : t("altro.sonar.notes", { count: notes })}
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
