// L'elenco di ciò che la scelta di partenza crea o ha creato, raggruppato per tipo.
import type { ItemKind, SetupItem, SetupPreview } from "../../api/setupApi";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";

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

export function PreviewList({ data, done = false }: { data: SetupPreview; done?: boolean }) {
  const t = useT();
  const unverified = data.items.some((i) => i.unverified);
  return (
    <div className="flex flex-col gap-3" data-testid={done ? "modello-applicato" : "modello-anteprima"}>
      <p className="m-0 font-semibold" role="status">
        {data.key === "copy"
          ? t(done ? "settings.avvio.copy.done" : "settings.avvio.copy.willCopy", { count: data.new })
          : done
            ? t("settings.avvio.fatto", { new: data.new, present: data.present })
            : t("settings.avvio.willCreate", { new: data.new, present: data.present })}
      </p>
      {unverified && (
        <p role="note" className="m-0 border border-danger p-3 text-[13px]" data-testid="nota-da-verificare">
          <span className="font-semibold">{t("settings.avvio.toVerify")}. </span>
          {t("settings.avvio.regulationNote")}
        </p>
      )}
      {KIND_ORDER.map((kind) => {
        const items = data.items.filter((i) => i.kind === kind);
        if (items.length === 0) return null;
        const nuovi = items.filter((i) => i.state === "new").length;
        return (
          <details key={kind} className="group border-b border-hair" data-kind={kind}>
            <summary className="flex min-h-11 cursor-pointer flex-wrap items-center gap-x-3 py-1.5">
              <h3 id={`k-${kind}`} className="label m-0 inline">
                {t(`settings.avvio.kind.${kind}` as Key)} <span className="font-mono tabular">{items.length}</span>
              </h3>
              {data.key !== "copy" && (
                <span className="text-[12px] text-muted">
                  {t("settings.avvio.groupCount", { new: nuovi, present: items.length - nuovi })}
                </span>
              )}
            </summary>
            <ul className="m-0 list-none p-0">
              {items.map((it) => (
                <PreviewRow key={`${it.kind}:${it.key}`} item={it} done={done} />
              ))}
            </ul>
          </details>
        );
      })}
    </div>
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
