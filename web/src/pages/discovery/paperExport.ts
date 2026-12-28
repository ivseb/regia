import type { DocumentView } from "../../api/discoveryDocumentApi";
import type { Desk } from "./model";
import { splitParts } from "./paperGrid";
import { type usePaper } from "./requestDocument";

/** Il documento da scaricare: le parti si copiano da come si leggono nella pagina, così Word dice le stesse cose. */
export function paperArticle(
  d: Desk,
  view: DocumentView,
  t: ReturnType<typeof usePaper>,
  title: (key: string) => string,
) {
  const root = document.createElement("article");
  const add = (tag: string, text: string, to: HTMLElement = root) => {
    const el = document.createElement(tag);
    el.textContent = text;
    to.append(el);
    return el;
  };
  add("h1", d.view.space.title);
  let number = 0;
  const part = (key: string) => {
    const shown = document.querySelector(`[data-paper="${CSS.escape(key)}"]`);
    if (!shown) return;
    add("h2", `${++number}. ${title(key)}`);
    root.append(shown.cloneNode(true));
  };
  const { first, rest } = splitParts(view.document.parts);
  first.forEach((p) => part(p.key));
  if (view.document.apps.length) {
    add("h2", `${++number}. ${t("part.apps")}`);
    for (const a of view.document.apps) {
      add("h3", `${a.name} (${t(`effect.${a.effect}`)})`);
      for (const text of [a.note, a.said, a.differs]) if (text) add("p", text);
    }
  }
  rest.forEach((p) => part(p.key));
  return root;
}
