// Che cosa prepara la scelta di partenza, o ha preparato: prima il racconto, poi l'elenco completo per argomento.
import type { ItemKind, SetupItem, SetupPreview } from "../../api/setupApi";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { SetupStory } from "./SetupStory";
import { TOPICS, topicOf, type Topic } from "./storyModel";

const KIND_ORDER: ItemKind[] = [
  "module",
  "type",
  "field",
  "process",
  "review_type",
  "version",
  "unit",
  "team",
  "work_space",
  "board",
  "body",
  "catalog",
  "setting",
  "space",
  "plan_template",
  "document_plan",
  "approval_policy",
  "gate_rule",
  "waiver_class",
  "change_model",
  "agenda",
];

/** Il racconto e, chiuso, l'elenco completo di ciò che la scelta crea, per argomento. */
export function PreviewList({ data, done = false }: { data: SetupPreview; done?: boolean }) {
  const t = useT();
  const unverified = data.items.some((i) => i.unverified);
  const fields = Object.fromEntries((data.story?.chapters ?? []).map((c) => [c.key, c.fields]));
  const topics = TOPICS.map((topic) => ({ topic, items: data.items.filter((i) => topicOf(i, fields) === topic) }));
  return (
    <div className="flex flex-col gap-3" data-testid={done ? "modello-applicato" : "modello-anteprima"}>
      {done && (
        <p className="m-0 font-semibold" role="status">
          {t("settings.story.ready")}
        </p>
      )}
      <SetupStory data={data} />
      <details className="border-t border-hair pt-3" data-testid="elenco-completo">
        <summary className="touch-44 cursor-pointer text-accent">{t("settings.story.all")}</summary>
        <div className="mt-2 flex flex-col gap-3">
          <p className="m-0 text-muted">
            <Counts data={data} done={done} />
          </p>
          {unverified && (
            <p role="note" className="m-0 border border-danger p-3 text-[13px]" data-testid="nota-da-verificare">
              <span className="font-semibold">{t("settings.avvio.toVerify")}. </span>
              {t("settings.avvio.regulationNote")}
            </p>
          )}
          {topics.map(
            ({ topic, items }) =>
              items.length > 0 && <TopicItems key={topic} topic={topic} items={items} done={done} />,
          )}
        </div>
      </details>
    </div>
  );
}

function Counts({ data, done }: { data: SetupPreview; done: boolean }) {
  const t = useT();
  if (data.key === "copy")
    return t(done ? "settings.avvio.copy.done" : "settings.avvio.copy.willCopy", { count: data.new });
  return t(done ? "settings.avvio.fatto" : "settings.avvio.willCreate", { new: data.new, present: data.present });
}

function TopicItems({ topic, items, done }: { topic: Topic; items: SetupItem[]; done: boolean }) {
  const t = useT();
  return (
    <details className="border-b border-hair" data-topic={topic}>
      <summary className="flex min-h-11 cursor-pointer flex-wrap items-center gap-x-3 py-1.5">
        <h3 className="m-0 inline text-[15px] font-semibold">
          {t(`settings.story.topic.${topic}`)} <span className="font-mono text-muted tabular">{items.length}</span>
        </h3>
      </summary>
      {KIND_ORDER.map((kind) => {
        const own = items.filter((i) => i.kind === kind);
        return (
          own.length > 0 && (
            <div key={kind} className="pb-3 pl-4" data-kind={kind}>
              <h4 className="label m-0">{t(`settings.avvio.kind.${kind}` as Key)}</h4>
              <ul className="m-0 list-none p-0">
                {own.map((it) => (
                  <PreviewRow key={it.key} item={it} done={done} />
                ))}
              </ul>
            </div>
          )
        );
      })}
    </details>
  );
}

function PreviewRow({ item, done }: { item: SetupItem; done: boolean }) {
  const t = useT();
  return (
    <li className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-hair py-2" data-state={item.state}>
      <span className="min-w-0 flex-1 basis-48">
        {item.name}
        {item.using ? (
          <span className="block text-[12.5px] text-muted">{t("settings.avvio.useBody", { name: item.using })}</span>
        ) : null}
      </span>
      {item.detail ? (
        <span className="font-mono text-[12px] text-muted tabular">
          {t("settings.avvio.voci", { count: item.detail })}
        </span>
      ) : null}
      {item.unverified && (
        <span className="border border-danger px-1.5 font-mono text-[11.5px] text-danger">
          {t("settings.avvio.toVerify")}
        </span>
      )}
      {item.off && (
        <span className="font-mono text-[11.5px] text-muted">
          {item.kind === "module" ? t("settings.persona.spento") : t("settings.persona.archiviato")}
        </span>
      )}
      <span className={`font-mono text-[11.5px] ${item.state === "new" ? "font-semibold text-fg" : "text-muted"}`}>
        {item.state === "new"
          ? done
            ? t("settings.avvio.stato.creato")
            : t("settings.avvio.stato.nuovo")
          : t("settings.avvio.stato.presente")}
      </span>
    </li>
  );
}
