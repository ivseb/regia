import { useState } from "react";
import { AiMark } from "../../components/AiMark";
import { useT } from "../../i18n/react";
import { LookupLine } from "./Lookups";
import type { Desk } from "./model";
import { canFollow, useR } from "./reach";
import { ReachForm } from "./ReachForm";

/** «Dove tocca questo lavoro»: le ricerche già fatte e una nuova. Senza materiale non si sa ancora che cosa cambia. */
export function ReachHome({ d }: { d: Desk }) {
  const t = useR();
  const title = useT()("discovery.reach");
  const [asking, ask] = useState(false);
  const list = d.view.lookups.filter((l) => l.kind === "reach");
  const can = canFollow(d) && d.view.sources.length > 0;
  if (!list.length && !can) return null;
  return (
    <section className="ds-stack" data-testid="discovery-reach-home">
      <h2>{title}</h2>
      {!list.length && <p>{t("hint")}</p>}
      {!!list.length && (
        <div>
          {list.map((l) => (
            <LookupLine key={l.id} d={d} lookup={l} />
          ))}
        </div>
      )}
      {asking ? (
        <ReachForm d={d} question={d.view.space.goal} close={() => ask(false)} />
      ) : (
        can && (
          <button type="button" className="btn ds-fit" onClick={() => ask(true)}>
            <AiMark /> {t("start")}
          </button>
        )
      )}
    </section>
  );
}
