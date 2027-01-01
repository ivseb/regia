import { ErrorNote } from "../../components/ui";
import { formRows } from "./guidedModel";
import { type GuidedEditorState } from "./useGuidedEditor";

export function GuidedPreview({ state }: { state: GuidedEditorState["preview"] }) {
  const {
    d,
    t,
    copy,
    setCopy,
    failed,
    copyFailed,
    unsaved,
    busy,
    select,
    title,
    official,
    talking,
    lines,
    lit,
    chosen,
    finalText,
    textOut,
    typed,
    download,
  } = state;
  return (
    <aside id="guided-preview" className="gd-read" data-testid="guide-preview">
      <div className="gd-row">
        <span className="gd-tag">{t(talking ? "ideaGuide.talk.sheet" : "ideaGuide.preview")}</span>
        <span className="text-[12px] text-muted">
          {d.people.length === 1 ? t("ideaGuide.mine") : t("ideaGuide.shared", { n: d.people.length })}
        </span>
      </div>
      {!official && (!talking || !!d.turns.length) && (
        <p className="text-[13px] text-muted">{t("ideaGuide.titleHelp")}</p>
      )}
      <article className="gd-document">
        <button type="button" className="gd-heading" disabled={busy || official} onClick={() => select("title")}>
          {typed("title") || title || t("ideaGuide.untitled")}
        </button>
        {finalText ? (
          <p className="whitespace-pre-wrap">{finalText}</p>
        ) : (
          lines.map((k) => (
            <button
              type="button"
              className="gd-paragraph"
              data-active={k === lit}
              data-empty={!typed(k)}
              key={k}
              disabled={busy || official}
              aria-label={t("ideaGuide.edit", { section: t(`ideaGuide.label.${k}`) })}
              onClick={() => select(k)}
            >
              <b>{t(`ideaGuide.label.${k}`)}</b>
              <span className={typed(k) ? "whitespace-pre-wrap" : "text-muted italic"}>
                {typed(k) || t(talking ? "ideaGuide.talk.soon" : "ideaGuide.note")}
              </span>
            </button>
          ))
        )}
        {!finalText &&
          formRows(d, chosen).map((row) => (
            <div className="gd-paragraph" key={row.key}>
              <b>{row.label}</b>
              <span>{row.value}</span>
            </div>
          ))}
      </article>
      {!finalText && formRows(d, chosen).length > 0 && (
        <p className="text-[13px] text-muted">{t("ideaGuide.talk.form")}</p>
      )}
      {d.answers.summary && !official && !talking && (
        <p className="text-[13px] text-muted">
          {t("ideaGuide.limits")} {t("ideaGuide.watch")}
        </p>
      )}
      <div className="gd-row">
        <button
          type="button"
          className="btn"
          disabled={unsaved}
          onClick={async () => {
            try {
              await navigator.clipboard.writeText(textOut);
              setCopy(true);
              copyFailed(false);
            } catch {
              copyFailed(true);
            }
          }}
        >
          {t(copy ? "ideaGuide.copied" : "ideaGuide.copy")}
        </button>
        {(["docx", "pdf"] as const).map((kind) => (
          <button
            type="button"
            className="btn"
            key={kind}
            data-testid={"guide-" + kind}
            disabled={download.isPending || unsaved}
            onClick={() => download.mutate(kind)}
          >
            {t(kind === "pdf" ? "knowledge.file.pdf" : "knowledge.file.docx")}
          </button>
        ))}
      </div>
      {failed && <p role="status">{t("ideaGuide.failedCopy")}</p>}
      <ErrorNote error={download.error} />
      {d.advice.matches?.length ? (
        <details className="gd-box" data-testid="guide-impact">
          <summary>{t("ideaGuide.tech")}</summary>
          <p>{t("ideaGuide.reason")}</p>
          {d.advice.matches.map((m) => (
            <div key={m.key} className="my-2 border-t border-hair pt-2">
              <b>
                {m.app} · {m.code}
              </b>
              <br />
              {m.capability && m.capability + " · "}
              {m.via ? t("ideaGuide.via", { code: m.via }) : t(m.recorded ? "ideaGuide.known" : "ideaGuide.candidate")}
            </div>
          ))}
          <strong>{t("ideaGuide.workflow")}</strong>
          <p>
            {t(
              d.advice.scenario === "transfer"
                ? "ideaGuide.align"
                : d.advice.scenario === "continuity"
                  ? "ideaGuide.confirmScope"
                  : d.advice.multi
                    ? "ideaGuide.involve"
                    : "ideaGuide.single",
            )}
          </p>
          <strong>{t("ideaGuide.estimate")}</strong>
          {d.advice.size ? (
            <>
              <p className="font-bold">
                {t("ideaGuide.rate", { range: { small: "5–20", medium: "20–60", large: "60–150" }[d.advice.size] })}
              </p>
              <p>{t("ideaGuide.basis", { n: d.advice.matches.length })}</p>
            </>
          ) : (
            <p>{t("ideaGuide.hold")}</p>
          )}
        </details>
      ) : null}
    </aside>
  );
}
