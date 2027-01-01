// Portale: il progetto aspetta chi guarda. Il processo riserva il passaggio a un suo ruolo (per esempio il via dopo stime
// e piano) e chi ha solo il portale lo fa da qui: in home una riga per progetto, nella pagina il pulsante con «Che cosa
// succede». I nomi delle fasi non contano: i passaggi li dà il server.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { ElementDetail } from "../../api";
import { todoApi, type TodoItem } from "../../api/todoApi";
import { useT } from "../../i18n/react";
import { useStateName } from "../../lib/stateLabels";
import { StepAction } from "../todo/StepAction";
import type { DoneMsg } from "../todo/TodoParts";

const KINDS = ["project_step", "return_decide", "close_decide"];

/** «Aspettano te»: i progetti fermi su un passaggio di chi guarda e le richieste che un progetto ha riportato al business. */
export function WaitingForMeHome() {
  const t = useT();
  const stateName = useStateName();
  const q = useQuery({ queryKey: ["todo"], queryFn: todoApi.todo, staleTime: 15_000 });
  const items = [...(q.data?.projects ?? []), ...(q.data?.requests ?? [])].filter((i) => KINDS.includes(i.kind));
  if (items.length === 0) return null;
  return (
    <section
      className="ux-panel ux-wait flex flex-col gap-2"
      aria-label={t("portal.steps.title")}
      data-testid="portale-aspetta-te"
    >
      <div className="flex items-center justify-between gap-2">
        <h2 className="ux-signal m-0">{t("portal.steps.title")}</h2>
        <span className="ux-tag">{items.length}</span>
      </div>
      <ul className="m-0 flex list-none flex-col gap-0 p-0">
        {items.map((i) => (
          <li key={i.kind + i.id} className="flex flex-wrap items-center gap-x-4 gap-y-2 border-t border-hair py-2.5">
            <span className="flex min-w-0 flex-1 basis-56 flex-col gap-0.5">
              <span className="text-[17px] font-bold break-words">
                <span className="block text-[12.5px] font-medium text-muted">{i.key}</span> {i.title}
              </span>
              <span className="text-[13px] text-muted">
                {i.kind === "project_step"
                  ? t("portal.steps.project", { phase: stateName(i.state ?? "") })
                  : t(i.kind === "close_decide" ? "portal.steps.close" : "portal.steps.return")}
              </span>
            </span>
            <Link
              to="/portal/requests/$key"
              params={{ key: i.key ?? i.id }}
              className="btn btn-primary touch-44 no-underline"
              aria-label={t("portal.decisioni.home.openNamed", { title: i.title })}
            >
              {t("portal.decisioni.home.open")}
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}

/** I passaggi che il processo affida a chi guarda, nella pagina del progetto: prima quello che porta avanti. */
export function ProjectStepsBox({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const qc = useQueryClient();
  const [done, setDone] = useState<DoneMsg>("");
  const finish = (msg: DoneMsg) => {
    setDone(msg);
    for (const queryKey of [["portal-request-regia"], ["portal"]]) void qc.invalidateQueries({ queryKey });
  };
  const el = detail.element;
  const steps = [...detail.transitions].sort((a, b) => Number(!!b.forward) - Number(!!a.forward));
  if (steps.length === 0)
    return done ? (
      <p role="status" className="m-0 border-l-2 border-ok pl-3 text-[14px]" data-testid="portale-passaggio-fatto">
        {typeof done === "string" ? done : done.text}
      </p>
    ) : null;
  return (
    <section
      className="ux-panel ux-wait flex flex-col gap-3"
      aria-label={t("portal.steps.box")}
      data-testid="portale-passaggi"
    >
      <h2 className="m-0 text-[20px] font-bold">{t("portal.steps.box")}</h2>
      {steps.map((st) => (
        <StepAction
          key={st.to}
          it={{ kind: "project_step", id: el.id, key: el.key, title: el.title, late: false, step: st } as TodoItem}
          quiet={!st.forward}
          onDone={finish}
        />
      ))}
    </section>
  );
}
