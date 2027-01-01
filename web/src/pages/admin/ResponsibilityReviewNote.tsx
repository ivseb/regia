import { useState } from "react";
import { useT } from "../../i18n/react";

export function ResponsibilityReviewNote({ submit, pending }: { pending: boolean; submit: (v: string) => void }) {
  const [note, setNote] = useState("");
  const t = useT();
  return (
    <div className="grid gap-2">
      <label>
        {t("projects.mandati.note")}
        <textarea maxLength={1000} className="field w-full" value={note} onChange={(e) => setNote(e.target.value)} />
      </label>
      <button
        type="button"
        className="btn justify-self-start"
        disabled={pending || !note.trim()}
        onClick={() => submit(note)}
      >
        {t("projects.mandati.review")}
      </button>
    </div>
  );
}
