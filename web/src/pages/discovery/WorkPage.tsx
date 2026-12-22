import { useState } from "react";
import { Assistant } from "./Assistant";
import { Initiatives } from "./Initiatives";
import { key as keyOf, useD, workPages, type Desk, type Page } from "./model";
import { Editor, RecordCard, type Draft } from "./Records";

const modes = { vision: "vision", questions: "interview", analysis: "analysis", candidates: "candidate" } as const;
const hints = { vision: "visionHint", questions: "questionHint", analysis: "analysisHint" } as const;
type WorkKey = keyof typeof modes;

/** Vision, approfondimenti, analisi e iniziative, con l'analisi dell'AI a fianco. */
export function WorkPage({
  d,
  page,
  draft,
  edit,
  close,
}: {
  d: Desk;
  page: Page;
  draft?: { value: Draft; base: number };
  edit: (x: Draft) => void;
  close: () => void;
}) {
  const t = useD();
  const v = d.view;
  const h = v.space;
  const current = page as WorkKey;
  const [answerHost, host] = useState<HTMLDivElement | null>(null);
  const stale = !!draft && draft.base !== h.rev;
  const side = !draft && !h.archived;
  const records = v.records.filter((n) =>
    current === "questions" ? n.kind === "question" || n.kind === "decision" : n.kind === current,
  );
  const nextKind = current === "questions" ? "question" : current === "vision" ? "vision" : "analysis";
  return (
    <>
      <nav className="ds-flex" aria-label={t("candidates")}>
        {workPages.map((k) => (
          <button
            type="button"
            key={k}
            className={k === page ? "btn btn-primary" : "btn"}
            aria-pressed={k === page}
            onClick={() => d.go(k)}
          >
            {t(k)}
          </button>
        ))}
      </nav>
      {stale && <strong role="alert">{t("dirty")}</strong>}
      <div className={side ? "ds-layout" : "ds-stack"}>
        <div className="ds-stack">
          {side && <div ref={host} className="ds-ai-result" />}
          {draft ? (
            <Editor d={{ ...d, busy: d.busy || stale }} draft={draft.value} close={close} />
          ) : current === "candidates" ? (
            <Initiatives d={d} edit={edit} key={h.rev} />
          ) : (
            <>
              <div className="ds-line">
                <h2>{t(current)}</h2>
                <div className="ds-flex">
                  {d.edit && (current !== "vision" || !records.length) && (
                    <button type="button" className="btn" onClick={() => edit({ kind: nextKind })}>
                      + {t(nextKind)}
                    </button>
                  )}
                  {d.edit && current === "questions" && (
                    <button type="button" className="btn" onClick={() => edit({ kind: "decision" })}>
                      + {t("decision")}
                    </button>
                  )}
                </div>
              </div>
              <p>{t(hints[current])}</p>
              {records.map((n) => (
                <RecordCard key={n.id} item={n} d={d} edit={edit} />
              ))}
            </>
          )}
        </div>
        {side && (
          <Assistant
            key={[
              page,
              h.rev,
              h.access,
              v.sources.map(keyOf).join(","),
              v.ai,
              v.knowledge,
              v.architecture,
              v.repositories?.join(","),
            ].join(":")}
            d={d}
            edit={edit}
            mode={modes[current]}
            host={answerHost}
          />
        )}
      </div>
    </>
  );
}
