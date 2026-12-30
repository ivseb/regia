// Finestra e piano di rollback del change, scritti dalla scheda (server: change/plan.go).
// Chi può compilarli (release manager, chi ha un ruolo del change, chi scrive gli elementi, chi amministra) vede
// il modulo con data e ora; gli altri leggono a chi spetta e perché non possono.
import { useState, type FormEvent } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { changeApi, type ChangeView } from "../../api/changeApi";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";

/** Un istante ISO nel formato di <input type="datetime-local"> (ora locale). */
function toLocal(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}

const toIso = (local: string) => (local ? new Date(local).toISOString() : "");

export function WindowAndPlan({ c, refKey }: { c: ChangeView; refKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [start, setStart] = useState(toLocal(c.window_start));
  const [end, setEnd] = useState(toLocal(c.window_end));
  const [rollback, setRollback] = useState(c.rollback ?? "");
  const save = useMutation({
    mutationFn: () => changeApi.savePlan(refKey, { window_start: toIso(start), window_end: toIso(end), rollback }),
    onSuccess: (v) => {
      qc.setQueryData(["change", refKey], v);
      void qc.invalidateQueries({ queryKey: ["element", refKey] });
      void qc.invalidateQueries({ queryKey: ["release"] });
      setOpen(false);
    },
  });
  const filled = !!c.window_start && !!c.rollback;
  const who = (c.plan_who ?? []).join(", ");
  // Oltre «Registrato» il piano non si scrive più: ciò che manca conta solo per chi deve autorizzare.
  if (!c.can_edit_plan && c.plan_blocked === "phase" && (filled || c.state !== "In autorizzazione")) return null;
  return (
    <section className="flex flex-col gap-2" aria-label={t("change.plan.title")} data-testid="change-finestra-piano">
      <SectionTitle>{t("change.plan.title")}</SectionTitle>
      {!c.window_start && <p className="m-0 text-[13px] text-muted">{t("change.plan.noWindow")}</p>}
      {!c.rollback && <p className="m-0 text-[13px] text-muted">{t("change.plan.noRollback")}</p>}
      {c.can_edit_plan ? (
        !open ? (
          <button
            type="button"
            className="btn self-start touch-44"
            onClick={() => setOpen(true)}
            data-testid="compila-finestra"
          >
            {filled ? t("change.plan.edit") : t("change.plan.fill")}
          </button>
        ) : (
          <form
            className="flex flex-col gap-3 border border-hair bg-bg p-3"
            data-testid="form-finestra-piano"
            onSubmit={(e: FormEvent) => {
              e.preventDefault();
              save.mutate();
            }}
          >
            <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("change.plan.help")}</p>
            <div className="flex flex-wrap gap-3">
              <label className="flex min-w-[210px] flex-col gap-1">
                <span className="label">{t("change.plan.start")}</span>
                <input
                  className="field"
                  type="datetime-local"
                  required
                  value={start}
                  onChange={(e) => setStart(e.target.value)}
                  data-testid="finestra-inizio"
                />
              </label>
              <label className="flex min-w-[210px] flex-col gap-1">
                <span className="label">{t("change.plan.end")}</span>
                <input
                  className="field"
                  type="datetime-local"
                  required
                  value={end}
                  onChange={(e) => setEnd(e.target.value)}
                  data-testid="finestra-fine"
                />
              </label>
            </div>
            <label className="flex max-w-3xl flex-col gap-1">
              <span className="label">{t("change.plan.rollback")}</span>
              <textarea
                className="field min-h-[72px]"
                required
                maxLength={4000}
                value={rollback}
                onChange={(e) => setRollback(e.target.value)}
                data-testid="finestra-rollback"
              />
            </label>
            <div className="flex flex-wrap gap-2">
              <button
                className="btn btn-primary touch-44"
                disabled={save.isPending || !start || !end || !rollback.trim()}
                data-testid="salva-finestra"
              >
                {t("change.plan.save")}
              </button>
              <button type="button" className="btn touch-44" onClick={() => setOpen(false)}>
                {t("change.plan.cancel")}
              </button>
            </div>
            <ErrorNote error={save.error} />
          </form>
        )
      ) : (
        <p className="m-0 max-w-3xl text-[13px]" data-testid="finestra-chi">
          {c.plan_blocked === "phase"
            ? t("change.plan.closed")
            : who
              ? t("change.plan.whoCan", { who })
              : t("change.plan.nobody")}
        </p>
      )}
    </section>
  );
}
