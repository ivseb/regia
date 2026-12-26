import { useState } from "react";
import type { Lookup } from "../../api/discoveryAssistantApi";
import { useA } from "./assistant";
import type { Desk } from "./model";
import { canFollow, useR } from "./reach";
import { ReachForm } from "./ReachForm";
import { ReachLinks } from "./ReachLinks";
import { ReachMap } from "./ReachMap";
import { withVerdict } from "./reachPath";

/** Dove tocca un lavoro: la risposta in breve, le applicazioni sulla strada, i collegamenti che mancano. */
export function ReachPage({ d, lookup }: { d: Desk; lookup: Lookup }) {
  const t = useR();
  const tr = useA();
  const [again, redo] = useState(false);
  const { apps, links, decide, hidden, more, skipped } = lookup.result.reach!;
  const n = (verdict: "change" | "ask" | "unread") => withVerdict(apps, verdict).length;
  return (
    <div className="ds-stack dn-page" data-testid="discovery-reach">
      {lookup.result.answer && <p className="dn-brief">{lookup.result.answer}</p>}
      <p>
        {t("count", { count: apps.length, change: n("change"), ask: n("ask"), unread: n("unread") })}{" "}
        {!!hidden && t("hidden", { count: hidden })} {more && t("more")}{" "}
        {links.some((x) => x.target && !x.added) && <strong>{t("incomplete")}</strong>}
      </p>
      <section className="ds-stack">
        <h2>{t("map")}</h2>
        <ReachMap apps={apps} />
      </section>
      <ReachLinks d={d} lookup={lookup} />
      {!!skipped && <p>{t("skipped", { count: skipped })}</p>}
      {!!decide.length && (
        <section className="ds-stack">
          <h2>{t("decide")}</h2>
          <ul>
            {decide.map((x) => (
              <li key={x}>{x}</li>
            ))}
          </ul>
        </section>
      )}
      {canFollow(d) &&
        (again ? (
          <ReachForm
            d={d}
            question={lookup.question}
            starts={lookup.start}
            names={Object.fromEntries(apps.map((a) => [a.id, a.name]))}
            close={(sent) => (sent ? d.go("home") : redo(false))}
          />
        ) : (
          <button type="button" className="btn ds-fit" onClick={() => redo(true)}>
            {t("again")}
          </button>
        ))}
      <details>
        <summary>{t("versions")}</summary>
        <ul>
          {lookup.targets.map((x) => (
            <li key={x.name}>
              {tr(x.partial ? "code.targetPartial" : "code.target", { name: x.name, commit: x.commit.slice(0, 8) })}
            </li>
          ))}
        </ul>
      </details>
    </div>
  );
}
