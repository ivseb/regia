import { AiMark } from "../../components/AiMark";
import type { Desk } from "./model";
import { repliesElsewhere } from "./talk";
import { useTalkText } from "./useTalkText";

/** Le risposte date alle altre voci: a quali l'AI sta lavorando e quali aspettano una persona. */
export function ReplyNotes({ d, front, open }: { d: Desk; front: string[]; open: (item: string) => void }) {
  const t = useTalkText();
  const list = repliesElsewhere(d.view.replies, d.view.picture.items, front);
  if (!d.edit || !list.length) return null;
  return (
    <div role="status" data-testid="reply-notes">
      <ul className="dn-found ds-stack dn-tight">
        {list.map(({ item, state }) => (
          <li key={item.id} className="ds-flex">
            <span>
              <AiMark busy={state === "running"} /> {t(`note.${state}`)} <b>{item.text}</b>
            </span>
            <button
              type="button"
              className="ds-link"
              aria-label={t("note.open") + ": " + item.text}
              onClick={() => open(item.id)}
            >
              {t("note.open")}
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}
