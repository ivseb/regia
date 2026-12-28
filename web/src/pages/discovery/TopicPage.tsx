import { Select } from "../../components/select";
import type { Topic, TopicState } from "../../api/discoveryNotebookApi";
import type { Desk } from "./model";
import { ConfirmButton } from "./ConfirmButton";
import { useDoc } from "./documentText";
import { Known, KnownVersions } from "./Known";
import { TopicLookups } from "./Lookups";
import { LeadForm } from "./LeadForm";
import { LeadItem } from "./LeadItem";
import { NoteForm } from "./NoteForm";
import { materialOf, topicChange, useN, useSaveEntry } from "./notebook";
import { hasPicture, workPage } from "./picture";
import { SaveError } from "./SaveError";
import { SourceLine } from "./SourceLine";
import { TidyPanel } from "./TidyPanel";
import { childLeads } from "./today";

export function TopicPage({ d, topic }: { d: Desk; topic: Topic }) {
  const t = useN();
  const tr = useDoc();
  const save = useSaveEntry(d);
  const remove = useSaveEntry(d, () => d.go(workPage(d)));
  const leads = d.view.leads.filter((l) => l.topic_id === topic.id);
  const linked = d.view.sources.filter((s) => s.kind !== "code" && materialOf(d, s.id).topic_id === topic.id);
  const states: TopicState[] = ["open", "undecided", "clear"];
  return (
    <div className="ds-stack dn-page">
      <button type="button" className="ds-link ds-fit" onClick={() => d.go(workPage(d))}>
        ← {hasPicture(d) ? tr("back") : t("back.home")}
      </button>
      <div className="ds-line dn-head">
        <h2>{topic.title}</h2>
        {d.edit ? (
          <Select
            className="field"
            aria-label={t("state")}
            value={topic.state}
            disabled={save.busy}
            onChange={(ev) => save.mutate(topicChange({ ...topic, state: ev.target.value as TopicState }))}
          >
            {states.map((s) => (
              <option key={s} value={s}>
                {t(`state.${s}`)}
              </option>
            ))}
          </Select>
        ) : (
          <span className="ds-pill">{t(`state.${topic.state}`)}</span>
        )}
      </div>
      <SaveError error={remove.error ?? save.error} />
      <section className="ds-stack">
        <div className="ds-line">
          <h3>{t("known")}</h3>
          <button type="button" className="ds-link" onClick={() => d.go("document", topic.id)}>
            {tr("see")}
          </button>
        </div>
        <Known d={d} topic={topic} />
        {d.edit && d.view.ai && !!topic.known && <TidyPanel d={d} topic={topic} />}
        {topic.rev > 1 && <KnownVersions d={d} topic={topic} />}
      </section>
      <TopicLookups d={d} topic={topic.id} />
      {(!!leads.length || d.edit) && (
        <section className="ds-stack">
          <h3>{t("leads")}</h3>
          {!leads.length && <p>{t("leads.hint")}</p>}
          <ul className="dn-leads">
            {childLeads(leads, "").map((l) => (
              <LeadItem key={l.id} d={d} lead={l} />
            ))}
          </ul>
          {d.edit && <LeadForm d={d} topic={topic.id} label={t("lead.new")} />}
        </section>
      )}
      {(!!linked.length || d.edit) && (
        <section className="ds-stack">
          <h3>{t("topic.material")}</h3>
          {!!linked.length && (
            <div>
              {linked.map((s) => (
                <SourceLine key={s.id} d={d} source={s} />
              ))}
            </div>
          )}
          {d.edit && <NoteForm key={topic.id} d={d} topic={topic.id} label={t("note.about")} />}
        </section>
      )}
      {d.edit && (
        <ConfirmButton
          label={t("delete")}
          question={t("topic.delete")}
          busy={save.busy}
          confirm={() =>
            remove.mutate({ action: "topic_delete", notebook: { topic: { id: topic.id, rev: topic.rev } } })
          }
        />
      )}
    </div>
  );
}
