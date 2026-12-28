import { useState } from "react";
import { ErrorNote, Loading } from "../../components/ui";
import { discoveryNotebookApi, type SourceText } from "../../api/discoveryNotebookApi";
import { fmtDate, fmtDateTime } from "../../i18n/format";
import { lookupOf, useA } from "./assistant";
import { AreaField } from "./AreaField";
import { Findings, hasFindings } from "./Findings";
import { LookupPage } from "./LookupPage";
import type { Desk, Source } from "./model";
import { MeetingDetails, MeetingPage } from "./MeetingPage";
import { canWrite, materialChange, materialOf, ownsSource, useN, useSaveEntry, useSourceText } from "./notebook";
import { SaveError } from "./SaveError";
import { SourceBody } from "./SourceBody";
import { ReachPage } from "./ReachPage";
import { SourceEditor } from "./SourceEditor";
import { SourceFooter } from "./SourceFooter";
import { sourceDate, useSourceTitle } from "./SourceLine";
import { SourceWhen } from "./SourceWhen";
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
      {note && !edit ? (
        <div className="ds-read dn-text">{text.body}</div>
      ) : edit && (note || correcting) ? (
        <SourceEditor
          d={d}
          text={text}
          label={t(note ? "note.text" : "text.body")}
          saveLabel={t("save")}
          titleOf={note ? noteTitle : undefined}
          close={note ? undefined : () => correct(false)}
        />
      ) : (
        <SourceBody
          d={d}
          source={source}
          text={text}
          tools={
            edit && (
              <button type="button" className="btn ds-fit" onClick={() => correct(true)}>
                {t("text.edit")}
              </button>
            )
          }
        />
      )}
    </>
  );
}

/** Note e appunti di un incontro si riscrivono sopra: ciò che ne è uscito sta sotto il testo. */
function WrittenFindings({ d, source }: { d: Desk; source: Source }) {
  const t = useA();
  return (
    <section className="ds-stack">
      <h3>{t("tab.findings")}</h3>
      <Findings d={d} source={source} />
    </section>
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
  const lookup = lookupOf(d, source.id);
  const happened = sourceDate(d, source);
  const datable = (source.kind === "document" || source.kind === "minutes") && !meeting && canWrite(d, source);
  const written = source.kind === "note" || source.kind === "interview";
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
                : t(`kind.${source.kind}`),
              source.kind !== "interview" &&
                (happened === source.at
                  ? source.name + " · " + fmtDateTime(source.at)
                  : fmtDate(happened) + " · " + t("when.added", { name: source.name, when: fmtDate(source.at) })),
              material.area,
              source.private && t("private"),
            ]
              .filter(Boolean)
              .join(" · ")}
          </small>
          {datable && <SourceWhen key={material.rev} d={d} material={material} />}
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
        (lookup?.result.reach ? (
          <ReachPage d={d} lookup={lookup} />
        ) : lookup ? (
          <LookupPage d={d} source={source} lookup={lookup} />
        ) : source.kind === "interview" ? (
          <MeetingPage d={d} source={source} text={current} />
        ) : (
          <TextPage d={d} source={source} text={current} />
        ))}
      {current && written && hasFindings(d, source, current.body ?? "") && <WrittenFindings d={d} source={source} />}
      {current && (ownsSource(d, source) || text.data!.sources.length > 1) && (
        <SourceFooter d={d} source={source} versions={text.data!.sources} />
      )}
    </div>
  );
}
