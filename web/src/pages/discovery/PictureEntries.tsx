import { useP } from "./picture";
import type { Entry, PictureGroup } from "./pictureItems";
import { useTalkText } from "./useTalkText";

/** Che cosa dire sotto il titolo di una riga: quante cose contiene o com'è finita. */
function useNote() {
  const t = useP();
  const tt = useTalkText();
  return (group: PictureGroup, x: Entry) => {
    const [first] = x.items;
    if (group === "known") return t("facts", { count: x.items.length });
    if (first.newer && group === "confirm") return t("newerShort");
    if (!x.done) return group === "ask" ? t("questions", { count: x.items.length }) : "";
    if (first.mark === "asked") return group === "ask" ? t("waiting") : t("askedShort", { who: first.who ?? "" });
    if (group === "decide") return t("decidedShort");
    if (group === "ask") return first.mark === "done" ? tt("answeredShort") : t("hide");
    return t(first.mark === "dropped" ? "drop" : first.mark === "done" ? "used" : "keep");
  };
}

/** L'elenco del gruppo scelto: ciò che aspetta in cima, ciò che è già fatto chiuso in fondo. */
export function PictureEntries({
  group,
  entries,
  current,
  pick,
}: {
  group: PictureGroup;
  entries: Entry[];
  current?: string;
  pick: (id: string) => void;
}) {
  const t = useP();
  const note = useNote();
  const row = (x: Entry) => {
    const about = note(group, x);
    return (
      <li key={x.id}>
        <button type="button" className="dn-entry" aria-pressed={x.id === current} onClick={() => pick(x.id)}>
          <span className="dn-clip">{x.title || t(group === "known" ? "otherArea" : "nobody")}</span>
          <small>
            {x.fresh && <b>{t("new")}</b>}
            {x.fresh && about && " · "}
            {about}
          </small>
        </button>
      </li>
    );
  };
  const open = entries.filter((x) => !x.done);
  const done = entries.filter((x) => x.done);
  return (
    <div className="dn-entries">
      {!!open.length && <ul>{open.map(row)}</ul>}
      {!!done.length && (
        <details>
          <summary>{t("done", { count: done.length })}</summary>
          <ul>{done.map(row)}</ul>
        </details>
      )}
    </div>
  );
}
