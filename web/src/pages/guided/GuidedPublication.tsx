import { Link } from "@tanstack/react-router";
import { AiMark } from "../../components/AiMark";
import { ErrorNote } from "../../components/ui";
import { type GuidedEditorState } from "./useGuidedEditor";

export function GuidedPublication({ state }: { state: GuidedEditorState["publication"] }) {
  const {
    d,
    close,
    t,
    internal,
    portal,
    entries,
    choices,
    choose,
    entry,
    review,
    showReview,
    status,
    save,
    busy,
    stale,
    official,
  } = state;
  if (official)
    return (
      <>
        <h2>{t(d.portal ? "ideaGuide.label.portal" : "ideaGuide.sent")}</h2>
        <p>{t(d.portal ? "ideaGuide.portalNext" : "ideaGuide.finished")}</p>
        {d.portal && d.entry && d.portal !== "-" && (
          <Link
            className="btn btn-primary self-start"
            to="/portal/new"
            search={{ kind: d.entry, draft: d.portal }}
            onClick={close}
          >
            {t("ideaGuide.portalLink")} →
          </Link>
        )}
        {d.published && d.published !== "-" && (
          <Link
            className="btn btn-primary self-start"
            to={internal ? "/e/$key" : "/portal/requests/$key"}
            params={{ key: d.published }}
            onClick={close}
          >
            {t("ideaGuide.openRequest", { key: d.published })} →
          </Link>
        )}
      </>
    );
  if (!review) return null;
  return (
    <>
      <h2>{t(portal ? "ideaGuide.portalReview" : "ideaGuide.publish")}</h2>
      <p>{t(portal ? "ideaGuide.portalHelp" : "ideaGuide.publishHelp")}</p>
      {portal && (
        <>
          <ErrorNote error={entries.error} />
          {choices.length > 1 && (
            <fieldset className="flex min-w-0 flex-col gap-1">
              <legend>{t("ideaGuide.portalChoose")}</legend>
              {choices.map((x) => (
                <label key={x.key} className="flex min-h-11 items-center gap-2">
                  <input
                    type="radio"
                    name="guide-portal"
                    disabled={busy}
                    checked={entry === x.key}
                    onChange={() => choose(x.key)}
                  />
                  {x.label}
                </label>
              ))}
            </fieldset>
          )}
          {entries.isSuccess && !choices.length && <p role="alert">{t("ideaGuide.portalClosed")}</p>}
        </>
      )}
      {!portal && status.data?.submit_analysis && (
        <p className="text-[13px] text-muted">
          <AiMark /> {t("ideaGuide.warnWork")}
        </p>
      )}
      <input
        className="field"
        aria-label={t("ideaGuide.label.title")}
        value={review.title}
        maxLength={180}
        onChange={(e) => showReview({ ...review, title: e.target.value })}
      />
      <textarea
        className="field min-h-56"
        maxLength={18000}
        aria-label={t("ideaGuide.preview")}
        value={review.text}
        onChange={(e) => showReview({ ...review, text: e.target.value })}
      />
      <div className="gd-row">
        <button
          type="button"
          className="btn btn-primary"
          disabled={busy || stale || (portal && !entry) || !review.title.trim() || !review.text.trim()}
          onClick={() =>
            save.mutate({
              field: "publish",
              entry: portal ? entry : undefined,
              title: review.title,
              text: review.text,
            })
          }
        >
          {t(portal ? "ideaGuide.portalTransfer" : "ideaGuide.confirm")}
        </button>
        <button type="button" className="btn" disabled={busy} onClick={() => showReview(undefined)}>
          {t("ideaGuide.cancel")}
        </button>
      </div>
    </>
  );
}
