// In cima all'editor: che cosa c'è in bozza e non è ancora in vigore. Il salvataggio è automatico, quindi
// chi ha toccato una regola guardandosi intorno deve accorgersene senza scorrere fino in fondo.
import { useT } from "../../i18n/react";

/** Quante modifiche si leggono senza aprire l'elenco completo. */
const SHOWN = 3;

export function DraftNotice({
  changes,
  version,
  current,
  onShow,
}: {
  changes: string[];
  version: number;
  current?: number;
  /** Porta a «Cosa cambia», dove la bozza si pubblica o si scarta. */
  onShow: () => void;
}) {
  const t = useT();
  return (
    <section
      className="flex flex-col gap-1.5 border border-hair border-l-2 border-l-warn bg-sel/40 p-3 text-[13px]"
      aria-label={t("settings.processEditor.draftNotice.label")}
      data-testid="avviso-bozza"
    >
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <strong>
          {current === undefined
            ? t("settings.processEditor.draftNotice.first")
            : t("settings.processEditor.draftNotice.title", { count: changes.length, version })}
        </strong>
        {current !== undefined && (
          <span className="text-muted">{t("settings.processEditor.draftNotice.current", { version: current })}</span>
        )}
        <button type="button" className="btn ml-auto" onClick={onShow}>
          {t("settings.processEditor.draftNotice.open")}
        </button>
      </div>
      {current !== undefined && changes.length > 0 && (
        <ul className="m-0 flex list-disc flex-col gap-0.5 pl-5">
          {changes.slice(0, SHOWN).map((c, i) => (
            <li key={i}>{c}</li>
          ))}
          {changes.length > SHOWN && (
            <li className="text-muted">
              {t("settings.processEditor.draftNotice.more", { count: changes.length - SHOWN })}
            </li>
          )}
        </ul>
      )}
    </section>
  );
}
