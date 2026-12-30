import { useState } from "react";
import type { Lead } from "../../api/discoveryNotebookApi";
import { DecisionBox } from "./DecisionBox";
import { DecisionForm } from "./DecisionForm";
import { useDoc } from "./documentText";
import { Known } from "./Known";
import type { Desk } from "./model";
import { useN } from "./notebook";
import { NeedForm, NeedList, type Picking } from "./NeedList";
import { isOpenLead, type Row } from "./today";

/** Le ipotesi confermate si leggono come il resto; quelle aperte dicono sempre che sono ipotesi. */
export const ideasOf = (leads: Lead[], topic: string) =>
  leads.filter((l) => l.topic_id === topic && l.kind === "idea" && l.state !== "dead");

/** Una parte del documento: ciò che si è capito, le ipotesi, le scelte e che cosa serve. */
export function DocumentTopic({ d, row, pick }: { d: Desk; row: Row; pick?: Picking }) {
  const t = useDoc();
  const tr = useN();
  const [adding, add] = useState<"" | "need" | "decision">("");
  const close = () => add("");
  const { topic, needs, first } = row;
  const leads = d.view.leads.filter((l) => l.topic_id === topic.id && isOpenLead(l)).length;
  const open = leads ? tr("topics.leads", { count: leads }) : t("open.material");
  const decisions = d.view.decisions.filter((x) => x.topic_id === topic.id);
  const ideas = ideasOf(d.view.leads, topic.id);
  return (
    <section className="ds-stack dn-part" id={"part-" + topic.id} data-testid="discovery-part">
      <div className="ds-line">
        <h2>{topic.title}</h2>
        <button
          type="button"
          className="ds-link"
          aria-label={open + ": " + topic.title}
          onClick={() => d.go("home", topic.id)}
        >
          {open}
        </button>
      </div>
      <Known
        d={d}
        topic={topic}
        empty={d.edit && !ideas.length && !decisions.length && !needs.length ? t("empty") : ""}
      />
      {ideas.map((l) => (
        <p key={l.id} className="dn-text dn-idea">
          {l.title} {l.state !== "done" && <span className="ds-pill ds-warn">{t("idea")}</span>}
        </p>
      ))}
      {decisions.map((x) => (
        <DecisionBox key={x.id} d={d} decision={x} />
      ))}
      <NeedList d={d} topic={topic.id} needs={needs} first={first} pick={pick} />
      {adding === "need" && <NeedForm d={d} topic={topic.id} close={close} />}
      {adding === "decision" && <DecisionForm d={d} topic={topic.id} close={close} />}
      {d.edit && !pick && !adding && (
        <div className="ds-flex">
          <button type="button" className="ds-link" onClick={() => add("need")}>
            {t("need.add")}
          </button>
          <button type="button" className="ds-link" onClick={() => add("decision")}>
            {t("decision.add")}
          </button>
        </div>
      )}
    </section>
  );
}
