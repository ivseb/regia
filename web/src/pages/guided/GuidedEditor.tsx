import { ErrorNote } from "../../components/ui";
import { GuidedPeople } from "./GuidedPeople";
import { Talk } from "./Talk";
import { SimilarBox } from "../portal/SimilarBox";
import { useGuidedEditor, type GuidedEditorProps } from "./useGuidedEditor";
import { GuidedPreview } from "./GuidedPreview";
import { GuidedQuestion } from "./GuidedQuestion";
import { GuidedPublication } from "./GuidedPublication";

export function GuidedEditor(props: GuidedEditorProps) {
  const state = useGuidedEditor(props);
  const {
    d,
    close,
    first,
    refresh,
    update,
    body,
    t,
    me,
    tenant,
    owner,
    portal,
    entries,
    entry,
    edit,
    setEdit,
    review,
    showReview,
    field,
    current,
    unsaved,
    seq,
    count,
    assistant,
    writeAlone,
    setTyping,
    setWaiting,
    save,
    busy,
    stale,
    conflict,
    compare,
    official,
    talkable,
    talking,
    finish,
  } = state;
  return (
    <div className="gd-grid">
      <section className="gd-write">
        <div className="gd-row">
          <span className="gd-tag">
            {t(d.stage === "demand" ? "ideaGuide.demand" : "ideaGuide.request")}
            {d.request && " · " + d.request}
          </span>
          {!talking && (
            <span className="text-[13px] text-muted">{t("ideaGuide.number", { n: count, total: seq.length })}</span>
          )}
        </div>
        {!talking && (
          <div className="gd-ticks" aria-hidden="true">
            {seq.map((k) => (
              <span key={k} className={d.answers[k] ? "gd-done" : field === k ? "gd-now" : ""} />
            ))}
          </div>
        )}
        {talking && (
          <div hidden={!!edit || !!review}>
            <Talk
              d={d}
              tenant={tenant}
              me={me?.member_id}
              entry={portal ? entry : ""}
              local={assistant.local}
              first={first}
              ready={!portal || !entries.isPending}
              busy={busy}
              setBusy={setWaiting}
              typing={setTyping}
              refresh={refresh}
              update={update}
              manual={() => writeAlone(true)}
              finish={owner ? finish : undefined}
            />
          </div>
        )}
        {official || review ? (
          <GuidedPublication state={state.publication} />
        ) : talking && !edit ? null : (
          <GuidedQuestion state={state.question} />
        )}
        {stale || conflict ? (
          <div role="alert" className="gd-conflict">
            {t("ideaGuide.conflict")}
            {stale ? (
              <>
                <p>
                  {t("ideaGuide.now")} · {current || body}
                </p>
                <button
                  className="btn"
                  type="button"
                  onClick={() => {
                    if (edit) setEdit({ ...edit, revision: d.revision });
                    if (review) showReview(undefined);
                    save.reset();
                  }}
                >
                  {t("ideaGuide.revise")}
                </button>
              </>
            ) : (
              <button className="btn" type="button" onClick={() => void compare()}>
                {t("ideaGuide.reload")}
              </button>
            )}
          </div>
        ) : (
          <ErrorNote error={save.error} />
        )}
        <button
          type="button"
          className="gd-link gd-phone"
          onClick={() => document.getElementById("guided-preview")?.scrollIntoView()}
        >
          {t("ideaGuide.preview")} ↓
        </button>
        {talkable && !review && d.answers.title && (
          <SimilarBox text={d.answers.title} onLeave={close} inside={!portal} />
        )}
        <GuidedPeople d={d} owner={!!owner} busy={busy || unsaved} save={save.mutate} />
        <details className="gd-box">
          <summary>{t("ideaGuide.timeline")}</summary>
          {d.recent.map((h) => (
            <div key={h.revision} className="border-t border-hair py-2 text-[13px]">
              <strong>{h.author}</strong> · {t(`ideaGuide.label.${h.field}`)} · {new Date(h.at).toLocaleString()}
              <p className="whitespace-pre-wrap">{h.text}</p>
            </div>
          ))}
        </details>
        {owner && (
          <button
            type="button"
            className="gd-link self-start text-[13px]"
            disabled={busy}
            onClick={() => {
              if (window.confirm(t("ideaGuide.confirmDelete"))) save.mutate({ field: "delete" });
            }}
          >
            {t("ideaGuide.delete")}
          </button>
        )}
      </section>
      <GuidedPreview state={state.preview} />
    </div>
  );
}
