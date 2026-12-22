import { DiscoveryText } from "./DiscoveryText";
import { useDoc } from "./documentText";
import { useD, type Proposal } from "./model";
import { Plan } from "./RequestWork";

/** Il testo di una bozza, così come lo leggerà chi valuta la richiesta. */
export function RequestText({ c }: { c: Proposal }) {
  const t = useD();
  const tr = useDoc();
  return (
    <div className="ds-stack">
      <DiscoveryText text={c.body} />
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
