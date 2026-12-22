import { useEffect, useRef, useState } from "react";
import { AiMark } from "../../components/AiMark";
import { ErrorNote } from "../../components/ui";
import { CompanyEvidence, useEvidence } from "./CompanyEvidence";
import { GuideHistory, type Turn, type DraftKind } from "./GuideHistory";
import { runAnalysis, destination, task } from "./analysis";
import { key, pages, useD, type Desk, type Page } from "./model";
import { useN } from "./notebook";
import type { Draft } from "./Records";

type Props = {
  d: Desk;
  go: (page: Page) => void;
  edit: (draft: Draft) => void;
  note: (body: string) => void;
  close: () => void;
};
export function Guide({ d, go, edit, note, close }: Props) {
  const t = useD();
  const n = useN();
  const v = d.view;
  const selected = v.sources
    .filter((f) => !f.private)
    .slice(0, 20)
    .map(key);
  const [text, set] = useState("");
  const [turns, show] = useState<Turn[]>([]);
  const [error, fail] = useState<unknown>();
  const target = destination(text);
  const direct = target && /^(apri|vai |mostrami|portami|open |go to |show me)/i.test(text.trim());
  const last = turns.at(-1);
  const focus = direct ? "" : text.trim() || last?.text || "";
  const evidence = useEvidence(d, selected, true, focus);
  const [approved, allow] = useState<string>();
  const consent = !!approved && approved === evidence.snapshot && focus === evidence.mapping.focus;
  const [busy, run] = useState(false);
  const [remaining, tick] = useState<number>();
  const ac = useRef<AbortController | null>(null);
  const end = useRef<HTMLDivElement | null>(null);
  const box = useRef<HTMLTextAreaElement | null>(null);
  useEffect(() => () => ac.current?.abort(), []);
  useEffect(() => {
    if (last) end.current?.scrollIntoView({ block: "nearest" });
  }, [last]);
  function reset() {
    ac.current?.abort();
    show([]);
    allow(undefined);
    run(false);
    fail(undefined);
  }
  // Una nuova domanda aggiorna l’anteprima. Una revoca o la modifica
  // della stessa fonte invalida anche le risposte già mostrate.
  const previous = useRef({ focus: "", snapshot: "", revision: v.space.rev });
  const currentFocus = evidence.mapping.focus;
  useEffect(() => {
    const old = previous.current;
    const snapshot = evidence.snapshot ?? "";
    if (
      evidence.query.isError ||
      old.revision !== v.space.rev ||
      (snapshot && old.snapshot && old.focus === currentFocus && old.snapshot !== snapshot)
    )
      reset();
    if (snapshot) previous.current = { focus: currentFocus, snapshot, revision: v.space.rev };
  }, [currentFocus, evidence.snapshot, evidence.query.isError, v.space.rev]);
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
  function fill(value: string) {
    set(value);
    box.current?.focus();
  }
  // Nella cronologia della domanda entrano solo i testi scritti dalla persona.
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
      // La bozza condivisa rielabora soltanto fonti comuni. Per l'analisi
      // personale vale l'impronta mostrata prima del consenso.
      const input = group
        ? { action: group === "question" ? "interview" : group, private: false, consent: true, selected }
        : {
            action: task(target),
            private: true,
            consent: true,
            selected,
            text: history ? history + "\n→ " + question : question,
            ...evidence.extra,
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
                {n("note.write")}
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
        <GuideHistory
          turns={turns}
          canEdit={d.edit}
          canPrepare={consent && !busy && evidence.ready}
          fill={fill}
          navigate={navigate}
          ask={ask}
          save={(message) => {
            close();
            note(message);
          }}
        />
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
            onChange={(ev) => allow(ev.target.checked ? evidence.snapshot : undefined)}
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
