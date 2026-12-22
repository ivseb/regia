import { useState } from "react";
import { Select } from "../../components/select";
import { leadKinds, type LeadKind } from "../../api/discoveryNotebookApi";
import type { Desk } from "./model";
import { leadChange, useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

export function KindSelect({ value, change }: { value: LeadKind; change: (k: LeadKind) => void }) {
  const t = useN();
  return (
    <Select
      className="field"
      aria-label={t("lead.kind")}
      value={value}
      onChange={(ev) => change(ev.target.value as LeadKind)}
    >
      {leadKinds.map((k) => (
        <option key={k} value={k}>
          {t(`lead.kind.${k}`)}
        </option>
      ))}
    </Select>
  );
}

/** Una pista nuova: basta scrivere da chi o da dove partire. */
export function LeadForm({
  d,
  topic,
  parent,
  by = "",
  label,
  done,
}: {
  d: Desk;
  topic: string;
  parent?: string;
  by?: string;
  label: string;
  done?: () => void;
}) {
  const t = useN();
  const save = useSaveEntry(d);
  const [title, setTitle] = useState("");
  const [kind, setKind] = useState<LeadKind>("person");
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        const lead = {
          topic_id: topic,
          parent_id: parent ?? "",
          kind,
          title: title.trim(),
          suggested_by: by.slice(0, 160),
        };
        save.mutate(leadChange(lead), {
          onSuccess: () => {
            setTitle("");
            done?.();
          },
        });
      }}
    >
      <div className="dn-line">
        <input
          className="field"
          aria-label={label}
          placeholder={parent ? label : t("lead.placeholder")}
          value={title}
          maxLength={240}
          onChange={(ev) => setTitle(ev.target.value)}
        />
        <KindSelect value={kind} change={setKind} />
        <button className="btn" disabled={save.busy || !title.trim()}>
          {t("add")}
        </button>
      </div>
      <SaveError error={save.error} />
    </form>
  );
}
