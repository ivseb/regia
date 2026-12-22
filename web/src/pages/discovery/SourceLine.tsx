import { fmtDate } from "../../i18n/format";
import type { Desk, Source } from "./model";
import { materialOf, useN } from "./notebook";
import { noteRest } from "./today";

/** Il nome con cui si riconosce una fonte: un incontro si chiama con le persone incontrate. */
export function useSourceTitle(d: Desk) {
  const t = useN();
  return (s: Source) => {
    const people = materialOf(d, s.id).people;
    return s.kind === "interview" && people ? t("meeting.title", { people }) : s.title;
  };
}
export const sourceDate = (d: Desk, s: Source) => materialOf(d, s.id).held_at ?? s.at;

export function SourceLine({ d, source, passage }: { d: Desk; source: Source; passage?: string }) {
  const t = useN();
  const title = useSourceTitle(d);
  const text = passage || noteRest(source.excerpt ?? "", source.title);
  return (
    <button type="button" className="ds-trigger dn-row" onClick={() => d.go("sources", source.id)}>
      <span>
        <strong>{title(source)}</strong>
        {text && <small className="dn-clip">{text}</small>}
      </span>
      <small>
        {[t(`kind.${source.kind}`), fmtDate(sourceDate(d, source)), source.private && t("private")]
          .filter(Boolean)
          .join(" · ")}
      </small>
    </button>
  );
}
