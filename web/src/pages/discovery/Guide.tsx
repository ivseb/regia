import { useEffect, useRef, useState } from "react";
import { AiMark } from "../../AiMark";
import { ErrorNote } from "../../ui";
import { CompanyEvidence, SourceLabel, useEvidence } from "./CompanyEvidence";
import { runAnalysis, type Answer, type Mode } from "./analysis";
import { key, pages, send, useD, type Desk, type Page, type Kind } from "./model";
import type { Draft } from "./Records";

type Props = {
  d: Desk;
  go: (page: Page) => void;
  edit: (draft: Draft) => void;
  note: (body: string) => void;
  close: () => void;
};
type Turn = { text: string; answer: Answer; destination: Page };
type DraftKind = Extract<Kind, "vision" | "analysis" | "candidate" | "question">;
const drafts = { vision: "vision", analysis: "analysis", candidates: "candidate", questions: "question" } as const;

// Only known local views are actionable. Model-provided text is never a route.
function destination(text: string): Page | undefined {
  const q = text.toLowerCase();
  if (/\b(vision|visione)\b/.test(q)) return "vision";
  if (/\b(intervist\w*|domand\w*|interview\w*|questions?|approfondiment\w*)\b/.test(q)) return "questions";
  if (/\b(iniziativ\w*|initiativ\w*|br|demand|work package)\b/.test(q)) return "candidates";
  if (/\b(analisi|analysis|impatt\w*|impact\w*)\b/.test(q)) return "analysis";
  if (/\b(font[ei]|sources?)\b/.test(q)) return "sources";
  if (/\b(panoramica|overview)\b/.test(q)) return "home";
}
function task(page?: Page): Mode {
  switch (page) {
    case "vision":
      return "synthesis";
    case "questions":
      return "interview";
    case "candidates":
      return "candidate";
    case "analysis":
      return "analysis";
    default:
      return "ask";
  }
}

