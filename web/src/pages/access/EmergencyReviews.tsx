// Gli accessi d'emergenza da riesaminare: li chiude con un esito e una nota il responsabile dell'unità o chi amministra.
// Senza accessi da riesaminare la sezione non si mostra.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { Tag } from "../../components/adminUi";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { emergencyApi, type EmergencyAccess } from "../../api/emergencyApi";

export function useOpenEmergencyReviews() {
  return useQuery({ queryKey: ["emergency", "reviews"], queryFn: () => emergencyApi.reviews("open") });
}

export function EmergencyReviews() {
  const t = useT();
  const list = useOpenEmergencyReviews();
  const items = list.data?.items ?? [];
  if (items.length === 0) return null;
  return (
    <section className="flex flex-col gap-2" aria-label={t("access.emergency.reviews")}>
      <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{items.length}</span>}>
        {t("access.emergency.reviews")}
      </SectionTitle>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("access.emergency.reviewsHelp")}</p>
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((a) => (
          <ReviewRow key={a.id} a={a} />
        ))}
      </ul>
    </section>
  );
}

function ReviewRow({ a }: { a: EmergencyAccess }) {
  const t = useT();
  const qc = useQueryClient();
  const [note, setNote] = useState("");
  const decide = useMutation({
    mutationFn: (outcome: "justified" | "not_justified") => emergencyApi.review(a.id, outcome, note.trim()),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["emergency"] }),
  });
  return (
    <li className="flex flex-col gap-1.5 border-b border-hair py-2">
      <span className="flex flex-wrap items-center gap-2">
        <span className="font-medium">
          {a.member_name} · {a.target}
        </span>
        {a.active && <Tag tone="flag">{t("access.emergency.running")}</Tag>}
      </span>
      <span className="text-[12.5px] text-muted">
        {t("access.emergency.period", {
          from: fmtDateTime(a.starts_at),
          to: fmtDateTime(a.ends_at),
          role: a.role_name,
        })}
      </span>
      <span className="text-[13px]">{a.reason}</span>
      {a.can_review && (
        <>
          <label className="flex flex-col gap-1">
            <span className="label">{t("access.emergency.note")}</span>
            <textarea
              className="field min-h-[56px]"
              value={note}
              maxLength={2000}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
          <span className="flex gap-2">
            <button
              className="btn py-1"
              disabled={decide.isPending || !note.trim()}
              onClick={() => decide.mutate("justified")}
            >
              {t("access.emergency.justified")}
            </button>
            <button
              className="btn py-1 text-danger"
              disabled={decide.isPending || !note.trim()}
              onClick={() => decide.mutate("not_justified")}
            >
              {t("access.emergency.notJustified")}
            </button>
          </span>
          <ErrorNote error={decide.error} />
        </>
      )}
    </li>
  );
}
