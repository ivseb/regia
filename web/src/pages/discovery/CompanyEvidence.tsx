import { EffectiveSettings, type RuntimeSettings, SourceVersions } from "./EffectiveSettings";
import { SourceRevision, useRevision } from "./SourceRevision";
import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { send, useD, type Desk, type View } from "./model";
import { ErrorNote } from "../../components/ui";
import { Select } from "../../components/select";

export type Preview = {
  snapshot: string;
  evidence: {
    topics: string[];
    settings?: RuntimeSettings;
    production?: Record<string, string>;
    applications?: { key: string; code: string; app: string; capability: string; via?: string }[];
    documents?: { key: string; title: string; excerpt: { t: string }[] }[];
    related?: {
      kind: "element" | "discovery" | "production" | "vulnerability" | "release";
      key: string;
      title: string;
      detail: string;
    }[];
    repositories?: string[];
    missing_ref?: boolean;
    targets?: {
      name: string;
      branch?: string;
      commit?: string;
      catalog_application?: string;
      role?: import("../../api/applicationSourcesApi").RepositoryRole;
      application_version: boolean;
    }[];
    files?: { repo: string; ref?: string; path: string; commit: string; text: string; line: number; via?: string }[];
    unavailable?: boolean;
    quota?: boolean;
    partial?: boolean;
    more_repos?: boolean;
    partial_work?: boolean;
  };
};
export function AIUnavailable({ view }: { view: View }) {
  const t = useD();
  const messages = {
    budget: "reasonBudget",
    billing: "reasonBilling",
    organisation: "reasonOrg",
    drafts: "reasonDrafts",
    model: "reasonModel",
    service: "noAI",
  } as const;
  return (
    <div className="ds-stack" role="status">
      <strong>{t(messages[view.ai_reason] ?? "noAI")}</strong>
      {view.configure ? (
        <a href="/settings/ai" className="ds-link">
          {t("configureAI")}
        </a>
      ) : (
        <small>{t("askAdmin")}</small>
      )}
    </div>
  );
}

// Links are built from the server's pinned citation, never a URL from a model.
export function SourceLabel({ label }: { label: string }) {
  const m = /^https:\/\/github\.com\/([a-zA-Z0-9-]+\/[a-zA-Z0-9._-]+)\/(.+)@([a-f0-9]{40})(?:#L([1-9][0-9]*))?$/.exec(
    label,
  );
  if (!m || m[2].split("/").some((part) => !part || part === "." || part === "..")) return <>{label}</>;
  const [, repo, file, sha, line] = m;
  const href =
    "https://github.com/" +
    repo +
    "/blob/" +
    sha +
    "/" +
    file.split("/").map(encodeURIComponent).join("/") +
    (line ? "#L" + line : "");
  return (
    <a className="ds-link ds-read" href={href} target="_blank" rel="noopener noreferrer">
      {repo}/{file} · {sha.slice(0, 10)}
      {line ? " · L" + line : ""} ↗
    </a>
  );
}