export function Guide({ d, go, edit, note, close }: Props) {
  const t = useD();
  const v = d.view;
  const selected = v.sources
    .filter((f) => !f.private)
    .slice(0, 20)
    .map(key);
  const evidence = useEvidence(d, selected, true);
  const [text, set] = useState("");
  const [turns, show] = useState<Turn[]>([]);
  const [error, fail] = useState<unknown>();
  const [consent, allow] = useState(false);
  const [busy, run] = useState(false);
  const [remaining, tick] = useState<number>();
  const ac = useRef<AbortController | null>(null);
  const end = useRef<HTMLDivElement | null>(null);
  const box = useRef<HTMLTextAreaElement | null>(null);
  useEffect(() => () => ac.current?.abort(), []);
  const last = turns.at(-1);
  useEffect(() => {
    if (last) end.current?.scrollIntoView({ block: "nearest" });
  }, [last]);
  function reset() {
    ac.current?.abort();
    show([]);
    allow(false);
    run(false);
    fail(undefined);
  }
  useEffect(() => {
    reset();
  }, [evidence.snapshot]);
  const confirmed = v.records.some((r) => r.kind === "vision" && r.content.confirmed);
  const pending = v.records.filter((r) => r.kind === "question" && !r.content.answer).length;
  const suggest = !selected.length
    ? "startGuide"
    : !confirmed
      ? "visionGuide"
      : pending
        ? "interviewGuide"
        : "initiativeGuide";
  function navigate(page: Page) {
    close();
    go(page);
  }
  const target = destination(text);
  const direct = target && /^(apri|vai |mostrami|portami|open |go to |show me)/i.test(text.trim());
  function fill(value: string) {
    set(value);
    box.current?.focus();
  }
  // No stored chat history. If the context changes, drop every previous turn.
  async function ask(group?: DraftKind) {
    if (busy) return;
    if (!group && direct && target) {
      navigate(target);
      return;
    }
    if (!consent || !evidence.ready || (!text.trim() && !group) || (group && !d.edit)) return;
    const controller = new AbortController();
    ac.current = controller;
    fail(undefined);
    run(true);
    tick(undefined);
    const question = text.trim();
    const history = turns
      .slice(-2)
      .map((row) => row.text.slice(0, 490))
      .join("\n");
    try {
      // A team draft always starts from scratch. No private chat, retrieved context,
      // personal note or previous answer enters this call.
      const mapping = { ...evidence.mapping, focus: question };
      const focused =
        !group && question
          ? await send<{ snapshot: string }>(
              d,
              { action: "explore", kind: "auto", private: true, selected, mapping },
              true,
              controller.signal,
            )
          : undefined;
      const input = group
        ? { action: group === "question" ? "interview" : group, private: false, consent: true, selected }
        : {
            action: task(target),
            private: true,
            consent: true,
            selected,
            text: history ? history + "\n→ " + question : question,
            kind: "auto",
            mapping: { ...mapping, snapshot: focused?.snapshot },
          };
      const answer = await runAnalysis(d, input, controller.signal, tick);
      if (controller.signal.aborted) return;
      const r = answer.result;
      if (group && !answer.personal) {
        const q = r.questions?.[0] ?? r.summary;
        const plan = group === "candidate" || group === "analysis";
        close();
        edit({
          kind: group,
          entry: group === "vision" ? v.records.find((x) => x.kind === "vision") : undefined,
          content: {
            title: (group === "question" ? q : r.title || t(group)).slice(0, 120),
            body: group === "question" ? q : r.summary,
            evidence: r.citations.map((n) => selected[n - 1]).filter(Boolean),
            ...(plan
              ? { requirements: r.requirements, criteria: r.criteria, impacts: r.impacts, estimate: r.estimate }
              : {}),
            ...(group === "candidate" ? { tasks: r.tasks?.map((title) => ({ title })) } : {}),
          },
        });
        return;
      }
      const next = pages.find((p) => p === r.next && p !== "people");
      show((current) => [
        ...current.slice(-5),
        { text: question, answer, destination: target ?? next ?? (pending ? "questions" : "vision") },
      ]);
      set("");
    } catch (err) {
      if (!controller.signal.aborted) fail(err);
    } finally {
      if (!controller.signal.aborted) run(false);
    }
  }
  return (
    <div className="ds ds-guide" data-testid="discovery-chat">
      <div>
        <h3>{v.space.title}</h3>
        <small>{t("chatPrivacy")}</small>
      </div>
      {!last && (
        <div className="ds-stack ds-inset">
          <strong>{t("suggestedStep")}</strong>
          <p>{t(suggest)}</p>
          <div className="ds-flex">
            {d.edit && !selected.length && (
              <button
                className="btn"
                onClick={() => {
                  close();
                  note("");
                }}
              >
                {t("newSource")}
              </button>
            )}
            {(["visionGuide", "interviewGuide", "initiativeGuide"] as const).map((label, i) => (
              <button key={label} type="button" className="ds-link" onClick={() => fill(t(label))}>
                {t((["vision", "questions", "candidates"] as const)[i])}
              </button>
            ))}
          </div>
        </div>
      )}
      <details>
        <summary>
          {t("context")} · {t("sources")} {selected.length}
        </summary>
        <small>{t("sharedScope")}</small>
        {v.sources
          .filter((f) => selected.includes(key(f)))
          .map((f) => (
            <small key={f.id}>
              {f.title} · v{f.version}
            </small>
          ))}
        <CompanyEvidence d={d} busy={busy} evidence={evidence} change={reset} />
      </details>
      <div role="log" className="ds-stack">
        {turns.map(({ text: message, answer: a, destination: p }, i) => {
          const kind = p in drafts ? drafts[p as keyof typeof drafts] : undefined;
          return (
            <div key={i} className="ds-stack ds-inset">
              <strong>{message}</strong>
              <p className="ds-read">{a.result.summary}</p>
              {!!a.result.gaps?.length && <p>{a.result.gaps.join(" ")}</p>}
              {a.result.impacts && <small>{a.result.impacts}</small>}
              {!!a.result.requirements?.length && (
                <details>
                  <summary>{t("analysis")}</summary>
                  <ul>
                    {a.result.requirements.map((r, j) => (
                      <li key={j}>{r}</li>
                    ))}
                  </ul>
                  {a.result.criteria && <small>{a.result.criteria}</small>}
                </details>
              )}
              {a.result.questions?.map((q, j) => (
                <button key={j} className="ds-link ds-fit" onClick={() => fill(q)}>
                  {q}
                </button>
              ))}
              <details>
                <summary>{t("citations")}</summary>
                {a.result.citations.map((n, j) => (
                  <small key={j}>
                    [{n}] <SourceLabel label={a.labels[n - 1]} />
                  </small>
                ))}
                <small>
                  {a.tokens} · {t("tokens")} · {a.cost.toFixed(5)} USD
                </small>
              </details>
              <div className="ds-flex">
                <button className="btn" onClick={() => navigate(p)}>
                  {t("goTo")} {t(p)}
                </button>
                {d.edit && (
                  <button
                    className="ds-link"
                    onClick={() => {
                      close();
                      note(message);
                    }}
                  >
                    {t("asNote")}
                  </button>
                )}
              </div>
              {kind && d.edit && i === turns.length - 1 && (
                <div>
                  <small>{t("groupExplain")}</small>
                  <button
                    className="btn ds-fit"
                    disabled={!consent || busy || !evidence.ready}
                    onClick={() => void ask(kind)}
                  >
                    {t("prepareGroup")} · {t(kind)}
                  </button>
                </div>
              )}
            </div>
          );
        })}
        <div ref={end} />
      </div>
      <ErrorNote error={error} />
      <form
        className="ds-stack"
        onSubmit={(ev) => {
          ev.preventDefault();
          void ask();
        }}
      >
        <label>
          {t("chatPrompt")}
          <textarea
            className="field"
            rows={3}
            ref={box}
            value={text}
            placeholder={t("chatExample")}
            maxLength={700}
            disabled={busy}
            onChange={(ev) => set(ev.target.value)}
          />
        </label>
        <label className="ds-check">
          <input
            type="checkbox"
            checked={consent}
            disabled={!evidence.ready || busy}
            onChange={(ev) => allow(ev.target.checked)}
          />
          {t("chatConsent")}
        </label>
        {evidence.query.isFetching && <small role="status">{t("relatedBusy")}</small>}
        {evidence.query.isError && <ErrorNote error={evidence.query.error} />}
        <div className="ds-flex">
          {busy ? (
            <>
              <span role="status">
                <AiMark busy /> {t("busy")} {remaining}
              </span>
              <button
                type="button"
                className="btn"
                onClick={() => {
                  ac.current?.abort();
                  run(false);
                }}
              >
                {t("stop")}
              </button>
            </>
          ) : (
            <button
              className="btn btn-primary"
              type="submit"
              disabled={!text.trim() || (!direct && (!consent || !evidence.ready))}
            >
              {direct && target ? t("goTo") + " " + t(target) : t("sendChat")}
            </button>
          )}
          {d.edit && !!text.trim() && !busy && (
            <button
              type="button"
              className="ds-link"
              onClick={() => {
                close();
                note(text.trim());
              }}
            >
              {t("asNote")}
            </button>
          )}
        </div>
      </form>
    </div>
  );
}
