import { PageMarkdown } from "../../components/kbMarkdown";
import { DiscoveryText } from "./DiscoveryText";
import { useDoc } from "./documentText";
import { useD, type Proposal } from "./model";
import { usePaper } from "./requestDocument";
import { Plan } from "./RequestWork";

/** Una bozza che viene dal documento; se la richiesta c'era già, il suo testo si distingue da ciò che si aggiunge. */
function PaperText({ c }: { c: Proposal }) {
  const t = usePaper();
  const base = c.base?.trim();
  if (!base) return <PageMarkdown text={c.body} />;
  const added = c.body.trim().slice(base.length).trim();
  return (
    <>
      <div className="ds-inset ds-stack" data-testid="request-base">
        <strong>{t("request.base")}</strong>
        <PageMarkdown text={base} />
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

/** Il testo di una bozza, così come lo leggerà chi valuta la richiesta. */
export function RequestText({ c }: { c: Proposal }) {
  const t = useD();
  const tr = useDoc();
  return (
    <div className="ds-stack">
      {c.document ? (
        <div className="ds-stack dn-prose">
          <PaperText c={c} />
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
