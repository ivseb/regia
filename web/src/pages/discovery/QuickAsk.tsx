import { AiMark } from "../../components/AiMark";
import { useA } from "./assistant";
import type { Desk } from "./model";

/** Le domande che servono quasi sempre, pronte da fare a tutto il materiale. */
export const quickQuestions = ["sum", "clash", "forget", "boss"] as const;

export function QuickAsk({ d }: { d: Desk }) {
  const t = useA();
  const { ask } = d;
  if (!ask || !d.view.sources.some((s) => s.excerpt?.trim())) return null;
  return (
    <section className="ds-stack dn-tight" data-testid="discovery-quick">
      <h2>{t("quick")}</h2>
      <p>{t("quick.hint")}</p>
      <div className="ds-flex">
        {quickQuestions.map((k) => (
          <button key={k} type="button" className="btn" onClick={() => ask(t(`chat.example.${k}`))}>
            <AiMark /> {t(`chat.example.${k}`)}
          </button>
        ))}
      </div>
    </section>
  );
}
