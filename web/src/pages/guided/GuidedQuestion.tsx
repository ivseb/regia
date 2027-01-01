import { AiMark } from "../../components/AiMark";
import { question } from "./guidedModel";
import { type GuidedEditorState } from "./useGuidedEditor";

export function GuidedQuestion({ state }: { state: GuidedEditorState["question"] }) {
  const {
    d,
    body,
    t,
    owner,
    portal,
    edit,
    setEdit,
    proposal,
    consent,
    agree,
    showReview,
    box,
    field,
    current,
    answer,
    unsaved,
    online,
    blocked,
    alone,
    writeAlone,
    save,
    suggest,
    billing,
    busy,
    stale,
    conflict,
    proposed,
    select,
    left,
    title,
    talkable,
    talking,
  } = state;
  const done = field === "ready";
  return (
    <>
      {field === "boundary" && d.advice.clash && <div className="gd-conflict">{t("ideaGuide.clash")}</div>}
      <h2 data-testid="guide-question">{question(t, d, field)}</h2>
      {done ? (
        <>
          <p>{t("ideaGuide.ready")}</p>
          {d.stage === "idea" &&
            (owner ? (
              <button
                type="button"
                className="btn btn-primary self-start"
                disabled={busy}
                onClick={() => showReview({ title, text: body, revision: d.revision })}
              >
                {t(portal ? "ideaGuide.portalReview" : "ideaGuide.publish")} →
              </button>
            ) : (
              <p>{t("ideaGuide.ownerOnly")}</p>
            ))}
        </>
      ) : (
        <>
          {field === "boundary" && d.advice.focus === "tax" && (
            <>
              <div className="gd-row">
                {(["ideaGuide.first", "ideaGuide.second"] as const).map((key) => (
                  <button
                    type="button"
                    key={key}
                    className="btn"
                    disabled={busy || stale || conflict}
                    aria-pressed={answer === t(key)}
                    onClick={() => setEdit({ field, text: t(key), revision: d.revision })}
                  >
                    {t(key)}
                  </button>
                ))}
              </div>
              <p className="text-[13px] text-muted">{t("ideaGuide.alternative")}</p>
            </>
          )}
          {d.advice.multi &&
            ["scope", "example", "boundary"].includes(field) &&
            !(field === "scope" && d.advice.scenario === "channels") &&
            !(field === "example" && d.advice.scenario === "transfer") && (
              <p className="text-muted">{t("ideaGuide.cross")}</p>
            )}
          <textarea
            key={field}
            ref={box}
            aria-label={t(`ideaGuide.label.${field}`)}
            data-testid="guide-answer"
            disabled={busy}
            className="field gd-answer"
            maxLength={field === "idea" ? 8000 : field === "summary" ? 4000 : field === "title" ? 180 : 1800}
            placeholder={t("ideaGuide.answer")}
            value={answer}
            onChange={(e) => setEdit({ field, text: e.target.value, revision: edit?.revision ?? d.revision })}
          />
          <div className="gd-row">
            <button
              type="button"
              className="btn btn-primary"
              data-testid="guide-save"
              disabled={busy || !answer.trim() || stale || conflict}
              onClick={() => save.mutate({ field, text: answer })}
            >
              {t(save.isPending ? "ideaGuide.saving" : "ideaGuide.submit")} →
            </button>
            {talking ? (
              <>
                {current && field !== "title" && field !== "idea" && (
                  <button
                    className="gd-link"
                    type="button"
                    disabled={busy || stale || conflict}
                    onClick={() => save.mutate({ field, text: "" })}
                  >
                    {t("ideaGuide.talk.remove")}
                  </button>
                )}
                <button className="gd-link" type="button" disabled={busy} onClick={() => setEdit(undefined)}>
                  {t("ideaGuide.cancel")}
                </button>
              </>
            ) : edit && field !== d.advice.next ? (
              <button className="gd-link" type="button" disabled={busy} onClick={() => select(d.advice.next)}>
                {t("ideaGuide.later")}
              </button>
            ) : (
              left.length > 0 && (
                <button type="button" className="gd-link" disabled={busy} onClick={() => select(left[0])}>
                  {t("ideaGuide.skip")}
                </button>
              )
            )}
          </div>
          {!talking && <p className="text-[13px] text-muted">{t("ideaGuide.hint")}</p>}
        </>
      )}
      {billing && (
        <div className="gd-box" role="status" data-testid="guide-billing">
          <AiMark /> {t("ideaGuide.billing")}
        </div>
      )}
      {d.stage === "idea" && online && !billing && blocked && <p>{t("ideaGuide.requestBlocked")}</p>}
      {talkable && alone && (
        <div className="gd-box" data-testid="talk-help">
          <p>
            <AiMark /> {t("ideaGuide.talk.helpText")}
          </p>
          <button type="button" className="btn mt-2" disabled={busy || unsaved} onClick={() => writeAlone(false)}>
            {t("ideaGuide.talk.help")}
          </button>
        </div>
      )}
      {d.stage === "demand" && online && !billing && (
        <details className="gd-box" data-testid="guide-ai">
          <summary>
            <AiMark busy={suggest.isPending} /> {t("ideaGuide.ai")}
          </summary>
          {blocked ? (
            <p>{t("ideaGuide.requestBlocked")}</p>
          ) : suggest.isPending ? (
            <p role="status">{t("ideaGuide.thinking")}</p>
          ) : (
            <>
              <label className="mt-2 flex items-start gap-2 text-[13px]">
                <input
                  type="checkbox"
                  className="mt-1 shrink-0"
                  checked={consent}
                  disabled={unsaved}
                  onChange={(e) => agree(e.target.checked)}
                />
                {t("ideaGuide.consent")}
              </label>
              <button
                type="button"
                className="btn mt-2"
                disabled={!consent || busy || unsaved}
                onClick={() => suggest.mutate()}
              >
                {t("ideaGuide.send")}
              </button>
            </>
          )}
          {suggest.error && (
            <p role="alert" className="text-flag">
              {t("ideaGuide.aiFail")}
            </p>
          )}
          {proposal && !proposed && <p>{t("ideaGuide.stale")}</p>}
          {proposed && (
            <div className="gd-proposal">
              <span className="gd-tag">{t("ideaGuide.proposal")}</span>
              <strong>{proposed.question}</strong>
              <span>{proposed.why}</span>
              <b>{proposed.title}</b>
              <span>{proposed.summary}</span>
              <button
                className="gd-link self-start"
                type="button"
                disabled={busy || unsaved}
                onClick={() => select("title", proposed.title)}
              >
                {t("ideaGuide.edit", { section: t("ideaGuide.label.title") })}
              </button>
              <button
                className="btn self-start"
                type="button"
                disabled={busy || unsaved}
                onClick={() => select("summary", proposed.summary)}
              >
                {t("ideaGuide.apply")}
              </button>
              <strong>{t("ideaGuide.check")}</strong>
              <span>{proposed.check}</span>
            </div>
          )}
        </details>
      )}
    </>
  );
}
