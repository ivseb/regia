import { useState } from "react";
import { ErrorNote, Loading } from "../../components/ui";
import { discoveryNotebookApi, type SourceText } from "../../api/discoveryNotebookApi";
import { fmtDateTime } from "../../i18n/format";
import { AreaField } from "./AreaField";
import type { Desk, Source } from "./model";
import { MeetingDetails, MeetingPage } from "./MeetingPage";
import { canWrite, materialChange, materialOf, ownsSource, useN, useSaveEntry, useSourceText } from "./notebook";
import { SaveError } from "./SaveError";
import { SourceEditor } from "./SourceEditor";
import { SourceFooter } from "./SourceFooter";
import { useSourceTitle } from "./SourceLine";
import { noteTitle } from "./today";
import { TopicSelect } from "./TopicSelect";

/** Il testo di una nota si riscrive subito; un documento o una trascrizione si leggono, e si correggono a richiesta. */
function TextPage({ d, source, text }: { d: Desk; source: Source; text: SourceText }) {
  const t = useN();
  const save = useSaveEntry(d);
  const [correcting, correct] = useState(false);
  const material = materialOf(d, source.id);
  const edit = canWrite(d, source);
  const note = source.kind === "note";
  return (
    <>
      {edit && (
        <div className="ds-pair">
          <TopicSelect
            d={d}
            value={material.topic_id}
            change={(topic_id) => save.mutate(materialChange({ ...material, topic_id }))}
          />
          <AreaField key={material.area} d={d} material={material} />
        </div>
      )}
      <SaveError error={save.error} />
      {edit && (note || correcting) ? (
        <SourceEditor
          d={d}
          text={text}
          label={t(note ? "note.text" : "text.body")}
          saveLabel={t("save")}
          titleOf={note ? noteTitle : undefined}
          close={note ? undefined : () => correct(false)}
        />
      ) : (
        <>
          <div className="ds-read dn-text">{text.body}</div>
          {edit && (
            <button type="button" className="btn ds-fit" onClick={() => correct(true)}>
              {t("text.edit")}
            </button>
          )}
        </>
      )}
    </>
  );
}

export function SourcePage({ d, source }: { d: Desk; source: Source }) {
  const t = useN();
  const title = useSourceTitle(d);
  const text = useSourceText(d, source);
  const material = materialOf(d, source.id);
  const meeting = d.view.sources.find((s) => s.id === material.meeting_id);
  const topic = d.view.topics.find((x) => x.id === material.topic_id);
  const current = text.data?.sources[0];
  return (
    <div className="ds-stack dn-page">
      <button
        type="button"
        className="ds-link ds-fit"
        onClick={() => (meeting ? d.go("sources", meeting.id) : d.go("sources"))}
      >
        ← {meeting ? title(meeting) : t("back.sources")}
      </button>
      <div>
        <h2>{title(source)}</h2>
        <div className="ds-flex">
          <small>
            {[
              source.kind === "interview"
                ? material.held_at
                  ? fmtDateTime(material.held_at)
                  : t("meeting.noDate")
                : t(`kind.${source.kind}`) + " · " + source.name + " · " + fmtDateTime(source.at),
              material.area,
              source.private && t("private"),
            ]
              .filter(Boolean)
              .join(" · ")}
          </small>
          {topic && (
            <button type="button" className="ds-link" onClick={() => d.go("home", topic.id)}>
              {topic.title}
            </button>
          )}
        </div>
      </div>
      {source.kind === "interview" && canWrite(d, source) && <MeetingDetails d={d} material={material} />}
      {material.file_name && (
        <a className="btn ds-fit" href={discoveryNotebookApi.fileUrl(d.view.space.id, source.id)} download>
          {t("file.original")}
        </a>
      )}
      <ErrorNote error={text.error} />
      {!current && text.isPending && <Loading />}
      {current &&
        (source.kind === "interview" ? (
          <MeetingPage d={d} source={source} text={current} />
        ) : (
          <TextPage d={d} source={source} text={current} />
        ))}
      {current && (ownsSource(d, source) || text.data!.sources.length > 1) && (
        <SourceFooter d={d} source={source} versions={text.data!.sources} />
      )}
    </div>
  );
}
