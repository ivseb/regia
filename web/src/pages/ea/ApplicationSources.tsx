import { useState, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { applicationSourcesApi, type SourceBinding } from "../../api/applicationSourcesApi";
import { tr } from "../../i18n/core";
import { useDebounced } from "../../lib/useDebounced";
import { Select } from "../../components/select";
import { RepositoryRoleField, RoleDetails } from "../devsecops/RepositoryRoleField";
import { SourceReaders } from "./SourceReaders";
import { ErrorNote } from "../../components/ui";

const empty: SourceBinding = {
  name: "",
  repository: "",
  branch: "",
  default: "HEAD",
  revision: "",
  active: true,
  enabled: false,
};

export function ApplicationSources({
  app,
  children,
}: {
  app: string;
  children: (controls: (name: string) => ReactNode) => ReactNode;
}) {
  const qc = useQueryClient();
  const [draft, setDraft] = useState<SourceBinding>();
  const [adding, add] = useState(false);
  const [isPublic, choosePublic] = useState(false);
  const [filter, search] = useState("");
  const [reason, explain] = useState("");
  const [remove, mark] = useState(false);
  const [saved, notice] = useState(false);
  const text = useDebounced(filter);
  const key = ["app-sources", app];
  const query = useQuery({ queryKey: key, queryFn: () => applicationSourcesApi.list(app), retry: false });
  const catalog = query.data;
  const candidates = useQuery({
    queryKey: ["source-candidates", app, text],
    queryFn: () => applicationSourcesApi.candidates(text),
    enabled: !!catalog?.configure && adding && !isPublic,
    gcTime: 0,
  });
  function reset() {
    setDraft(undefined);
    add(false);
    choosePublic(false);
    search("");
    explain("");
    mark(false);
    notice(false);
  }
  const save = useMutation({
    mutationFn: (source: SourceBinding) => applicationSourcesApi.save(app, source, reason, adding, remove),
    onSuccess: (data) => {
      qc.setQueryData(key, data);
      for (const name of ["app-context", "discovery", "source-candidates", "gh-repos", "gh-integrations"])
        void qc.invalidateQueries({ queryKey: [name] });
      reset();
      notice(true);
    },
  });
  if (!catalog) return <>{children(() => null)}</>;
  const choices = candidates.data?.items ?? [];
  const valid =
    !!draft &&
    !!(draft.repository || /^https:\/\/github\.com\/[a-z\d][a-z\d-]*\/[a-z\d_.-]+$/i.test(draft.name)) &&
    Array.from(reason.trim()).length >= 10;
  return (
    <div data-testid="application-sources" className="mt-2 grid min-w-0 gap-2">
      {children((name) => {
        const matches = catalog.items?.filter((item) => item.name === name);
        if (matches?.length !== 1) return null;
        const item = matches[0];
        return (
          <div key={item.repository || item.name} className="grid min-w-0 gap-1">
            {item.role && <RoleDetails role={item.role} checks={item.documentation_checks} />}
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <span className="break-all">
                {tr("context.source.branch")} ·{" "}
                {item.branch || (item.default === "HEAD" ? tr("context.source.default") : item.default)}
              </span>
              {catalog.discovery && (
                <span className="text-muted">
                  {tr(
                    !item.active
                      ? "context.source.inactive"
                      : item.enabled
                        ? "context.source.allowed"
                        : "context.source.denied",
                  )}
                </span>
              )}
              {catalog.discovery && catalog.configure && item.enabled && (
                <small>
                  {catalog.readers?.[item.name]?.length
                    ? tr("context.source.delegates", { count: catalog.readers[item.name].length })
                    : tr("context.source.adminOnly")}
                </small>
              )}
              {catalog.edit && (
                <button
                  type="button"
                  className="btn"
                  disabled={!!draft}
                  onClick={() => {
                    save.reset();
                    reset();
                    setDraft({
                      ...item,
                      enabled: catalog.discovery && item.enabled,
                      role: catalog.configure ? item.role : undefined,
                      readers:
                        catalog.configure && catalog.discovery ? (catalog.readers?.[item.name] ?? []) : undefined,
                    });
                  }}
                >
                  {tr("context.source.edit")}
                </button>
              )}
            </div>
          </div>
        );
      })}
      {catalog.configure && !draft && (
        <div>
          <button
            type="button"
            className="btn"
            onClick={() => {
              save.reset();
              reset();
              add(true);
              setDraft(empty);
            }}
          >
            {tr("context.source.add")}
          </button>
        </div>
      )}
      {saved && <span role="status">{tr("context.source.saved")}</span>}
      {draft && (
        <fieldset disabled={save.isPending} className="ds-card grid min-w-0 gap-3">
          <legend className="break-all font-semibold">{adding ? tr("context.source.add") : draft.name}</legend>
          {adding && (
            <>
              <label>
                {tr("context.source.origin")}
                <Select
                  className="field"
                  value={isPublic ? "public" : "integration"}
                  onChange={(e) => {
                    choosePublic(e.target.value === "public");
                    setDraft(empty);
                  }}
                >
                  <option value="integration">{tr("context.source.integration")}</option>
                  <option value="public">{tr("context.source.public")}</option>
                </Select>
              </label>
              {isPublic ? (
                <label>
                  {tr("context.source.url")}
                  <input
                    type="url"
                    className="field"
                    value={draft.name}
                    onChange={(e) => setDraft({ ...draft, name: e.target.value.trim() })}
                  />
                </label>
              ) : (
                <>
                  <label>
                    {tr("context.source.search")}
                    <input
                      type="search"
                      className="field"
                      value={filter}
                      onChange={(e) => {
                        search(e.target.value);
                        setDraft(empty);
                      }}
                    />
                  </label>
                  <label>
                    {tr("context.app.repository")}
                    <Select
                      className="field"
                      disabled={candidates.isFetching || filter !== text}
                      value={draft.repository}
                      onChange={(e) => setDraft(choices.find((x) => x.repository === e.target.value) ?? empty)}
                    >
                      <option value="">{tr("context.source.choose")}</option>
                      {choices.map((r) => (
                        <option key={r.repository} value={r.repository}>
                          {r.name} · {r.default}
                        </option>
                      ))}
                    </Select>
                  </label>
                  {candidates.isError ? (
                    <ErrorNote error={candidates.error} />
                  ) : !candidates.isFetching && !choices.length ? (
                    <small>{tr("context.source.empty")}</small>
                  ) : (
                    candidates.data?.more && <small>{tr("context.source.more")}</small>
                  )}
                </>
              )}
            </>
          )}
          {!remove && (
            <>
              {catalog.configure && draft.repository && draft.role && (
                <>
                  <RepositoryRoleField
                    role={draft.role}
                    change={(role) => setDraft({ ...draft, role, documentation_checks: false })}
                  />
                  {draft.role === "documentation" && (
                    <label className="flex items-start gap-2">
                      <input
                        type="checkbox"
                        checked={!!draft.documentation_checks}
                        onChange={(e) => setDraft({ ...draft, documentation_checks: e.target.checked })}
                      />
                      {tr("context.source.checks")}
                    </label>
                  )}
                  {!adding && <small>{tr("context.source.history")}</small>}
                </>
              )}
              <label>
                {tr("context.source.branch")}
                <input
                  className="field"
                  value={draft.branch}
                  maxLength={180}
                  placeholder={draft.default === "HEAD" ? tr("context.source.default") : draft.default}
                  onChange={(e) => setDraft({ ...draft, branch: e.target.value })}
                />
              </label>
              <small>{tr("context.source.help")}</small>
              {catalog.configure && catalog.discovery && (
                <label className="flex items-start gap-2">
                  <input
                    type="checkbox"
                    checked={draft.enabled}
                    disabled={!draft.active && !draft.enabled}
                    onChange={(e) => setDraft({ ...draft, enabled: e.target.checked })}
                  />
                  {tr("context.source.allow")}
                </label>
              )}
            </>
          )}
          {!remove &&
            catalog.discovery &&
            draft.enabled &&
            (draft.role === "application" || draft.role === "pipeline") && (
              <small>{tr("context.source.workflow")}</small>
            )}
          {!remove && catalog.configure && catalog.discovery && draft.enabled && (
            <SourceReaders readers={draft.readers ?? []} change={(readers) => setDraft({ ...draft, readers })} />
          )}
          {!remove && !draft.enabled && !!draft.readers?.length && <small>{tr("context.source.clear")}</small>}
          {!adding && !draft.repository && catalog.configure && (
            <label>
              <input type="checkbox" checked={remove} onChange={(e) => mark(e.target.checked)} />{" "}
              {tr("context.source.remove")}
            </label>
          )}
          <label>
            {tr("context.source.reason")}
            <input className="field" value={reason} maxLength={500} onChange={(e) => explain(e.target.value)} />
          </label>
          {save.isError && <ErrorNote error={save.error} />}
          <div className="flex flex-wrap gap-2">
            <button type="button" className="btn btn-primary" disabled={!valid} onClick={() => save.mutate(draft)}>
              {tr("context.source.save")}
            </button>
            <button type="button" className="btn" onClick={reset}>
              {tr("context.source.cancel")}
            </button>
          </div>
        </fieldset>
      )}
    </div>
  );
}
