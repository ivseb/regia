import { useT } from "../../i18n/react";

/** Il piano senza voci: l'invito ad aggiungerne solo a chi può farlo. */
export function EmptyPlan({ canEdit }: { canEdit: boolean }) {
  const t = useT();
  return <p className="m-0 text-muted">{t(canEdit ? "projects.piano.empty" : "projects.piano.notWritten")}</p>;
}
