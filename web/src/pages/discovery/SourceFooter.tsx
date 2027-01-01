import type { SourceText } from "../../api/discoveryNotebookApi";
import { fmtDateTime } from "../../i18n/format";
import type { Desk, Source } from "./model";
import { ConfirmButton } from "./ConfirmButton";
import { ownsSource, useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

/** Chi vede una fonte, le versioni precedenti e l'eliminazione: visibilità ed eliminazione spettano all’autore o a chi interviene d’ufficio. */
export function SourceFooter({ d, source, versions }: { d: Desk; source: Source; versions: SourceText[] }) {
  const t = useN();
  const save = useSaveEntry(d);
  const remove = useSaveEntry(d, () => d.go("sources"));
  const ref = { id: source.id, version: source.version };
  return (
    <div className="ds-stack ds-context">
      {versions.length > 1 && (
        <details>
          <summary>{t("source.versions")}</summary>
          {versions.slice(1).map((v) => (
            <details key={v.version}>
              <summary>{fmtDateTime(v.at)}</summary>
              <div className="ds-read">{v.body}</div>
            </details>
          ))}
        </details>
      )}
      {ownsSource(d, source) && (
        <div className="ds-flex">
          {source.kind === "code" ? null : source.private ? (
            <ConfirmButton
              label={t("source.share")}
              question={t("source.shareHint")}
              busy={save.busy}
              confirm={() => save.mutate({ action: "source_visibility", ...ref, private: false, consent: true })}
            />
          ) : (
            <button
              type="button"
              className="ds-link"
              disabled={save.busy}
              onClick={() => save.mutate({ action: "source_visibility", ...ref, private: true })}
            >
              {t("source.hide")}
            </button>
          )}
          <ConfirmButton
            label={t("delete")}
            question={t("source.delete")}
            busy={save.busy}
            confirm={() => remove.mutate({ action: "source_delete", ...ref })}
          />
        </div>
      )}
      <SaveError error={remove.error ?? save.error} />
    </div>
  );
}
