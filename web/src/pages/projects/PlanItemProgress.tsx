import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { SectionTitle, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useClaimName } from "./shared";
import { projectsApi, type PlanItemView, type ProgressEntry } from "../../api/projectsApi";

export function DeclaredProgress({
  item,
  busy,
  canRecord,
  viaClaims,
  onRecord,
}: {
  item: PlanItemView;
  busy: boolean;
  /** Prima che la parte sia accettata non c'è un avanzamento da dichiarare. */
  canRecord: boolean;
  viaClaims: boolean;
  onRecord: (percent: number, note: string) => void;
}) {
  const t = useT();
  const claim = useClaimName();
  const [percent, setPercent] = useState("");
  const [note, setNote] = useState("");
  const hist = useQuery({ queryKey: ["plan-item-progress", item.id], queryFn: () => projectsApi.progress(item.id) });
  const entries: ProgressEntry[] = hist.data?.items ?? [];
  const n = Number(percent);
  const valid = percent.trim() !== "" && Number.isFinite(n) && n >= 0 && n <= 100;
  // Con il fornitore l'avanzamento viene dai SAL: niente modulo, si dice dove si dichiara; lo storico
  // delle dichiarazioni a mano compare solo se c'è.
  if (viaClaims)
    return (
      <section
        className="flex flex-col gap-2"
        aria-label={t("projects.voci.declared.title")}
        data-testid="avanzamento-dai-sal"
      >
        <p className="m-0 text-[12.5px] text-muted">
          {t("projects.voci.declared.viaClaims", { name: claim.one, names: claim.many })}
        </p>
        {entries.length > 0 && <ProgressHistory entries={entries} />}
      </section>
    );
  if (!canRecord && entries.length === 0) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("projects.voci.declared.title")}>
      <SectionTitle>{t("projects.voci.declared.title")}</SectionTitle>
      {canRecord && (
        <form
          className="grid grid-cols-1 gap-2 sm:grid-cols-[110px_minmax(0,1fr)_auto] sm:items-end"
          onSubmit={(e) => {
            e.preventDefault();
            if (valid) {
              onRecord(n, note.trim());
              setPercent("");
              setNote("");
            }
          }}
        >
          <label className="flex flex-col gap-1">
            <span className="label">{t("projects.voci.declared.percent")}</span>
            <input
              type="number"
              inputMode="numeric"
              min={0}
              max={100}
              step={1}
              className="field tabular"
              value={percent}
              onChange={(e) => setPercent(e.target.value)}
            />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{t("projects.voci.declared.note")}</span>
            <input
              className="field"
              maxLength={500}
              placeholder={t("projects.voci.declared.notePlaceholder")}
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </label>
          <button type="submit" className="btn btn-primary touch-44" disabled={busy || !valid}>
            {t("projects.voci.declared.record")}
          </button>
        </form>
      )}
      {entries.length > 0 && (
        <>
          <h4 className="label m-0 mt-1">{t("projects.voci.history.title")}</h4>
          <ProgressHistory entries={entries} />
        </>
      )}
    </section>
  );
}

function ProgressHistory({ entries }: { entries: ProgressEntry[] }) {
  const t = useT();
  return (
    <ul className="m-0 flex list-none flex-col p-0" aria-label={t("projects.voci.history.title")}>
      {entries.map((e) => (
        <li
          key={e.id}
          className="grid grid-cols-[auto_auto_minmax(0,1fr)] gap-x-4 gap-y-0.5 border-b border-hair py-2 sm:grid-cols-[100px_60px_minmax(0,1fr)_160px]"
        >
          <span className="tabular text-muted">{date(e.date)}</span>
          <span className="tabular font-semibold">{e.percent}%</span>
          <span className="min-w-0 break-words">{e.note}</span>
          <span className="col-span-3 text-[12px] text-muted sm:col-span-1">{e.member ?? ""}</span>
        </li>
      ))}
    </ul>
  );
}
