import { roleLabel } from "../devsecops/RepositoryRoleField";
import { DiscoveryText } from "./DiscoveryText";
import { AIUnavailable, CompanyEvidence, SourceLabel, useEvidence } from "./CompanyEvidence";
import { createPortal } from "react-dom";
import { Select } from "../../components/select";
import { useEffect, useRef, useState } from "react";
import { AiMark } from "../../components/AiMark";
import { ErrorNote } from "../../components/ui";
import { key, send, useD, type Desk, type Kind, type Label, type Proposal } from "./model";
import type { Draft } from "./Records";

import { runAnalysis, type Answer, type Mode } from "./analysis";
type ContextMode = "architecture" | "knowledge" | "repository";
type Evidence = {
  matches?: { key: string; app: string; code: string; capability: string; via?: string }[];
  hits?: { key: string; title: string; excerpt: { t: string }[] }[];
  file?: string;
  commit?: string;
};
type Props = {
  launch?: string;
  consume: () => void;
  host: HTMLDivElement | null;
  evidenceHost: HTMLDivElement | null;
  d: Desk;
  edit: (draft: Draft) => void;
  mode: Mode;
};
const modes: Mode[] = ["synthesis", "ask", "interview", "vision", "analysis", "candidate"];
export function Assistant({ d, edit, mode, host, evidenceHost, launch, consume }: Props) {
  const t = useD(),
    v = d.view;
  const initial = launch && v.ai ? v.sources.find((f) => key(f) === launch) : undefined;
  const [job] = useState(initial);

  const [action, choose] = useState<Mode>(job || mode === "ask" ? "synthesis" : mode),
    [personal, privacy] = useState(true),
    [selected, select] = useState<string[]>(
      job
        ? [key(job)]
        : v.sources
            .filter((f) => !f.private)
            .slice(0, 20)
            .map(key),
    ),
    [text, set] = useState("");
  const [ok, accept] = useState(!!job),
    [result, display] = useState<Answer>(),
    [busy, run] = useState(false),
    [progress, tick] = useState<number>(),
    [error, fail] = useState<unknown>();
  const controller = useRef<AbortController | null>(null);
  const [seconds, elapsed] = useState(0);
  useEffect(() => () => controller.current?.abort(), []);
  useEffect(() => {
    if (!busy) return;
    const start = Date.now();
    const tm = setInterval(() => elapsed(Math.floor((Date.now() - start) / 1000)), 1000);
    return () => clearInterval(tm);
  }, [busy]);
  const [query, search] = useState(""),
    [space, scope] = useState(""),
    [ctx, context] = useState<ContextMode>("architecture");
  const [match, found] = useState<Evidence>(),
    [useMatch, include] = useState(false);
  const automatic = personal && !useMatch;
  const evidence = useEvidence(d, selected, automatic, text);
  const pendingContext = automatic && !evidence.ready;
  const started = useRef(false);
  const previous = useRef("");
  useEffect(() => {
    if (previous.current && previous.current !== evidence.snapshot) reset();
    previous.current = evidence.snapshot ?? "";
  }, [evidence.snapshot]);
  useEffect(() => {
    if (!job || started.current || pendingContext || !ok || !automatic) return;
    const timer = setTimeout(() => {
      started.current = true;
      consume();
      void analyse(false);
    }, 0);
    return () => clearTimeout(timer);
  }, [job, pendingContext, ok, automatic]);
  const contexts = (["architecture", "knowledge", "repository"] as const).filter((k) => v[k]);
  const source = contexts.includes(ctx) ? ctx : contexts[0];
  const files = v.sources.filter((f) => !f.private || personal);
  const reset = () => {
    display(undefined);
    accept(false);
    fail(undefined);
  };
  const resetContext = () => {
    reset();
    found(undefined);
    include(false);
  };
  async function analyse(lookup: boolean) {
    if (busy) return;
    const ac = new AbortController();
    controller.current = ac;

    run(true);
    elapsed(0);
    fail(undefined);
    tick(undefined);
    display(undefined);
    try {
      if (lookup) {
        const file = source === "repository";
        const evidence = await send<Evidence>(
          d,
          file
            ? { action: "file", project: space.trim(), id: query.trim() }
            : { action: "context", kind: source, title: space.trim(), text: query },
          file,
          ac.signal,
        );
        if (!ac.signal.aborted) found(evidence);
        return;
      }
      const extra = automatic
        ? evidence.extra
        : useMatch && personal && match
          ? source === "repository"
            ? { project: space.trim(), id: query.trim(), mapping: { commit: match.commit } }
            : { kind: source, mapping: { space: space.trim(), query } }
          : {};
      const output = await runAnalysis(
        d,
        { action, private: personal, selected, text, consent: ok, ...extra },
        ac.signal,
        tick,
      );
      if (!ac.signal.aborted) display(output);
    } catch (x) {
      if (!ac.signal.aborted) fail(x);
    } finally {
      if (ac === controller.current) {
        run(false);
        accept(false);
      }
    }
  }
  const answer = result?.result;
  useEffect(() => {
    if (answer && host) host.scrollIntoView({ block: "start" });
  }, [answer, host]);
  function draft(kind: Kind, q?: string) {
    if (!answer || result?.personal || !d.edit) return;
    const entry = kind === "vision" ? v.records.find((x) => x.kind === "vision") : undefined;
    const c: Proposal = {
      title: q?.slice(0, 120) || answer.title || t(kind),
      body: q || [answer.summary, ...(answer.gaps ?? [])].join("\n\n"),
      evidence: answer.citations.map((n) => selected[n - 1]).filter(Boolean),
    };
    if (kind === "candidate" || kind === "analysis")
      Object.assign(c, {
        requirements: answer.requirements,
        criteria: answer.criteria,
        estimate: answer.estimate,
        impacts: answer.impacts,
        tasks: kind === "candidate" ? answer.tasks?.map((title) => ({ title })) : [],
      });
    edit({ kind, entry, content: c });
  }
  const groups: (Label | "tasks")[] = ["facts", "gaps", "questions", "requirements", "tasks"];
  const evidencePanel = v.ai && automatic && <CompanyEvidence d={d} busy={busy} evidence={evidence} change={reset} />;
  return (
    <aside className="ds-assistant ds-stack">
      <h2 className="ds-flex">
        <AiMark busy={busy} />
        {t("ai")}
      </h2>
      {evidenceHost ? createPortal(evidencePanel, evidenceHost) : evidencePanel}
      {!!contexts.length && (
        <details className="ds-context">
          <summary>{t("manualSearch")}</summary>
          <fieldset disabled={busy} className="ds-stack ds-gap">
            <Select
              className="field"
              aria-label={t("context")}
              value={source}
              onChange={(ev) => {
                resetContext();
                context(ev.target.value as ContextMode);
                search("");
                scope(ev.target.value === "repository" ? (v.repositories?.[0] ?? "") : "");
              }}
            >
              {contexts.map((c) => (
                <option key={c} value={c}>
                  {t(c)}
                </option>
              ))}
            </Select>
            {source !== "architecture" && (
              <label>
                {source === "repository" ? t("repoName") : t("space")}
                {source === "repository" ? (
                  <Select
                    className="field"
                    value={space}
                    onChange={(e) => {
                      scope(e.target.value);
                      resetContext();
                    }}
                  >
                    {!space && <option value="">—</option>}
                    {v.repositories?.map((x) => (
                      <option key={x} value={x}>
                        {[v.source_targets?.[x]?.catalog_application, x, roleLabel(v.source_targets?.[x]?.role)]
                          .filter(Boolean)
                          .join(" · ")}
                      </option>
                    ))}
                  </Select>
                ) : (
                  <input
                    className="field"
                    value={space}
                    onChange={(e) => {
                      scope(e.target.value);
                      resetContext();
                    }}
                  />
                )}
              </label>
            )}
            <label>
              {t(source === "repository" ? "file" : "query")}
              <input
                className="field"
                value={query}
                onChange={(e) => {
                  search(e.target.value);
                  resetContext();
                }}
              />
            </label>
            <button
              className="btn"
              disabled={!query.trim() || (source !== "architecture" && !space.trim())}
              onClick={() => void analyse(true)}
            >
              {t("lookup")}
            </button>
            {match?.matches?.map((m) => (
              <div key={m.key}>
                <strong>
                  {m.key} · {m.app}
                </strong>
                <small>
                  {m.capability} {m.via && " ← " + m.via}
                </small>
              </div>
            ))}
            {match?.hits?.map((m) => (
              <div key={m.key}>
                <strong>
                  {m.key} · {m.title}
                </strong>
                <small>{m.excerpt.map((s) => s.t).join("")}</small>
              </div>
            ))}
            {match?.commit && (
              <>
                <small>
                  {match.commit} · {t("codeLimit")}
                </small>
                <div className="ds-read ds-code">{match.file}</div>
              </>
            )}
            {match && !(match.matches?.length || match.hits?.length || match.commit) ? (
              <small>{t("noMatch")}</small>
            ) : (
              match &&
              v.ai && (
                <label className="ds-check">
                  <input
                    type="checkbox"
                    checked={useMatch}
                    onChange={(e) => {
                      include(e.target.checked);
                      if (e.target.checked) {
                        privacy(true);
                      }
                      reset();
                    }}
                  />
                  {t("useContext")}
                </label>
              )
            )}
          </fieldset>
        </details>
      )}
      {!v.ai ? (
        <AIUnavailable view={v} />
      ) : (
        <>
          <small>{personal ? t("infoPersonal") : t("aiHint")}</small>
          {!v.sources.length && <small>{t("goalOnly")}</small>}
          {v.records.some(
            (r) => r.kind === "vision" && r.content.confirmed && v.sources.some((f) => !f.private && f.at > r.at),
          ) && <strong>{t("updatePrompt")}</strong>}
          <fieldset disabled={busy} className="ds-stack">
            <Select
              className="field"
              aria-label={t("ai")}
              value={action}
              onChange={(ev) => {
                choose(ev.target.value as Mode);
                reset();
              }}
            >
              {modes.map((k) => (
                <option key={k} value={k}>
                  {t(k === "interview" ? "interviewAI" : k)}
                </option>
              ))}
            </Select>
            {d.edit && (
              <label className="ds-check">
                <input
                  type="checkbox"
                  checked={personal}
                  onChange={(e) => {
                    privacy(e.target.checked);
                    select(selected.filter((ref) => v.sources.some((f) => !f.private && key(f) === ref)));

                    include(false);
                    reset();
                  }}
                />
                {t("personal")}
              </label>
            )}
            <details open={files.length <= 5}>
              <summary>
                {t("sources")} · {selected.length}/{files.length}
              </summary>
              {files.map((f) => {
                const ref = key(f);
                return (
                  <label className="ds-check" key={ref}>
                    <input
                      type="checkbox"
                      checked={selected.includes(ref)}
                      disabled={selected.length >= 20 && !selected.includes(ref)}
                      onChange={(ev) => {
                        select(ev.target.checked ? [...selected, ref] : selected.filter((k) => k !== ref));
                        reset();
                      }}
                    />
                    <span>
                      {f.title} · v{f.version}
                      {f.private && " · " + t("private")}
                    </span>
                  </label>
                );
              })}
            </details>
            <label>
              {t("askText")}
              <textarea
                rows={3}
                className="field"
                maxLength={1500}
                value={text}
                onChange={(e) => {
                  set(e.target.value);
                  reset();
                }}
              />
            </label>
            <label className="ds-check">
              <input
                type="checkbox"
                disabled={pendingContext}
                checked={ok}
                onChange={(e) => accept(e.target.checked)}
              />
              {t(evidence.snapshot || useMatch ? "autoSent" : "consent")}
            </label>
            <button
              className="btn btn-primary"
              onClick={() => void analyse(false)}
              disabled={
                !ok ||
                pendingContext ||
                (!["vision", "synthesis", "ask", "interview"].includes(action) &&
                  !selected.length &&
                  !useMatch &&
                  !v.records.some((r) => r.content.confirmed && ["vision", "decision", "question"].includes(r.kind)))
              }
            >
              {t("run")}
            </button>
          </fieldset>
        </>
      )}
      {busy && (
        <div role="status" className="ds-stack">
          <span>
            {t("busy")} · {seconds}s
          </span>
          {progress !== undefined && (
            <span>
              {t("chunks")} · {progress}
            </span>
          )}
          <button className="btn" onClick={() => controller.current?.abort()}>
            {t("stop")}
          </button>
        </div>
      )}
      <ErrorNote error={error} />
      {host &&
        answer &&
        result &&
        createPortal(
          <div className="ds-stack ds-answer" role="status">
            <div className="ds-line">
              <span className="ds-pill">
                <AiMark />
                {t("reviewAI")} · {t("private")}
              </span>
              <button className="ds-link" type="button" aria-label={t("closeResult")} onClick={reset}>
                ×
              </button>
            </div>
            <h3>{answer.title}</h3>
            {["synthesis", "vision"].includes(action) &&
              v.records
                .filter((r) => r.kind === "vision")
                .map((r) => (
                  <details key={r.id}>
                    <summary>
                      {t("wasVision")} · v{r.version}
                    </summary>
                    <DiscoveryText text={r.content.body} />
                  </details>
                ))}
            <DiscoveryText text={answer.summary} />
            {groups.map((name) => {
              const values = answer[name as "gaps" | "facts" | "questions" | "requirements" | "tasks"];
              return (
                !!values?.length && (
                  <div key={name}>
                    <strong>{t(name === "tasks" ? "work" : name === "questions" ? "suggestions" : name)}</strong>
                    <ul>
                      {values.map((v, i) => (
                        <li key={i}>
                          <DiscoveryText text={v} />
                          {name === "questions" && !result.personal && d.edit && (
                            <button type="button" className="ds-link ds-inline" onClick={() => draft("question", v)}>
                              + {t("add")}
                            </button>
                          )}
                        </li>
                      ))}
                    </ul>
                  </div>
                )
              );
            })}
            {[answer.criteria, answer.impacts, answer.estimate].filter(Boolean).map((x, i) => (
              <DiscoveryText key={i} text={x ?? ""} />
            ))}
            <strong>{t("citations")}</strong>
            {answer.citations.map((n, i) => (
              <small key={i}>
                [{n}] <SourceLabel label={result.labels[n - 1]} />
              </small>
            ))}
            <small>
              {result.tokens} {t("tokens")} · {t("cost")} {result.cost.toFixed(5)} USD
            </small>
            {d.edit && result.personal && (
              <>
                <small>{t("sourceOnly")}</small>
                <button
                  type="button"
                  className="btn"
                  onClick={() => {
                    resetContext();
                    privacy(false);
                    set("");

                    if (action === "ask") choose("synthesis");
                    select(
                      v.sources
                        .filter((f) => !f.private)
                        .slice(0, 20)
                        .map(key),
                    );
                  }}
                >
                  {t("groupRun")}
                </button>
              </>
            )}
            {d.edit && !result.personal && (
              <button
                className="btn"
                onClick={() =>
                  draft(
                    action === "synthesis"
                      ? "vision"
                      : action === "candidate" || action === "vision"
                        ? action
                        : "analysis",
                  )
                }
              >
                {t("draft")}
              </button>
            )}
          </div>,
          host,
        )}
    </aside>
  );
}
