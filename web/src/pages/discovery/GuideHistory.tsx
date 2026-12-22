import { DiscoveryText } from "./DiscoveryText";
import { SourceLabel } from "./CompanyEvidence";
import type { Answer } from "./analysis";
import { useD } from "./model";

export type Turn = { text: string; answer: Answer };

type HistoryProps = {
  turns: Turn[];
  canEdit: boolean;
  fill: (value: string) => void;
  save: (message: string) => void;
};

export function GuideHistory({ turns, canEdit, fill, save }: HistoryProps) {
  const t = useD();
  return (
    <>
      {turns.map(({ text: message, answer: a }, i) => {
        return (
          <div key={i} className="ds-stack ds-inset">
            <strong>{message}</strong>
            <DiscoveryText text={a.result.summary} />
            {!!a.result.gaps?.length && <DiscoveryText text={a.result.gaps.join("\n\n")} />}
            {a.result.impacts && <DiscoveryText text={a.result.impacts} />}
            {!!a.result.requirements?.length && (
              <details>
                <summary>{t("answerMore")}</summary>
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
            {canEdit && (
              <button type="button" className="ds-link ds-fit" onClick={() => save(message)}>
                {t("asNote")}
              </button>
            )}
          </div>
        );
      })}
    </>
  );
}
