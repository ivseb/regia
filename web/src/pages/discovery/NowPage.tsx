import { useState } from "react";
import { fmtRelative, fmtTime } from "../../i18n/format";
import type { Topic } from "../../api/discoveryNotebookApi";
import type { Desk } from "./model";
import { useA } from "./assistant";
import { Begin } from "./Begin";
import { LeadForm } from "./LeadForm";
import { NoteForm } from "./NoteForm";
import { topicChange, useN, useSaveEntry } from "./notebook";
import { useP } from "./picture";
import { hasPicture, PicturePanel } from "./PicturePanel";
import { QuickAsk } from "./QuickAsk";
import { ReachHome } from "./ReachHome";
import { SaveError } from "./SaveError";
import { useSourceTitle } from "./SourceLine";
import { byState, isOpenLead, todayItems, type TodayItem } from "./today";
import { TopicSort } from "./TopicSort";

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

function TopicForm({ d }: { d: Desk }) {
  const t = useN();
  const save = useSaveEntry(d);
  const [title, setTitle] = useState("");
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate(topicChange({ title: title.trim() }), { onSuccess: () => setTitle("") });
      }}
    >
      <div className="dn-line">
        <input
          className="field"
          aria-label={t("topics.new")}
          placeholder={t("topics.placeholder")}
          maxLength={160}
          value={title}
          onChange={(ev) => setTitle(ev.target.value)}
        />
        <button className="btn" disabled={save.busy || !title.trim()}>
          {t("add")}
        </button>
      </div>
      <SaveError error={save.error} />
    </form>
  );
}

function Topics({ d }: { d: Desk }) {
  const t = useN();
  const [sorting, sort] = useState(false);
  const { topics, leads } = d.view;
  if (!topics.length && !d.edit) return null;
  const open = (x: Topic) => leads.filter((l) => l.topic_id === x.id && isOpenLead(l)).length;
  return (
    <section className="ds-stack" data-testid="discovery-topics">
      <div className="ds-line">
        <h2>{t("topics")}</h2>
        {d.edit && topics.length > 1 && (
          <button type="button" className="ds-link" onClick={() => sort(!sorting)}>
            {t(sorting ? "topics.sorted" : "topics.sort")}
          </button>
        )}
      </div>
      <p>
        {topics.length
          ? t("topics.count", { count: topics.length, clear: topics.filter((x) => x.state === "clear").length })
          : t("topics.first")}
      </p>
      {sorting ? (
        <TopicSort d={d} />
      ) : (
        <div>
          {byState(topics).map((x) => (
            <button type="button" key={x.id} className="ds-trigger dn-row" onClick={() => d.go("home", x.id)}>
              <span>
                <strong>{x.title}</strong>
                {x.state !== "clear" && <small>{t("topics.leads", { count: open(x) })}</small>}
              </span>
              <span className={"ds-pill " + (x.state === "clear" ? "ds-ok" : "ds-warn")}>{t(`state.${x.state}`)}</span>
            </button>
          ))}
        </div>
      )}
      {d.edit && !sorting && <TopicForm d={d} />}
    </section>
  );
}

function News({ d }: { d: Desk }) {
  const t = useN();
  const title = useSourceTitle(d);
  const { topics, leads, sources } = d.view;
  const rows = [
    ...topics.map((x) => ({
      id: x.id,
      at: x.at,
      text: t("news.topic", { name: x.name, title: x.title }),
      open: () => d.go("home", x.id),
    })),
    ...leads.map((x) => ({
      id: x.id,
      at: x.at,
      text: t("news.lead", { name: x.name, title: x.title }),
      open: () => d.go("home", x.topic_id),
    })),
    ...sources.map((x) => ({
      id: x.id,
      at: x.at,
      text: t("news.source", { name: x.name, title: title(x) }),
      open: () => d.go("sources", x.id),
    })),
  ]
    .sort((a, b) => b.at.localeCompare(a.at))
    .slice(0, 5);
  if (!rows.length) return null;
  return (
    <section className="ds-stack">
      <h2>{t("news")}</h2>
      <div>
        {rows.map((x) => (
          <button type="button" key={x.id} className="ds-trigger dn-row" onClick={x.open}>
            <span>{x.text}</span>
            <small>{fmtRelative(x.at)}</small>
          </button>
        ))}
      </div>
    </section>
  );
}

/** Argomenti, piste, note e novità: il lavoro scritto a mano dal gruppo. */
function Work({ d, noteKey }: { d: Desk; noteKey: number }) {
  const t = useN();
  const { topics, leads } = d.view;
  const first = !topics.length;
  const note = d.edit && (
    <section className="ds-stack ds-focus">
      <h2>{t("note.write")}</h2>
      <NoteForm key={noteKey} d={d} label={t("note.text")} />
    </section>
  );
  return (
    <>
      {!first && note}
      <Topics d={d} />
      {!first && !leads.length && d.edit && (
        <section className="ds-stack">
          <h2>{t("leads.start")}</h2>
          <p>{t("leads.hint")}</p>
          <LeadForm d={d} topic={byState(topics)[0].id} label={t("lead.new")} />
        </section>
      )}
      {first && note}
      <News d={d} />
    </>
  );
}

/** Lo stesso lavoro, chiuso sotto il quadro; chi ha appena chiesto di scrivere una nota lo trova aperto. */
function WorkBelow({ d, noteKey }: { d: Desk; noteKey: number }) {
  const t = useP();
  const [open, show] = useState(noteKey > 0);
  return (
    <details open={open} onToggle={(ev) => show(ev.currentTarget.open)}>
      <summary>{t("work")}</summary>
      <div className="ds-stack dn-page ds-gap">
        <Work d={d} noteKey={noteKey} />
      </div>
    </details>
  );
}

/** La pagina da cui si parte: il quadro, che cosa fare oggi e, sotto, il lavoro scritto a mano. */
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
    <div className="ds-stack dn-page">
      <Today d={d} />
      <PicturePanel d={d} />
      <ReachHome d={d} />
      <QuickAsk d={d} />
      <WorkBelow key={noteKey} d={d} noteKey={noteKey} />
    </div>
  );
}
