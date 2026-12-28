import { fmtTime } from "../../i18n/format";
import type { Desk } from "./model";
import { useA } from "./assistant";
import { Begin } from "./Begin";
import { useN } from "./notebook";
import { hasPicture } from "./picture";
import { PicturePanel } from "./PicturePanel";
import { QuickAsk } from "./QuickAsk";
import { ReachHome } from "./ReachHome";
import { useSourceTitle } from "./SourceLine";
import { todayItems, type TodayItem } from "./today";
import { Work } from "./Work";

function Today({ d }: { d: Desk }) {
  const t = useN();
  const tr = useA();
  const title = useSourceTitle(d);
  // Chi legge soltanto non ha niente da confermare; con il quadro le proposte di ogni testo restano nel materiale.
  const items = todayItems(d.edit && !hasPicture(d) ? d.view : { ...d.view, readings: [] }, d.now);
  if (!items.length) return null;
  const say = (x: TodayItem): [string, string, () => void] => {
    if (x.kind === "waiting")
      return [
        t("today.waiting", { title: x.lead.title, count: x.days }),
        t("today.waitingHint"),
        () => d.go("home", x.lead.topic_id),
      ];
    if (x.kind === "findings")
      return [
        tr("today.findings", { title: title(d.view.sources.find((s) => s.id === x.id)!) }),
        tr("pending", { count: x.pending }),
        () => d.go("sources", x.id),
      ];
    if (x.kind === "undecided")
      return [t("today.undecided", { title: x.topic.title }), t("today.undecidedHint"), () => d.go("document", x.id)];
    const people = x.meeting.people || x.meeting.title;
    const open = () => d.go("sources", x.id);
    if (x.kind === "notes") return [t("today.notes", { people }), t("today.notesHint"), open];
    return [
      t(x.when === "today" ? "today.meeting.today" : "today.meeting.tomorrow", {
        people,
        time: fmtTime(x.meeting.heldAt),
      }),
      t("today.questions", { count: x.meeting.questions }),
      open,
    ];
  };
  return (
    <section className="ds-stack" data-testid="discovery-today">
      <h2>{t("today")}</h2>
      <div>
        {items.map((x) => {
          const [text, hint, open] = say(x);
          return (
            <div className="dn-do" key={x.kind + x.id}>
              <div>
                <strong>{text}</strong>
                <small>{hint}</small>
              </div>
              <button type="button" className="btn" aria-label={t("open") + ": " + text} onClick={open}>
                {t("open")}
              </button>
            </div>
          );
        })}
      </div>
    </section>
  );
}

/** La pagina da cui si parte: che cosa fare oggi e il quadro. Finché il quadro non c'è, il lavoro scritto a mano sta qui. */
export function NowPage({ d, noteKey }: { d: Desk; noteKey: number }) {
  const empty = !d.view.topics.length && !d.view.sources.length && d.edit;
  if (!hasPicture(d))
    return (
      <div className="ds-stack dn-page">
        {empty && !d.adding && <Begin d={d} />}
        <PicturePanel d={d} />
        {/* Chi può farsi scrivere il quadro parte da lì: le stesse domande, due volte, confondono. */}
        {!d.edit && <QuickAsk d={d} />}
        <Today d={d} />
        <Work d={d} noteKey={noteKey} />
        <ReachHome d={d} />
      </div>
    );
  return (
    <div className="ds-stack dn-page dn-wide">
      <Today d={d} />
      <PicturePanel d={d} />
      <ReachHome d={d} />
    </div>
  );
}
