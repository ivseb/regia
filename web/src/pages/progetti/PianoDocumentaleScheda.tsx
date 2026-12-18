// Piano documentale nella scheda «Documenti» del progetto: i documenti che il piano richiede a questo progetto, con
// stato, fase, autore e approvatori (facoltativi), il pulsante «Segna completo» per chi scrive un documento senza
// approvatore, il ricalcolo, l'avviso se il processo scelto dal campo non ha potuto spostare il progetto e i link al
// fascicolo e alla stampa di ogni documento. Non compare se il piano non ha righe.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, SectionTitle, date } from "../../ui";
import { EntitySelect } from "../../select";
import { projectKeys, projectsApi } from "../../projectsApi";
import { useT } from "../../i18n/react";
import { pianodocApi, type PlanItem } from "../../pianodocApi";
import { PrenotaProssima } from "../agenda/AgendaElemento";

export function PianoDocumentaleScheda({ refKey }: { refKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["pianodoc", "project", refKey],
    queryFn: () => pianodocApi.forProject(refKey),
    retry: false,
  });
  const refresh = (v: unknown) => {
    qc.setQueryData(["pianodoc", "project", refKey], v);
    qc.invalidateQueries({ queryKey: ["kb", "documents", refKey] });
  };
  // L5: la scadenza di un documento è la fine prevista della sua fase (le date del piano).
  const plan = useQuery({
    queryKey: projectKeys.plan(refKey),
    queryFn: () => projectsApi.plan(refKey),
    retry: false,
    staleTime: 30_000,
  });
  const phaseEnd = new Map((plan.data?.phases ?? []).map((p) => [p.id, p.end]));
  const [nudged, setNudged] = useState<Record<string, string>>({});
  const remind = useMutation({
    mutationFn: (x: PlanItem) => pianodocApi.remind(x.id).then((r) => ({ ...r, who: x.author })),
    onSuccess: (r, x) => {
      refresh(r.view);
      setNudged((m) => ({ ...m, [x.id]: r.already ? "already" : r.sent > 0 ? "sent" : "none" }));
    },
  });
  const complete = useMutation({ mutationFn: (id: string) => pianodocApi.complete(id), onSuccess: refresh });
  const recalc = useMutation({ mutationFn: () => pianodocApi.recalc(refKey), onSuccess: refresh });
  const v = q.data;
  if (!v || (!v.has_rows && !v.variant_notice)) return null;
  const label = (x: PlanItem) =>
    x.status === "cancelled"
      ? t("pianodoc.status.cancelled")
      : x.status === "accepted"
        ? x.has_approver
          ? t("pianodoc.status.approved")
          : t("pianodoc.status.completed")
        : x.status === "delivered"
          ? t("pianodoc.status.review")
          : t("pianodoc.status.pending");
  return (
    <section
      className="flex min-w-0 flex-col gap-3"
      data-testid="piano-documentale"
      aria-label={t("pianodoc.scheda.title")}
    >
      <SectionTitle
        aside={
          <span className="font-mono text-[11.5px] text-muted tabular">
            {v.required - v.missing}/{v.required}
          </span>
        }
      >
        {t("pianodoc.scheda.title")}
      </SectionTitle>
      {v.variant_notice && (
        <p className="m-0 max-w-2xl text-[13px]" role="status" data-testid="piano-variante-avviso">
          {t(v.variant_notice.reason === "finished" ? "pianodoc.variant.finished" : "pianodoc.variant.noPhase", {
            process: v.variant_notice.wanted,
            phase: v.variant_notice.phase,
          })}
        </p>
      )}
      {v.no_space && <p className="m-0 max-w-2xl text-[13px] text-muted">{t("pianodoc.scheda.noSpace")}</p>}
      {v.has_rows && (
        <p className="m-0 max-w-2xl text-[13px] text-muted">
          {t(v.missing > 0 ? "pianodoc.scheda.missing" : "pianodoc.scheda.allDone", { count: v.missing })}
        </p>
      )}
      <ErrorNote error={complete.error ?? recalc.error ?? remind.error} />
      <ul className="m-0 flex list-none flex-col p-0">
        {v.items.map((x) => (
          <li
            key={x.id}
            className="flex flex-wrap items-baseline gap-x-4 gap-y-1 border-b border-hair py-2"
            data-testid="piano-documento"
          >
            <span className="flex min-w-48 flex-1 flex-col">
              <span className="font-semibold">
                {x.page_key ? (
                  <Link to="/documenti/$key" params={{ key: x.page_key }} className="text-accent underline">
                    {x.name}
                  </Link>
                ) : (
                  x.name
                )}
              </span>
              <span className="text-[12px] text-muted">
                {[
                  x.phase,
                  x.author && t("pianodoc.scheda.author", { name: x.author }),
                  x.has_approver
                    ? t("pianodoc.scheda.approvers", { names: x.approvers.join(", ") || "—" })
                    : t("pianodoc.scheda.noApprover"),
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </span>
              <Due x={x} end={x.phase_id ? (phaseEnd.get(x.phase_id) ?? null) : null} />
              {x.no_longer_required && (
                <span className="text-[12px] text-muted">{t("pianodoc.scheda.notRequired")}</span>
              )}
              {/* Il documento lo scrive o lo approva un organo: la sua prossima finestra si prenota qui (P14). */}
              {x.status !== "accepted" &&
                x.status !== "cancelled" &&
                [x.author, ...x.approvers]
                  .filter(Boolean)
                  .map((n) => <PrenotaProssima key={n} refKey={refKey} organo={n} />)}
            </span>
            <span className="text-[12.5px]">{label(x)}</span>
            {x.can_remind && (
              <span className="flex flex-col items-start gap-0.5">
                <button
                  type="button"
                  className="btn touch-44"
                  disabled={remind.isPending || x.reminded}
                  aria-label={t("pianodoc.scheda.remindAria", { name: x.name })}
                  onClick={() => remind.mutate(x)}
                >
                  {t("pianodoc.scheda.remind")}
                </button>
                {(x.reminded || nudged[x.id]) && (
                  <span className="text-[12px] text-muted" role="status">
                    {t(nudged[x.id] === "none" ? "pianodoc.scheda.remindedNone" : "pianodoc.scheda.reminded", {
                      who: x.author || "—",
                    })}
                  </span>
                )}
              </span>
            )}
            {x.can_change_author && <ChangeAuthor x={x} onDone={refresh} />}
            {x.can_complete && (
              <button
                type="button"
                className="btn touch-44"
                disabled={complete.isPending}
                onClick={() => complete.mutate(x.id)}
              >
                {t("pianodoc.scheda.complete")}
              </button>
            )}
            {x.page_key && (x.page_version >= 2 || x.approved_version != null) && (
              <Link
                to="/documenti/stampa/$key"
                params={{ key: x.page_key }}
                className="text-[12.5px] text-accent underline"
              >
                {t("pianodoc.scheda.print")}
              </Link>
            )}
          </li>
        ))}
      </ul>
      <div className="flex flex-wrap gap-3">
        {v.has_rows && (
          <Link to="/progetti/$key/fascicolo" params={{ key: refKey }} className="btn touch-44 no-underline">
            {t("pianodoc.scheda.dossier")}
          </Link>
        )}
        {v.can_recalc && (
          <button type="button" className="btn touch-44" disabled={recalc.isPending} onClick={() => recalc.mutate()}>
            {t("pianodoc.scheda.recalc")}
          </button>
        )}
      </div>
    </section>
  );
}

/** «Cambia autore»: una persona o un gruppo, finché il documento non è approvato. */
function ChangeAuthor({ x, onDone }: { x: PlanItem; onDone: (v: unknown) => void }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [kind, setKind] = useState<"member" | "group">("member");
  const [value, setValue] = useState("");
  const save = useMutation({
    mutationFn: () => pianodocApi.changeAuthor(x.id, kind === "member" ? { member_id: value } : { group_id: value }),
    onSuccess: (v) => {
      onDone(v);
      setOpen(false);
      setValue("");
    },
  });
  if (!open)
    return (
      <button
        type="button"
        className="btn touch-44"
        aria-label={t("pianodoc.autore.openAria", { name: x.name })}
        onClick={() => setOpen(true)}
        data-testid="documento-cambia-autore"
      >
        {t("pianodoc.autore.open")}
      </button>
    );
  return (
    <form
      className="flex basis-full flex-col gap-2 border-l-2 border-accent pl-2.5"
      aria-label={t("pianodoc.autore.title", { name: x.name })}
      onSubmit={(e) => {
        e.preventDefault();
        if (value) save.mutate();
      }}
    >
      <span className="text-[12.5px] font-semibold">{t("pianodoc.autore.title", { name: x.name })}</span>
      <div role="radiogroup" aria-label={t("ruoli.kind")} className="flex gap-3 text-[12.5px]">
        {(["member", "group"] as const).map((k) => (
          <label key={k} className="flex min-h-[44px] items-center gap-1.5 md:min-h-0">
            <input
              type="radio"
              name={`autore-${x.id}`}
              checked={kind === k}
              onChange={() => {
                setKind(k);
                setValue("");
              }}
            />
            {k === "member" ? t("ruoli.person") : t("ruoli.group")}
          </label>
        ))}
      </div>
      <EntitySelect
        kind={kind}
        value={value}
        autoFocus
        className="field w-full sm:w-72"
        aria-label={t(kind === "group" ? "pianodoc.autore.pickGroup" : "pianodoc.autore.pickPerson")}
        onChange={setValue}
      />
      <ErrorNote error={save.error} />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary touch-44" disabled={!value || save.isPending}>
          {t("pianodoc.autore.save")}
        </button>
        <button type="button" className="btn touch-44" onClick={() => setOpen(false)}>
          {t("progetti.governo.confirm.cancel")}
        </button>
      </div>
    </form>
  );
}

/** «Entro quando?»: la fine della fase del documento; se è passata e il documento manca, lo dice. */
function Due({ x, end }: { x: PlanItem; end: string | null }) {
  const t = useT();
  if (x.status === "cancelled" || x.status === "accepted" || !x.phase_id) return null;
  if (!end) return <span className="text-[12px] text-muted">{t("pianodoc.scheda.dueNone")}</span>;
  const late = end < new Date().toISOString().slice(0, 10);
  return (
    <span className={`text-[12px] ${late ? "font-semibold text-flag" : "text-muted"}`} data-testid="documento-scadenza">
      {t(late ? "pianodoc.scheda.dueLate" : "pianodoc.scheda.due", { date: date(end) })}
    </span>
  );
}