export function useEvidence(d: Desk, selected: string[], enabled: boolean, question = "") {
  const [focus, setFocus] = useState("");
  useEffect(() => {
    if (!enabled || focus === question.trim()) return;
    const id = setTimeout(() => setFocus(question.trim()), 750);
    return () => clearTimeout(id);
  }, [enabled, question, focus]);
  const current = question.trim() === focus;
  const v = d.view;
  const [choice, choose] = useState("@auto");
  const repo = v.repository ? choice : "";
  const revision = useRevision(v, repo);
  const mapping = { repo, focus, ...revision.mapping };
  const query = useQuery({
    queryKey: [
      "discovery",
      d.tenant,
      d.member,
      v.space.id,
      v.space.rev,
      "evidence",
      selected,
      repo,
      v.repositories,
      v.source_targets,
      revision.mapping,
      focus,
    ],
    queryFn: ({ signal }) =>
      send<Preview>(d, { action: "explore", kind: "auto", private: true, selected, mapping }, true, signal),
    enabled: enabled && v.ai && current && revision.ready,
    gcTime: 0,
    retry: false,
    staleTime: 15000,
    refetchOnWindowFocus: true,
    refetchOnReconnect: false,
    refetchInterval: enabled && v.ai && !repo ? 30000 : false,
  });
  const data = enabled && !query.isError ? query.data?.evidence : undefined;
  const snapshot = data ? query.data?.snapshot : "";
  const ready =
    current &&
    revision.ready &&
    !!snapshot &&
    !query.isFetching &&
    !data?.missing_ref &&
    (!revision.mapping.scope || (!!data?.files?.length && !data.unavailable && !data.quota));
  const extra = ready ? { kind: "auto", mapping: { ...mapping, snapshot } } : {};
  return { data, repo, choose, query, ready, snapshot, extra, revision, mapping };
}
type Props = {
  d: Desk;
  evidence: ReturnType<typeof useEvidence>;
  busy: boolean;
  change: () => void;
};
export function CompanyEvidence({ d, evidence, busy, change }: Props) {
  const t = useD();
  const { data, repo, choose, query } = evidence;
  const apps = data?.applications ?? [],
    docs = data?.documents ?? [],
    related = data?.related ?? [],
    files = data?.files ?? [];
  const count = apps.length + docs.length + related.length + files.length;
  const sources = [
    [t("catalogMatches"), apps.length],
    [t("documentMatches"), docs.length],
    [t("otherMatches"), related.length],
    [t("codeMatches"), files.length],
  ] as const;
  return (
    <section className="ds-stack ds-context" data-testid="company-evidence">
      <strong>{t("context")}</strong>
      <small>{t("contextHelp")}</small>
      {query.isFetching && <span role="status">{t("relatedBusy")}</span>}
      <ErrorNote error={query.error} />
      {count > 0 && (
        <div className="ds-flex">
          {sources.map(
            ([name, n]) =>
              n > 0 && (
                <span key={name} className="ds-pill">
                  {name} · {n}
                </span>
              ),
          )}
        </div>
      )}
      {data?.settings && <EffectiveSettings value={data.settings} />}
      {data && !data.settings && count === 0 && <small>{t("noMatch")}</small>}
      {data && count > 0 && (
        <details>
          <summary>
            {t("evidenceHelp")} · {count}
          </summary>
          <div className="ds-stack ds-gap ds-evidence">
            {data.topics.length > 0 && (
              <small>
                {t("topics")} · {data.topics.slice(0, 6).join(" · ")}
              </small>
            )}
            {apps.map((a) => (
              <div key={a.key}>
                <a className="ds-link" href={"/e/" + a.key} target="_blank" rel="noreferrer">
                  {a.code} · {a.app}
                </a>
                <small>
                  {a.capability}
                  {a.via && " ← " + a.via}
                </small>
              </div>
            ))}
            {docs.map((doc) => (
              <div key={doc.key}>
                <a className="ds-link" href={"/documents/" + doc.key} target="_blank" rel="noreferrer">
                  {doc.key} · {doc.title}
                </a>
                <small>{doc.excerpt.map((s) => s.t).join("")}</small>
              </div>
            ))}
            {related.map((item, i) => (
              <div key={item.kind + item.key + i}>
                <a
                  className="ds-link"
                  target="_blank"
                  rel="noreferrer"
                  href={
                    item.kind === "discovery"
                      ? "/discovery?id=" + encodeURIComponent(item.key)
                      : "/e/" + encodeURIComponent(item.key)
                  }
                >
                  {item.kind === "element" ? item.key : t(item.kind === "discovery" ? "name" : item.kind)} ·{" "}
                  {item.title}
                </a>
                <small>{item.detail}</small>
              </div>
            ))}
            {files.map((file) => (
              <div key={file.repo + "/" + file.path + ":" + file.line + ":" + file.ref + ":" + file.commit}>
                <strong>
                  {file.repo.startsWith("https://github.com/") ? (
                    <SourceLabel label={file.repo + "/" + file.path + "@" + file.commit + "#L" + file.line} />
                  ) : (
                    <>
                      {file.repo}/{file.path} · {file.commit.slice(0, 10)} · L{file.line}
                    </>
                  )}
                </strong>
                {file.ref && (
                  <small className="break-all">
                    {t("codeVersion")} · {file.ref}
                  </small>
                )}
                {file.via && (
                  <small>
                    {t("viaCode")} {file.via}
                  </small>
                )}
                <pre className="ds-read ds-code">{file.text}</pre>
              </div>
            ))}
          </div>
        </details>
      )}
      {!d.view.repository ? (
        <small>{t("noRepo")}</small>
      ) : (
        <>
          <label>
            {t("autoCode")}
            <Select
              className="field"
              disabled={busy}
              value={repo}
              onChange={(ev) => {
                change();
                evidence.revision.reset();
                choose(ev.target.value);
              }}
            >
              <option value="@auto">{t("repoAuto")}</option>
              <option value="">{t("codeOff")}</option>
              {d.view.repositories?.map((x) => (
                <option key={x} value={x}>
                  {x}
                </option>
              ))}
            </Select>
          </label>
          {repo && <SourceRevision repo={repo} config={evidence.revision} busy={busy} change={change} view={d.view} />}
          {repo && <small>{t("codeHelp")}</small>}
          {data?.missing_ref && <small role="alert">{t("missingRevision")}</small>}
          {data?.targets?.length ? <SourceVersions evidence={data} /> : null}
          {repo && data && !files.length && !data.missing_ref && !data.unavailable && !data.quota && (
            <small>{t("noCode")}</small>
          )}
        </>
      )}
      {data?.quota && <small role="status">{t("quota")}</small>}
      {data?.unavailable && <small>{t("codeFailed")}</small>}
      {(data?.partial || data?.more_repos) && <small>{t("codePartial")}</small>}
      {data?.partial_work && <small>{t("partialWork")}</small>}
      {(query.isError || data) && (
        <button
          type="button"
          className="ds-link ds-fit"
          disabled={busy || query.isFetching}
          onClick={() => {
            change();
            void query.refetch();
          }}
        >
          {t("refresh")}
        </button>
      )}
    </section>
  );
}
