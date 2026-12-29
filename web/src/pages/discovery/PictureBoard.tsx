import { useEffect, useRef, useState } from "react";
import type { Desk } from "./model";
import { useP } from "./picture";
import { PictureConfirm } from "./PictureConfirm";
import { PictureDecide } from "./PictureDecide";
import { PictureFacts } from "./PictureFacts";
import { PictureEntries } from "./PictureEntries";
import { countOf, entryWith, firstGroup, nextEntry, pictureEntries, pictureGroups, type Entry } from "./pictureItems";
import type { PictureGroup } from "./pictureItems";
import { PicturePerson } from "./PicturePerson";
import { ReplyNotes } from "./ReplyNotes";

/** Chiude la voce aperta e passa alla successiva, dicendo se serve che cosa è successo. */
export type Close = (said?: string) => void;

function Detail({ d, group, entry, close }: { d: Desk; group: PictureGroup; entry: Entry; close: Close }) {
  if (group === "decide") return <PictureDecide d={d} item={entry.items[0]} close={close} />;
  if (group === "confirm") return <PictureConfirm d={d} item={entry.items[0]} close={close} />;
  if (group === "ask") return <PicturePerson d={d} entry={entry} close={close} />;
  return <PictureFacts d={d} entry={entry} />;
}

/** Che cosa resta da fare quando il gruppo aperto non ha più niente che aspetta. */
function Finished({ all, go }: { all: Record<PictureGroup, Entry[]>; go: (k: PictureGroup) => void }) {
  const t = useP();
  const next = firstGroup(all);
  return (
    <div className="ds-stack" role="status">
      <p>{t(next === "known" ? "finishedAll" : "finished")}</p>
      <button type="button" className="btn ds-fit" onClick={() => go(next)}>
        {t("goTo", { name: t(`group.${next}`) })}
      </button>
    </div>
  );
}

/** I quattro numeri, l'elenco del gruppo scelto e una cosa alla volta accanto. */
export function PictureBoard({ d }: { d: Desk }) {
  const t = useP();
  const all = pictureEntries(d.view.picture.items);
  // Il gruppo resta quello scelto anche quando si svuota: saltare da soli a un altro farebbe perdere il filo.
  const [group, setGroup] = useState(() => firstGroup(all));
  const [chosen, choose] = useState<string>();
  const [moves, moved] = useState(0);
  const [said, say] = useState("");
  const panel = useRef<HTMLDivElement>(null);
  const entries = all[group];
  const open = entries.filter((x) => !x.done);
  // Una voce sola si legge nel dettaglio; una già fatta deve restare raggiungibile dall'elenco.
  const listed = entries.length > 1 || entries.some((x) => x.done);
  const current = entries.find((x) => x.id === chosen) ?? open[0];
  // Il comando premuto sparisce con la voce: chi usa la tastiera o il telefono va portato su quella nuova.
  useEffect(() => {
    if (moves) panel.current?.focus();
  }, [moves]);
  // La chat deve sapere che cosa c'è sullo schermo: «questo punto» è quello aperto qui.
  const { looking } = d;
  const front = current && group !== "known" ? current.items.map((x) => x.id).join() : "";
  useEffect(() => {
    looking?.(front ? front.split(",") : []);
    return () => looking?.([]);
  }, [looking, front]);
  const pick = (id?: string, text = "") => {
    choose(id);
    say(text);
    moved((n) => n + 1);
  };
  const enter = (k: PictureGroup) => {
    setGroup(k);
    choose(undefined);
    say("");
  };
  const openItem = (item: string) => {
    const to = pictureGroups.find((k) => k !== "known" && entryWith(all[k], item)) ?? group;
    setGroup(to);
    pick(entryWith(all[to], item)?.id);
  };
  return (
    <div className="ds-stack">
      <ReplyNotes d={d} front={front.split(",")} open={openItem} />
      <div className="dn-counts" role="group" aria-label={t("groups")}>
        {pictureGroups.map((k) => (
          <button key={k} type="button" aria-pressed={k === group} data-group={k} onClick={() => enter(k)}>
            <strong>{countOf(all[k])}</strong>
            <span>{t(`group.${k}`)}</span>
          </button>
        ))}
      </div>
      <div className={listed ? "dn-board" : undefined}>
        {listed && <PictureEntries group={group} entries={entries} current={current?.id} pick={pick} />}
        <div className="dn-detail ds-stack" ref={panel} tabIndex={-1} data-testid="picture-detail">
          {said && (
            <span className="ds-ok" role="status">
              {said}
            </span>
          )}
          {current ? (
            <Detail
              key={current.id}
              d={d}
              group={group}
              entry={current}
              close={(text) => pick(nextEntry(entries, current.id), text)}
            />
          ) : (
            <Finished all={all} go={enter} />
          )}
        </div>
      </div>
    </div>
  );
}
