import { useEffect, useRef, useState } from "react";
import { AiMark } from "../../components/AiMark";
import { ErrorNote } from "../../components/ui";
import { CompanyEvidence, useEvidence } from "./CompanyEvidence";
import { GuideHistory, type Turn } from "./GuideHistory";
import { runAnalysis } from "./analysis";
import { key, useD, type Desk } from "./model";

type Props = {
  d: Desk;
  note: (body: string) => void;
  close: () => void;
};
export function Guide({ d, note, close }: Props) {
  const t = useD();
  const v = d.view;
  const selected = v.sources
    .filter((f) => !f.private)
    .slice(0, 20)
    .map(key);
  const [text, set] = useState("");
  const [turns, show] = useState<Turn[]>([]);
  const [error, fail] = useState<unknown>();
  const last = turns.at(-1);
  const focus = text.trim() || last?.text || "";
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
  function fill(value: string) {
    set(value);
    box.current?.focus();
  }
  // Nella cronologia della domanda entrano solo i testi scritti dalla persona.
  async function ask() {
    if (busy || !consent || !evidence.ready || !text.trim()) return;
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
      const answer = await runAnalysis(
        d,
        {
          action: "ask",
          private: true,
          consent: true,
          selected,
          text: history ? history + "\n→ " + question : question,
          ...evidence.extra,
        },
        controller.signal,
        tick,
      );
      if (controller.signal.aborted) return;
      show((current) => [...current.slice(-5), { text: question, answer }]);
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
          fill={fill}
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
            <button className="btn btn-primary" type="submit" disabled={!text.trim() || !consent || !evidence.ready}>
              {t("sendChat")}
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
