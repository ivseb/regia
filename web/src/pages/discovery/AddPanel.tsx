import { useState } from "react";
import { Select } from "../../components/select";
import { fromLocalInput } from "../../components/riskUi";
import { useDoc } from "./documentText";
import type { Adding, Desk } from "./model";
import { FileUpload } from "./FileUpload";
import { useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";
import { TopicSelect } from "./TopicSelect";

type FormProps = { d: Desk; seed: Adding; close: () => void };

function OnlyMe({ value, change }: { value: boolean; change: (v: boolean) => void }) {
  const t = useN();
  return (
    <label className="ds-check">
      <input type="checkbox" checked={value} onChange={(ev) => change(ev.target.checked)} />
      {t("onlyMe")}
    </label>
  );
}

function MeetingForm({ d, seed, close }: FormProps) {
  const t = useN();
  const tr = useDoc();
  const save = useSaveEntry(d);
  const [v, set] = useState({ people: seed.people ?? "", area: "", when: "", topic: seed.topic ?? "", private: false });
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        const people = v.people.trim();
        const material = { people, area: v.area.trim(), topic_id: v.topic, held_at: fromLocalInput(v.when) ?? null };
        save.mutate(
          {
            action: "source",
            kind: "interview",
            title: people,
            text: "",
            private: v.private,
            consent: !v.private,
            notebook: { material },
          },
          {
            onSuccess: (r) => {
              close();
              d.go("sources", r.id);
            },
          },
        );
      }}
    >
      <div className="ds-pair">
        <label>
          {t("meeting.with")}
          <input
            className="field"
            autoFocus
            maxLength={240}
            placeholder={t("meeting.withPlaceholder")}
            value={v.people}
            onChange={(ev) => set({ ...v, people: ev.target.value })}
          />
        </label>
        <label>
          {t("meeting.when")}
          <input
            className="field"
            type="datetime-local"
            value={v.when}
            onChange={(ev) => set({ ...v, when: ev.target.value })}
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
      <TopicSelect d={d} value={v.topic} change={(topic) => set({ ...v, topic })} />
      <OnlyMe value={v.private} change={(x) => set({ ...v, private: x })} />
      <SaveError error={save.error} />
      <button className="btn btn-primary ds-fit" disabled={save.busy || !v.people.trim()}>
        {t("meeting.create")}
      </button>
    </form>
  );
}

function KindPick({ value, change }: { value: "document" | "minutes"; change: (k: "document" | "minutes") => void }) {
  const t = useN();
  return (
    <label>
      {t("file.kind")}
      <Select className="field" value={value} onChange={(ev) => change(ev.target.value as "document" | "minutes")}>
        <option value="document">{t("kind.document")}</option>
        <option value="minutes">{t("kind.minutes")}</option>
      </Select>
    </label>
  );
}

function FileForm({ d, close }: FormProps) {
  const [kind, setKind] = useState<"document" | "minutes">("document");
  const [hidden, hide] = useState(false);
  return (
    <div className="ds-stack">
      <KindPick value={kind} change={setKind} />
      <OnlyMe value={hidden} change={hide} />
      <FileUpload
        d={d}
        kind={kind}
        shared={!hidden}
        done={(ids) => {
          close();
          d.go("sources", ids.length === 1 ? ids[0] : undefined);
        }}
      />
    </div>
  );
}

function TextForm({ d, seed, close }: FormProps) {
  const t = useN();
  const tr = useDoc();
  const save = useSaveEntry(d);
  const [v, set] = useState({
    title: "",
    area: "",
    body: "",
    kind: "document" as "document" | "minutes",
    topic: seed.topic ?? "",
    private: false,
  });
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate(
          {
            action: "source",
            kind: v.kind,
            title: v.title.trim(),
            text: v.body.trim(),
            private: v.private,
            consent: !v.private,
            notebook: { material: { topic_id: v.topic, area: v.area.trim() } },
          },
          {
            onSuccess: (r) => {
              close();
              d.go("sources", r.id);
            },
          },
        );
      }}
    >
      <label>
        {t("text.title")}
        <input
          className="field"
          autoFocus
          maxLength={240}
          value={v.title}
          onChange={(ev) => set({ ...v, title: ev.target.value })}
        />
      </label>
      <label>
        {t("text.body")}
        <textarea
          className="field"
          rows={8}
          maxLength={300000}
          value={v.body}
          onChange={(ev) => set({ ...v, body: ev.target.value })}
        />
      </label>
      <div className="ds-pair">
        <KindPick value={v.kind} change={(kind) => set({ ...v, kind })} />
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
      <TopicSelect d={d} value={v.topic} change={(topic) => set({ ...v, topic })} />
      <OnlyMe value={v.private} change={(x) => set({ ...v, private: x })} />
      <SaveError error={save.error} />
      <button className="btn btn-primary ds-fit" disabled={save.busy || !v.title.trim() || !v.body.trim()}>
        {t("save")}
      </button>
    </form>
  );
}

/** Che cosa aggiungere: un incontro, un file o un testo. Le note si scrivono direttamente in «Adesso». */
export function AddPanel({ d, seed, close }: FormProps) {
  const t = useN();
  const Form = { meeting: MeetingForm, file: FileForm, text: TextForm };
  const Current = seed.kind === "menu" ? null : Form[seed.kind];
  return (
    <section className="ds-card ds-stack" data-testid="discovery-add">
      <div className="ds-line">
        <h2>{t(seed.kind === "menu" ? "addMaterial" : `add.${seed.kind}`)}</h2>
        <button type="button" className="btn" onClick={close}>
          {t("close")}
        </button>
      </div>
      {Current ? (
        <Current d={d} seed={seed} close={close} />
      ) : (
        <div className="dn-choices">
          {(["meeting", "file", "text"] as const).map((k) => (
            <button key={k} type="button" className="ds-card dn-choice" onClick={() => d.add({ kind: k })}>
              <strong>{t(`add.${k}`)}</strong>
              <small>{t(`add.${k}Hint`)}</small>
            </button>
          ))}
        </div>
      )}
    </section>
  );
}
