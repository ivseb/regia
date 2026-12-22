import { useState } from "react";
import type { Material, Question, SourceText } from "../../api/discoveryNotebookApi";
import { fromLocalInput, toLocalInput } from "../../components/riskUi";
import { useDoc } from "./documentText";
import type { Desk, Source } from "./model";
import { FileUpload } from "./FileUpload";
import { canWrite, materialChange, materialOf, useN, useSaveEntry } from "./notebook";
import { ProposedQuestions } from "./ProposedQuestions";
import { SaveError } from "./SaveError";
import { SourceEditor } from "./SourceEditor";
import { SourceLine } from "./SourceLine";
import { TopicSelect } from "./TopicSelect";

/** Persone, data e argomento di un incontro, da cambiare insieme. */
export function MeetingDetails({ d, material }: { d: Desk; material: Material }) {
  const t = useN();
  const tr = useDoc();
  const save = useSaveEntry(d);
  const [editing, edit] = useState(false);
  const [v, set] = useState(material);
  if (!editing)
    return (
      <button
        type="button"
        className="btn ds-fit"
        onClick={() => {
          set(material);
          edit(true);
        }}
      >
        {t("meeting.edit")}
      </button>
    );
  return (
    <form
      className="ds-stack ds-inset"
      onSubmit={(ev) => {
        ev.preventDefault();
        const change = { people: v.people.trim(), area: v.area.trim(), held_at: v.held_at, topic_id: v.topic_id };
        save.mutate(materialChange({ ...material, ...change }), { onSuccess: () => edit(false) });
      }}
    >
      <div className="ds-pair">
        <label>
          {t("meeting.with")}
          <input
            className="field"
            maxLength={240}
            value={v.people}
            onChange={(ev) => set({ ...v, people: ev.target.value })}
          />
        </label>
        <label>
          {t("meeting.when")}
          <input
            className="field"
            type="datetime-local"
            value={toLocalInput(v.held_at)}
            onChange={(ev) => set({ ...v, held_at: fromLocalInput(ev.target.value) ?? null })}
          />
        </label>
        <label>
          {tr("area")}
          <input
            className="field"
            maxLength={160}
            placeholder={tr("area.placeholder")}
            value={v.area}
            onChange={(ev) => set({ ...v, area: ev.target.value })}
          />
        </label>
      </div>
      <TopicSelect d={d} value={v.topic_id} change={(topic_id) => set({ ...v, topic_id })} />
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy}>
          {t("save")}
        </button>
        <button type="button" className="btn" onClick={() => edit(false)}>
          {t("cancel")}
        </button>
      </div>
    </form>
  );
}

function Questions({ d, source, material }: { d: Desk; source: Source; material: Material }) {
  const t = useN();
  const save = useSaveEntry(d);
  const [text, write] = useState("");
  const edit = canWrite(d, source);
  // La spunta si vede subito, mentre il salvataggio è in corso.
  const [pending, setPending] = useState<Question[]>(material.questions);
  const list = save.isPending ? pending : material.questions;
  const store = (questions: Question[], done?: () => void) => {
    setPending(questions);
    save.mutate(materialChange({ ...material, questions }), { onSuccess: done });
  };
  return (
    <section className="ds-stack">
      <h3>{t("meeting.questions")}</h3>
      <div>
        {list.map((x, i) => (
          <div key={i} className="dn-do">
            <label className="ds-check">
              <input
                type="checkbox"
                checked={x.done}
                disabled={!edit || save.busy}
                onChange={(ev) => store(list.map((y, j) => (j === i ? { ...y, done: ev.target.checked } : y)))}
              />
              <span className={x.done ? "dn-dead" : undefined}>{x.text}</span>
            </label>
            {edit && (
              <button
                type="button"
                className="ds-link"
                disabled={save.busy}
                aria-label={t("meeting.removeQuestion", { text: x.text })}
                onClick={() => store(list.filter((_, j) => j !== i))}
              >
                ×
              </button>
            )}
          </div>
        ))}
      </div>
      {edit && list.length < 40 && (
        <form
          className="dn-line"
          onSubmit={(ev) => {
            ev.preventDefault();
            store([...list, { text: text.trim(), done: false }], () => write(""));
          }}
        >
          <input
            className="field"
            aria-label={t("meeting.question")}
            placeholder={t("meeting.questionPlaceholder")}
            maxLength={400}
            value={text}
            onChange={(ev) => write(ev.target.value)}
          />
          <button className="btn" disabled={save.busy || !text.trim()}>
            {t("add")}
          </button>
        </form>
      )}
      {edit && d.view.ai && list.length < 40 && (
        <ProposedQuestions
          d={d}
          source={source.id}
          busy={save.busy}
          add={(x, done) => store([...list, { text: x.slice(0, 400), done: false }], done)}
        />
      )}
      <SaveError error={save.error} />
    </section>
  );
}

/** Un incontro, prima, durante e dopo: domande da una parte, note dall'altra, trascrizione in fondo. */
export function MeetingPage({ d, source, text }: { d: Desk; source: Source; text: SourceText }) {
  const t = useN();
  const material = materialOf(d, source.id);
  const edit = canWrite(d, source);
  const transcripts = d.view.sources.filter((s) => materialOf(d, s.id).meeting_id === source.id);
  return (
    <>
      <div className="ds-pair dn-meeting">
        {(edit || !!material.questions.length) && <Questions d={d} source={source} material={material} />}
        {(edit || !!text.body) && (
          <section className="ds-stack">
            <h3>{t("meeting.notes")}</h3>
            {edit ? (
              <SourceEditor
                d={d}
                text={text}
                label={t("meeting.notes")}
                placeholder={t("meeting.notesPlaceholder")}
                saveLabel={t("meeting.saveNotes")}
              />
            ) : (
              <div className="ds-read">{text.body}</div>
            )}
          </section>
        )}
      </div>
      {(edit || !!transcripts.length) && (
        <section className="ds-stack">
          <h3>{t("meeting.transcript")}</h3>
          {transcripts.map((s) => (
            <SourceLine key={s.id} d={d} source={s} />
          ))}
          {edit && (
            <>
              {!transcripts.length && <p>{t("meeting.transcriptHint")}</p>}
              <FileUpload d={d} kind="minutes" shared={!source.private} meeting={source.id} />
            </>
          )}
        </section>
      )}
    </>
  );
}
