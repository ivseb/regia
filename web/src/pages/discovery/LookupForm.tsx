import { useState } from "react";
import { AiMark } from "../../components/AiMark";
import { Select } from "../../components/select";
import { useA } from "./assistant";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

/** Una domanda al codice del prodotto. Si aspetta un paio di minuti, e intanto si può fare altro. */
export function LookupForm({
  d,
  topic = "",
  question = "",
  close,
}: {
  d: Desk;
  topic?: string;
  question?: string;
  close: (sent: boolean) => void;
}) {
  const t = useA();
  const tr = useN();
  const save = useSaveEntry(d);
  const [v, set] = useState({ question: question.slice(0, 1000), repository: "", production: false });
  const repositories = d.view.repositories ?? [];
  return (
    <form
      className="ds-inset ds-stack"
      data-testid="discovery-lookup-form"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate(
          { action: "lookup", consent: true, lookup: { ...v, question: v.question.trim(), topic_id: topic } },
          { onSuccess: () => close(true) },
        );
      }}
    >
      <label>
        {t("code.question")}
        <textarea
          className="field"
          rows={2}
          autoFocus
          maxLength={1000}
          placeholder={t("code.placeholder")}
          value={v.question}
          onChange={(ev) => set({ ...v, question: ev.target.value })}
        />
      </label>
      {repositories.length > 1 && (
        <label>
          {t("code.repository")}
          <Select className="field" value={v.repository} onChange={(ev) => set({ ...v, repository: ev.target.value })}>
            <option value="">{t("code.anyRepository")}</option>
            {repositories.map((r) => (
              <option key={r} value={r}>
                {r}
              </option>
            ))}
          </Select>
        </label>
      )}
      {d.view.production && (
        <label className="ds-check">
          <input
            type="checkbox"
            checked={v.production}
            onChange={(ev) => set({ ...v, production: ev.target.checked })}
          />
          {t("code.production")}
        </label>
      )}
      <small>{t("code.consent")}</small>
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || !v.question.trim()}>
          <AiMark /> {t("code.go")}
        </button>
        <button type="button" className="btn" onClick={() => close(false)}>
          {tr("cancel")}
        </button>
      </div>
    </form>
  );
}
