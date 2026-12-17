import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { send, useD, type Desk, type View } from "./model";
import { ErrorNote } from "../../ui";
import { Select } from "../../select";

type Preview = {
  snapshot: string;
  evidence: {
    topics: string[];
    applications?: { key: string; code: string; app: string; capability: string; via?: string }[];
    documents?: { key: string; title: string; excerpt: { t: string }[] }[];
    files?: { repo: string; path: string; commit: string; text: string }[];
    unavailable?: boolean;
    partial?: boolean;
  };
};
export function AIUnavailable({ view }: { view: View }) {
  const t = useD();
  const messages = {
    local: "reasonLocal",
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
        <a href={view.ai_reason === "local" ? "/discovery" : "/configurazione/ai"} className="ds-link">
          {t(view.ai_reason === "local" ? "manage" : "configureAI")}
        </a>
      ) : (
        <small>{t("askAdmin")}</small>
      )}
    </div>
  );
}

type Props = {
  d: Desk;
  selected: string[];
  include: (snapshot: string, repo: string) => void;
  active: boolean;
  busy: boolean;
};
export function CompanyEvidence({ d, selected, include, active, busy }: Props) {
  const t = useD();
  const [repo, choose] = useState("");
  const v = d.view;
  const query = useQuery({
    queryKey: ["discovery", d.tenant, d.member, v.space.id, v.space.rev, "evidence", selected, repo],
    queryFn: ({ signal }) =>
      send<Preview>(d, { action: "explore", kind: "auto", private: true, selected, mapping: { repo } }, true, signal),
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
  const data = query.data?.evidence;
  const apps = data?.applications ?? [],
    docs = data?.documents ?? [],
    files = data?.files ?? [];
  const count = apps.length + docs.length + files.length;
  return (
    <section className="ds-stack ds-context" data-testid="company-evidence">
      <strong>{t("context")}</strong>
      <small>{t("contextHelp")}</small>
      {!v.repository && <small>{t("noRepo")}</small>}
      {data && !!data.topics.length && (
        <small>
          {t("topics")} · {data.topics.slice(0, 6).join(" · ")}
        </small>
      )}
      {v.repository && (
        <label>
          {t("autoCode")}
          <Select
            className="field"
            disabled={busy}
            value={repo}
            onChange={(ev) => {
              include("", "");
              choose(ev.target.value);
            }}
          >
            <option value="">{t("codeOff")}</option>
            {v.repositories?.map((x) => (
              <option key={x} value={x}>
                {x}
              </option>
            ))}
          </Select>
          <small>{t("codeHelp")}</small>
        </label>
      )}
      {query.isFetching && <span role="status">{t("relatedBusy")}</span>}
      <ErrorNote error={query.error} />
      {data?.unavailable && <small>{t("codeFailed")}</small>}
      {data?.partial && <small>{t("codePartial")}</small>}
      {repo && data && !files.length && !data.unavailable && <small>{t("noCode")}</small>}
      {data &&
        (count > 0 ? (
          <>
            <details>
              <summary>
                {t("evidenceHelp")} · {count}
              </summary>
              <div className="ds-stack ds-gap">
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
                    <a className="ds-link" href={"/documenti/" + doc.key} target="_blank" rel="noreferrer">
                      {doc.key} · {doc.title}
                    </a>
                    <small>{doc.excerpt.map((s) => s.t).join("")}</small>
                  </div>
                ))}
                {files.map((file) => (
                  <div key={file.path}>
                    <strong>
                      {file.path} · {file.commit.slice(0, 10)}
                    </strong>
                    <pre className="ds-read ds-code">{file.text}</pre>
                  </div>
                ))}
              </div>
            </details>
            <label className="ds-check">
              <input
                type="checkbox"
                disabled={busy || query.isFetching}
                checked={active}
                onChange={(ev) => include(ev.target.checked ? query.data!.snapshot : "", repo)}
              />
              {t("checkEvidence")}
            </label>
          </>
        ) : (
          <small>{t("noMatch")}</small>
        ))}
      {(query.isError || data) && (
        <button
          type="button"
          className="ds-link ds-fit"
          disabled={busy || query.isFetching}
          onClick={() => {
            include("", "");
            void query.refetch();
          }}
        >
          {t("refresh")}
        </button>
      )}
    </section>
  );
}
