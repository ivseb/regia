import { DiscoveryText } from "./DiscoveryText";
import { SourceLabel } from "./CompanyEvidence";
import type { Answer } from "./analysis";
import { useD, type Kind, type Page } from "./model";

export type Turn = { text: string; answer: Answer; destination: Page };
export type DraftKind = Extract<Kind, "vision" | "analysis" | "candidate" | "question">;
const drafts = { vision: "vision", analysis: "analysis", candidates: "candidate", questions: "question" } as const;

type HistoryProps = {
  turns: Turn[];
  canEdit: boolean;
  canPrepare: boolean;
  fill: (value: string) => void;
  navigate: (page: Page) => void;
  save: (message: string) => void;
  ask: (kind: DraftKind) => Promise<void>;
};

export function GuideHistory({ turns, canEdit, canPrepare, fill, navigate, save, ask }: HistoryProps) {
  const t = useD();
  return (
    <>
      {turns.map(({ text: message, answer: a, destination: p }, i) => {
        const kind = p in drafts ? drafts[p as keyof typeof drafts] : undefined;
        return (
          <div key={i} className="ds-stack ds-inset">
            <strong>{message}</strong>
            <DiscoveryText text={a.result.summary} />
            {!!a.result.gaps?.length && <DiscoveryText text={a.result.gaps.join("\n\n")} />}
            {a.result.impacts && <DiscoveryText text={a.result.impacts} />}
            {!!a.result.requirements?.length && (
              <details>
                <summary>{t("analysis")}</summary>
                <ul>
                  {a.result.requirements.map((r, j) => (
                    <li key={j}>
                      <DiscoveryText text={r} />
                    </li>
                  ))}
                </ul>
                {a.result.criteria && <DiscoveryText text={a.result.criteria} />}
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
              {canEdit && (
                <button
                  className="ds-link"
                  onClick={() => {
                    save(message);
                  }}
                >
                  {t("asNote")}
                </button>
              )}
            </div>
            {kind && canEdit && i === turns.length - 1 && (
              <div>
                <small>{t("groupExplain")}</small>
                <button className="btn ds-fit" disabled={!canPrepare} onClick={() => void ask(kind)}>
                  {t("prepareGroup")} · {t(kind)}
                </button>
              </div>
            )}
          </div>
        );
      })}
    </>
  );
}
