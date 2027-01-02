// Il percorso seguito da un progetto: ogni passo dovuto, per com'è andato, dalla fase di adesso alla prima.
import { useEffect, useRef } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { oversightApi, oversightKeys, type Step, type StepStatus } from "../../api/oversightApi";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { countsText, groupName, stepName, stepNote } from "./words";

const DONE = "M3 9.5 7 13.5 15 4.5";
const ICON: Record<StepStatus, string> = {
  on_time: DONE,
  late: DONE,
  skipped: "M3 5 8 9 3 13M10 5 15 9 10 13",
  missed: "M9 3v7M9 13.4v.6",
  open: "M9 4v5l3.5 2M2 9a7 7 0 1 0 14 0a7 7 0 1 0-14 0",
};
const TONE: Record<StepStatus, string> = {
  on_time: "text-ok",
  late: "text-flag",
  skipped: "text-flag",
  missed: "text-danger",
  open: "text-muted",
};

export function PathPanel({ id, onClose, className }: { id: string; onClose: () => void; className: string }) {
  const t = useT();
  const q = useQuery({ queryKey: [...oversightKeys.all, "path", id], queryFn: () => oversightApi.path(id) });
  const title = useRef<HTMLHeadingElement>(null);
  const ready = !!q.data;
  // Sul telefono il pannello sta sotto la tabella: chi lo apre ci arriva senza cercarlo.
  useEffect(() => {
    if (ready) title.current?.focus();
  }, [ready]);
  return (
    <aside
      aria-label={t("projects.oversight.path.label")}
      className={`flex flex-col gap-4 border border-hair p-4 ${className}`}
      data-testid="percorso-seguito"
    >
      {q.isLoading && <Loading />}
      <ErrorNote error={q.error} />
      {q.data && (
        <>
          <div className="flex flex-col gap-1">
            <h2 ref={title} tabIndex={-1} className="m-0 text-[17px] font-bold outline-none">
              {q.data.title}
            </h2>
            <p className="m-0">{countsText(t, q.data.counts)}</p>
            <Link to="/e/$key" params={{ key: q.data.key }} className="touch-44 self-start text-accent underline">
              {t("projects.oversight.path.open", { key: q.data.key })}
            </Link>
          </div>
          {q.data.groups.map((g) => (
            <div key={`${g.kind}${g.name}`} className="flex flex-col gap-1.5">
              <h3 className="m-0 text-[14px] font-semibold">{groupName(t, g)}</h3>
              <ul className="m-0 flex list-none flex-col gap-2 p-0">
                {g.steps.map((s, i) => (
                  <StepLine key={i} s={s} />
                ))}
              </ul>
            </div>
          ))}
        </>
      )}
      <button type="button" className="btn self-start" onClick={onClose}>
        {t("common.close")}
      </button>
    </aside>
  );
}

function StepLine({ s }: { s: Step }) {
  const t = useT();
  return (
    <li className="flex items-start gap-2.5">
      <svg
        aria-hidden="true"
        width="18"
        height="18"
        viewBox="0 0 18 18"
        fill="none"
        stroke="currentColor"
        strokeWidth="2"
        className={`mt-0.5 shrink-0 ${TONE[s.status]}`}
      >
        <path d={ICON[s.status]} />
      </svg>
      <span className="min-w-0 break-words">
        {stepName(t, s)}
        <span
          className={`block text-[13px] ${s.status === "on_time" || s.status === "open" ? "text-muted" : TONE[s.status]}`}
        >
          {stepNote(t, s)}
        </span>
      </span>
    </li>
  );
}
