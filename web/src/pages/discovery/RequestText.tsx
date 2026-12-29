import { PageMarkdown } from "../../components/kbMarkdown";
import { DiscoveryText } from "./DiscoveryText";
import { useDoc } from "./documentText";
import { useD, type Proposal } from "./model";
import { usePaper } from "./requestDocument";
import { Plan } from "./RequestWork";

/** Un testo che arriva dal documento; se c'era già qualcosa, si distingue da ciò che si aggiunge. */
function PaperText({ text, base }: { text: string; base?: string }) {
  const t = usePaper();
  const before = base?.trim();
  if (!before) return <PageMarkdown text={text} />;
  const added = text.trim().slice(before.length).trim();
  return (
    <>
      <div className="ds-inset ds-stack" data-testid="request-base">
        <strong>{t("request.base")}</strong>
        <PageMarkdown text={before} />
      </div>
      {added && (
        <>
          <strong>{t("request.added")}</strong>
          <PageMarkdown text={added} />
        </>
      )}
    </>
  );
}

/** Le cose da decidere, con chi risponde: sulla richiesta restano aperte. */
function Questions({ c }: { c: Proposal }) {
  const t = usePaper();
  if (!c.questions?.length) return null;
  return (
    <section className="ds-stack dn-tight" data-testid="request-questions">
      <h3>{t("request.questions", { count: c.questions.length })}</h3>
      <small>{t("request.questionsHint")}</small>
      <ul>
        {c.questions.map((q) => (
          <li key={q.question}>
            {q.question}
            {q.who && <small> · {t("request.who", { who: q.who })}</small>}
          </li>
        ))}
      </ul>
    </section>
  );
}

/** Il testo di una bozza, così come lo leggerà chi valuta la richiesta. */
export function RequestText({ c }: { c: Proposal }) {
  const t = useD();
  const tr = useDoc();
  const paper = usePaper();
  return (
    <div className="ds-stack">
      {c.document ? (
        <div className="ds-stack dn-prose">
          {c.body.trim() && (
            <section className="ds-stack dn-tight">
              <h3>{paper("request.need")}</h3>
              <PaperText text={c.body} base={c.base} />
            </section>
          )}
          {c.fields?.map((f) => (
            <section key={f.key} className="ds-stack dn-tight">
              <h3>{f.name}</h3>
              <PaperText text={f.text} base={f.base} />
            </section>
          ))}
          <Questions c={c} />
        </div>
      ) : (
        <DiscoveryText text={c.body} />
      )}
      {!!c.requirements?.length && (
        <div>
          <strong>{tr("needs")}</strong>
          <ul>
            {c.requirements.map((r, i) => (
              <li key={i}>
                <DiscoveryText text={r} />
              </li>
            ))}
          </ul>
        </div>
      )}
      {(["criteria", "impacts", "estimate"] as const).map(
        (k) =>
          c[k] && (
            <div className="ds-read" key={k}>
              <strong>{t(k)}</strong>
              <DiscoveryText text={c[k]} />
            </div>
          ),
      )}
      <Plan tasks={c.tasks ?? []} />
    </div>
  );
}
