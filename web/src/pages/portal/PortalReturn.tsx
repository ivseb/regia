import { Markdown } from "../../components/markdown";
import { type PortalRequest } from "../../api/reportApi";
import { date } from "../../components/ui";
import { useT } from "../../i18n/react";

/** «Perché è tornata da te» (o la motivazione dell'esito): il commento dell'ultimo passaggio di fase. */
export function ReturnedBox({
  note,
  editing = false,
}: {
  note: NonNullable<PortalRequest["returned"]>;
  editing?: boolean;
}) {
  const t = useT();
  const title = note.kind === "back" ? t("portal.return.whyBack") : t("portal.return.whyOutcome", { phase: note.to });
  return (
    <section aria-label={title} className="flex flex-col gap-2 border-l-4 border-flag bg-sel/40 py-3 pr-3 pl-4">
      <h2 className="m-0 text-[17px] font-bold">{title}</h2>
      <blockquote className="m-0 text-[15px]">
        <Markdown text={note.comment} />
      </blockquote>
      <span className="text-[12.5px] text-muted">
        {note.by
          ? t("portal.return.byWhen", { name: note.by, when: date(note.at), from: note.from })
          : t("portal.return.when", { when: date(note.at), from: note.from })}
      </span>
      {note.kind === "back" && !editing && <span className="text-[13px]">{t("portal.return.whatNow")}</span>}
    </section>
  );
}
