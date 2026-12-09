// Piano documentale nella scheda «Documenti» del progetto: i documenti che il piano richiede a questo progetto, con
// stato, fase, autore e approvatori (facoltativi), il pulsante «Segna completo» per chi scrive un documento senza
// approvatore, il ricalcolo, l'avviso se il processo scelto dal campo non ha potuto spostare il progetto e i link al
// fascicolo e alla stampa di ogni documento. Non compare se il piano non ha righe.
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, SectionTitle } from "../../ui";
import { useT } from "../../i18n/react";
import { pianodocApi, type PlanItem } from "../../pianodocApi";

export function PianoDocumentaleScheda({ refKey }: { refKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["pianodoc", "project", refKey], queryFn: () => pianodocApi.forProject(refKey), retry: false });
  const refresh = (v: unknown) => {
    qc.setQueryData(["pianodoc", "project", refKey], v);
    qc.invalidateQueries({ queryKey: ["kb", "documents", refKey] });
  };
  const complete = useMutation({ mutationFn: (id: string) => pianodocApi.complete(id), onSuccess: refresh });
  const recalc = useMutation({ mutationFn: () => pianodocApi.recalc(refKey), onSuccess: refresh });
  const v = q.data;
  if (!v || (!v.has_rows && !v.variant_notice)) return null;
  const label = (x: PlanItem) =>
    x.status === "cancelled" ? t("pianodoc.status.cancelled")
    : x.status === "accepted" ? (x.has_approver ? t("pianodoc.status.approved") : t("pianodoc.status.completed"))
    : x.status === "delivered" ? t("pianodoc.status.review") : t("pianodoc.status.pending");
  return (
    <section className="flex min-w-0 flex-col gap-3" data-testid="piano-documentale" aria-label={t("pianodoc.scheda.title")}>
      <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{v.required - v.missing}/{v.required}</span>}>{t("pianodoc.scheda.title")}</SectionTitle>
      {v.variant_notice && (
        <p className="m-0 max-w-2xl text-[13px]" role="status" data-testid="piano-variante-avviso">
          {t(v.variant_notice.reason === "finished" ? "pianodoc.variant.finished" : "pianodoc.variant.noPhase", { process: v.variant_notice.wanted, phase: v.variant_notice.phase })}
        </p>
      )}
      {v.no_space && <p className="m-0 max-w-2xl text-[13px] text-muted">{t("pianodoc.scheda.noSpace")}</p>}
      {v.has_rows && <p className="m-0 max-w-2xl text-[13px] text-muted">{t(v.missing > 0 ? "pianodoc.scheda.missing" : "pianodoc.scheda.allDone", { count: v.missing })}</p>}
      <ErrorNote error={complete.error ?? recalc.error} />
      <ul className="m-0 flex list-none flex-col p-0">
        {v.items.map((x) => (
          <li key={x.id} className="flex flex-wrap items-baseline gap-x-4 gap-y-1 border-b border-hair py-2" data-testid="piano-documento">
            <span className="flex min-w-48 flex-1 flex-col">
              <span className="font-semibold">
                {x.page_key ? <Link to="/documenti/$key" params={{ key: x.page_key }} className="text-fg no-underline hover:text-accent">{x.name}</Link> : x.name}
              </span>
              <span className="text-[12px] text-muted">
                {[x.phase, x.author && t("pianodoc.scheda.author", { name: x.author }),
                  x.has_approver ? t("pianodoc.scheda.approvers", { names: x.approvers.join(", ") || "—" }) : t("pianodoc.scheda.noApprover")].filter(Boolean).join(" · ")}
              </span>
              {x.no_longer_required && <span className="text-[12px] text-muted">{t("pianodoc.scheda.notRequired")}</span>}
            </span>
            <span className="text-[12.5px]">{label(x)}</span>
            {x.can_complete && (
              <button type="button" className="btn touch-44" disabled={complete.isPending} onClick={() => complete.mutate(x.id)}>{t("pianodoc.scheda.complete")}</button>
            )}
            {x.page_key && <Link to="/documenti/stampa/$key" params={{ key: x.page_key }} className="text-[12.5px] text-accent underline">{t("pianodoc.scheda.print")}</Link>}
          </li>
        ))}
      </ul>
      <div className="flex flex-wrap gap-3">
        {v.has_rows && <Link to="/progetti/$key/fascicolo" params={{ key: refKey }} className="btn touch-44 no-underline">{t("pianodoc.scheda.dossier")}</Link>}
        {v.can_recalc && <button type="button" className="btn touch-44" disabled={recalc.isPending} onClick={() => recalc.mutate()}>{t("pianodoc.scheda.recalc")}</button>}
      </div>
    </section>
  );
}
