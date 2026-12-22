import type { useCiteName } from "./Cites";
import { citedSources } from "./Cites";
import type { useDoc } from "./documentText";
import { ideasOf } from "./DocumentTopic";
import type { Desk } from "./model";
import type { Row } from "./today";

/**
 * Il documento da scaricare: gli stessi testi della pagina, senza comandi. Le fonti si citano per area e data,
 * come a schermo, perché il file esce dal gruppo.
 */
export function documentArticle(
  d: Desk,
  rows: Row[],
  t: ReturnType<typeof useDoc>,
  cite: ReturnType<typeof useCiteName>,
) {
  const root = document.createElement("article");
  const add = (tag: string, text: string, to: HTMLElement = root) => {
    const el = document.createElement(tag);
    el.textContent = text;
    to.append(el);
    return el;
  };
  const text = (value: string) => value.split("\n").forEach((line) => line.trim() && add("p", line));
  const sources = (refs: string[]) => {
    const names = citedSources(d, refs).map(cite);
    return names.length ? t("from") + " " + names.join("; ") : "";
  };
  const note = (value: string) => value && add("em", value, add("p", ""));
  add("h1", d.view.space.title);
  text(d.view.space.goal);
  for (const { topic, needs, first } of rows) {
    add("h2", topic.title);
    text(topic.known || t("empty"));
    note(sources(topic.cites));
    for (const idea of ideasOf(d.view.leads, topic.id))
      if (idea.state === "done") text(idea.title);
      else note(t("idea") + ": " + idea.title);
    for (const x of d.view.decisions.filter((v) => v.topic_id === topic.id)) {
      const open = x.chosen === null;
      add("h3", open ? t("decision.open", { question: x.question }) : x.question);
      if (!open) text(t("decision.done") + " " + x.options[x.chosen!].text);
      else {
        const list = add("ul", "");
        for (const o of x.options)
          add(
            "li",
            [o.text, o.who && t("decision.asked", { who: o.who }), sources(o.cites)].filter(Boolean).join(". "),
            list,
          );
      }
    }
    if (needs.length) {
      add("h3", t("needs"));
      needs.forEach((x, i) => text(`${first + i}. ${x.text}` + (x.note ? ` (${x.note})` : "")));
    }
  }
  return root;
}
