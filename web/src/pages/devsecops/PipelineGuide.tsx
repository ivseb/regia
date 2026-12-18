import { ArtifactEvidence } from "./ArtifactEvidence";
import { EntitySelect, Select } from "../../select";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call } from "../../api";
import { dsoApi } from "../../devsecopsApi";
import { useT } from "../../i18n/react";
import { featureOn } from "../../modules";
import { pannelliApi, type SegnaliServizio } from "../../pannelliApi";
import { pipelineExample } from "../../pipelineExample";
import { prepareApi } from "../../prepareApi";
import { useMe } from "../../shell";
import { ErrorNote } from "../../ui";

type Probe = {
  environment: string;
  version: string;
  application: string;
  name: string;
  repository: string;
  checked_at: string;
};
const dateText = (at?: string | null) => (at ? new Date(at).toLocaleString() : "—");

function AppChoice({ value, choose }: { value: string; choose: (id: string) => void }) {
  const t = useT();
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <span>{t("adozione.app")}</span>
      <EntitySelect
        kind="application"
        aria-label={t("adozione.app")}
        className="field"
        value={value}
        onChange={choose}
        noneLabel={t("adozione.later")}
      />
    </div>
  );
}

export function UnmappedServices() {
  const t = useT();
  const qc = useQueryClient();
  const me = useMe().data;
  const perms = me?.active_tenant?.permissions ?? [];
  const canMap = perms.some((p) => ["*", "devsecops.admin", "tenant.admin"].includes(p));
  const signals = useQuery({ queryKey: ["pannelli", "segnali"], queryFn: () => pannelliApi.segnali() });
  const [service, setService] = useState("");
  const [owner, setOwner] = useState("");
  const assign = useMutation({
    mutationFn: () => call("PATCH", "/devsecops/services/" + encodeURIComponent(service), { intake_owner_id: owner }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["pannelli", "segnali"] }),
  });
  const [app, setApp] = useState("");
  const map = useMutation({
    mutationFn: () => dsoApi.mapService(service, app),
    onSuccess: async () => {
      setService("");
      setApp("");
      await Promise.all(
        ["pannelli", "vuln-prepare", "pipeline", "devsecops"].map((k) => qc.invalidateQueries({ queryKey: [k] })),
      );
    },
  });
  const pending = (signals.data?.items ?? []).filter((i) => !i.application_ref);
  const selected = pending.find((i) => i.service_id === service);
  return (
    <section className="flex flex-col gap-3 border border-hair p-4" data-testid="pipeline-unmapped">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <strong>{t("adozione.queue", { count: pending.length })}</strong>
        <Link to="/configurazione/collegamenti" className="btn no-underline">
          {t("adozione.titleGuide")}
        </Link>
      </div>
      <ErrorNote error={signals.error} />
      {map.isSuccess && (
        <span className="text-ok" role="status">
          {t("adozione.mapped")}
        </span>
      )}
      {pending.length > 0 && (
        <>
          <span className="text-muted">{t("adozione.queueOwner")}</span>
          <div className="flex flex-wrap items-end gap-3">
            <label className="flex min-w-0 flex-col gap-1">
              {t("adozione.service")}
              <Select
                className="field"
                value={service}
                onChange={(e) => {
                  setService(e.target.value);
                  setOwner(pending.find((i) => i.service_id === e.target.value)?.intake_owner_id ?? "");
                  setApp("");
                  map.reset();
                  assign.reset();
                }}
              >
                <option value="">{t("adozione.pickService")}</option>
                {pending.map((s) => (
                  <option key={s.service_id} value={s.service_id}>
                    {s.service} · {s.intake_owner || t("adozione.noOwner")}
                  </option>
                ))}
              </Select>
            </label>
            {selected && canMap && (
              <>
                <AppChoice value={app} choose={setApp} />
                <button
                  type="button"
                  className="btn btn-primary"
                  disabled={!app || map.isPending}
                  onClick={() => map.mutate()}
                >
                  {t("adozione.map")}
                </button>
              </>
            )}
          </div>
          {selected && (
            <span>
              {t("adozione.dates", { first: dateText(selected.first_seen_at), last: dateText(selected.last_seen_at) })}
            </span>
          )}
          {selected && canMap && (
            <div className="flex flex-wrap items-end gap-3">
              <div className="flex min-w-0 flex-col gap-1">
                <span>{t("adozione.owner")}</span>
                <EntitySelect
                  kind="member"
                  aria-label={t("adozione.owner")}
                  className="field"
                  value={owner}
                  onChange={setOwner}
                  noneLabel={t("adozione.noOwner")}
                />
              </div>
              <button
                type="button"
                className="btn"
                disabled={assign.isPending || map.isPending || owner === (selected.intake_owner_id ?? "")}
                onClick={() => assign.mutate()}
              >
                {t("adozione.assign")}
              </button>
              {assign.isSuccess && owner === (selected.intake_owner_id ?? "") && (
                <span role="status">{t("adozione.assigned")}</span>
              )}
            </div>
          )}
          <ErrorNote error={map.error ?? assign.error} />
        </>
      )}
    </section>
  );
}

export function PipelineGuide({ items, refresh }: { items: SegnaliServizio[]; refresh: () => void }) {
  const t = useT();
  const me = useMe().data;
  const [repo, setRepo] = useState("");
  const [names, setNames] = useState("");
  const [app, setApp] = useState(() => new URLSearchParams(location.search).get("app") ?? "");
  const [environment, setEnvironment] = useState("");
  const [version, setVersion] = useState("");
  const [github, setGithub] = useState(true);
  const [copied, setCopied] = useState("");
  const [copyError, setCopyError] = useState(false);
  const services = names
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
  const example = pipelineExample(repo.trim(), services, app, github, environment.trim(), version.trim());
  const checks = useQuery({
    queryKey: ["pipeline", "checks"],
    queryFn: () => call<{ items: Probe[] }>("GET", "/devsecops/pipeline-checks"),
  });
  const last = checks.data?.items ?? [];
  const prep = useQuery({ queryKey: ["vuln-prepare", ""], queryFn: () => prepareApi.view() });
  const exampleName = github ? ".github/workflows/regia.yml" : "regia.sh";
  const request = [t("adozione.request"), repo.trim(), services.join(", "), app, environment, version, location.origin]
    .filter(Boolean)
    .join(" · ");
  async function copy(value: string) {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(value);
      setCopyError(false);
    } catch {
      setCopyError(true);
    }
  }
  return (
    <section data-testid="pipeline-guide" className="flex min-w-0 flex-col gap-3 border border-hair p-4">
      <ol className="m-0 grid list-none gap-4 p-0 md:grid-cols-3">
        <li className="border-l-2 border-rule pl-3">
          <strong>{t("presidio.firstSend")}</strong>
          <div>{t("presidio.send")}</div>
        </li>
        <li className="border-l-2 border-rule pl-3">
          <strong>{t("presidio.second")}</strong>
          <div>{t("presidio.verify")}</div>
        </li>
        {featureOn(me, "operations") && (
          <li className="border-l-2 border-rule pl-3">
            <strong>{t("presidio.third")}</strong>
            <div>{t("presidio.enable")}</div>
          </li>
        )}
      </ol>
      <h2 className="m-0 text-xl">{t("adozione.titleGuide")}</h2>
      <p className="m-0 text-muted">{t("adozione.levels")}</p>
      <div className="grid min-w-0 gap-3 md:grid-cols-3">
        <label className="flex min-w-0 flex-col gap-1">
          {t("adozione.repo")}
          <input
            className="field"
            value={repo}
            onChange={(e) => setRepo(e.target.value)}
            placeholder="org/shop"
            autoComplete="off"
          />
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          {t("adozione.names")}
          <input
            className="field"
            value={names}
            onChange={(e) => setNames(e.target.value)}
            placeholder={t("adozione.placeholder")}
            autoComplete="off"
          />
        </label>
        <AppChoice value={app} choose={setApp} />
      </div>
      <details>
        <summary className="cursor-pointer text-accent">{t("adozione.target")}</summary>
        <div className="mt-2 grid min-w-0 gap-3 md:grid-cols-2">
          <label className="flex min-w-0 flex-col gap-1">
            {t("adozione.env")}
            <input
              className="field"
              placeholder={t("adozione.prod")}
              value={environment}
              onChange={(e) => setEnvironment(e.target.value)}
            />
          </label>
          <label className="flex min-w-0 flex-col gap-1">
            {t("adozione.version")}
            <input className="field" placeholder="1.0.0" value={version} onChange={(e) => setVersion(e.target.value)} />
          </label>
        </div>
        <p className="mb-0 mt-2 text-muted">{t("adozione.targetHint")}</p>
      </details>
      {!example && <span className={repo && names ? "text-flag" : "text-muted"}>{t("adozione.formHint")}</span>}
      {example && (
        <>
          <strong>{t("adozione.identity")}</strong>
          <p className="m-0">
            {t("adozione.credentials")} <code>{location.origin}</code>
          </p>
          <div className="flex flex-wrap items-center gap-2">
            <button type="button" className="btn" onClick={() => void copy(request)}>
              {t("adozione.copyRequest")}
            </button>
            <label className="flex flex-wrap items-center gap-2">
              {t("adozione.example")}
              <Select
                className="field"
                value={github ? "actions" : "cli"}
                onChange={(e) => setGithub(e.target.value === "actions")}
              >
                <option value="actions">{t("adozione.github")}</option>
                <option value="cli">{t("adozione.cli")}</option>
              </Select>
            </label>
          </div>
          <span>{github ? t("adozione.runGH") : t("adozione.runCLI")}</span>
          <pre className="m-0 max-h-72 overflow-auto bg-sel p-3 text-[13px]" data-testid="pipeline-code">
            <code>{example}</code>
          </pre>
          <div className="flex flex-wrap items-center gap-3">
            <button type="button" className="btn btn-primary" onClick={() => void copy(example)}>
              {t("adozione.copy")}
            </button>
            <a
              download={github ? "regia.yml" : "regia.sh"}
              href={"data:text/plain;charset=utf-8," + encodeURIComponent(example + "\n")}
            >
              {exampleName}
            </a>
            <span role="status">
              {copyError
                ? t("adozione.copyError")
                : copied && [request, example].includes(copied)
                  ? t("adozione.copied")
                  : ""}
            </span>
          </div>
        </>
      )}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <strong>{t("adozione.proof")}</strong>
        <span className="basis-full text-muted [overflow-wrap:anywhere]">{t("proof.headers")}</span>
        <button
          type="button"
          className="btn"
          disabled={checks.isFetching}
          onClick={() => {
            void checks.refetch();
            void prep.refetch();
            refresh();
          }}
        >
          {t("adozione.refresh")}
        </button>
      </div>
      <ErrorNote error={checks.error ?? prep.error} />
      {example
        ? services.map((name) => {
            const match = (s: string) => s.toLowerCase() === name.toLowerCase();
            const r = last.find(
              (p) =>
                match(p.name) &&
                p.application === app &&
                p.version === version.trim() &&
                p.environment === environment.trim() &&
                p.repository.toLowerCase() === repo.trim().toLowerCase(),
            );
            const actual = items.find((i) => match(i.service));
            const conflict = actual?.repository && actual.repository.toLowerCase() !== repo.trim().toLowerCase();
            const real = conflict ? undefined : actual;
            const metadata = prep.data?.items.flatMap((a) => a.services).find((s) => s.id === real?.service_id);
            const connected = metadata?.steps.find((s) => s.key === "connected")?.state;
            const actions = metadata?.steps.find((s) => s.key === "actions")?.state;
            return (
              <div key={name} className="flex flex-wrap gap-x-5 gap-y-1 border-t border-hair pt-2 text-[13px]">
                <b>{name}</b>
                {conflict && <span className="text-flag">{t("adozione.conflict")}</span>}
                <span>
                  {t("adozione.probe")} · {r ? dateText(r.checked_at) : t("adozione.waiting")}
                </span>
                <span>
                  {t("adozione.real")} · {dateText(real?.last_seen_at)}
                </span>
                <span>
                  {t("adozione.scan")} · {dateText(real?.scans.at)}
                </span>
                <span>
                  {t("adozione.read")} · {connected === "done" ? t("adozione.ready") : t("adozione.unknown")}
                </span>
                {real && version.trim() && (
                  <ArtifactEvidence
                    key={real.service_id + version.trim()}
                    service={real.service_id}
                    version={version.trim()}
                  />
                )}
                {featureOn(me, "operations") && (
                  <span>
                    {t("adozione.automation")} · {actions === "done" ? t("adozione.ready") : t("adozione.unknown")}
                  </span>
                )}
              </div>
            );
          })
        : last.slice(0, 3).map((p) => (
            <span key={p.name}>
              {p.name} · {p.repository} · {dateText(p.checked_at)}
            </span>
          ))}
      {example && <p className="m-0 text-muted">{t("adozione.checkError")}</p>}
      <span className="text-muted">{t("adozione.next")}</span>
      <Link to="/devsecops/vulnerabilita/prepara">{t("adozione.openQueue")}</Link>
    </section>
  );
}
