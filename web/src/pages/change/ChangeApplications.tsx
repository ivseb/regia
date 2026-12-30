// Applicazioni toccate dal change e richiesta collegata, con «Aggiungi» e «Togli» per chi può modificare il
// change (server: PUT /changes/{ref}/applications, change/management.go; la richiesta passa da
// PATCH /devsecops/changes/{numero}). Togliere chiede conferma in pagina. Una sezione senza contenuto e senza
// comandi non si mostra.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { changeApi, type ChangeView } from "../../api/changeApi";
import { EntitySelect } from "../../components/select";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { ChangeRequestLink } from "./ChangeRequestLink";

export function ChangeApplications({ c, refKey }: { c: ChangeView; refKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const apps = c.applications ?? [];
  const canEdit = !!c.can_edit_links;
  const [pick, setPick] = useState("");
  const [removing, setRemoving] = useState<string | null>(null);
  const save = useMutation({
    mutationFn: (b: { add?: string[]; remove?: string[] }) => changeApi.saveApplications(refKey, b),
    onSuccess: (v) => {
      qc.setQueryData(["change", refKey], v);
      void qc.invalidateQueries({ queryKey: ["element", refKey] });
      void qc.invalidateQueries({ queryKey: ["change-calendar"] });
      for (const key of ["change-register", "inbox", "cab-file"]) void qc.invalidateQueries({ queryKey: [key] });
      setPick("");
      setRemoving(null);
    },
  });
  const closed = !canEdit && ["Chiuso", "Respinto", "Annullato", "Rollback eseguito"].includes(c.state);
  const showRequest = !!c.request || !!c.can_link_request;
  if (apps.length === 0 && !canEdit && !showRequest) return null;
  const target = apps.find((a) => a.key === removing);
  return (
    <section className="flex flex-col gap-2" aria-label={t("change.apps.titolo")} data-testid="change-applicazioni">
      {(apps.length > 0 || canEdit) && <SectionTitle>{t("change.apps.titolo")}</SectionTitle>}
      {canEdit && c.scope?.revision && !c.scope.review && (c.authorization || c.state === "In autorizzazione") ? (
        <p className="m-0 text-flag text-sm">{t("scale.scope.warn")}</p>
      ) : null}
      {/* Che non ce n'è nessuna, e che cosa comporta, lo dice il perimetro nella guida in testata. */}
      {apps.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
          {apps.map((a) => (
            <li key={a.key} className="flex flex-wrap items-center gap-x-3 gap-y-1" data-testid="change-applicazione">
              <Link
                to="/e/$key"
                params={{ key: a.key }}
                className="touch-44 max-md:inline-flex max-md:items-center font-mono"
              >
                {a.code || a.key}
              </Link>
              <span className="min-w-0 break-words">{a.title}</span>
              {canEdit && removing !== a.key && (
                <button
                  type="button"
                  className="touch-44 text-[12.5px] text-muted underline"
                  aria-label={t("change.apps.dropSpacing", { name: a.title })}
                  onClick={() => setRemoving(a.key)}
                >
                  {t("change.apps.drop")}
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      {target && (
        <div
          role="alertdialog"
          aria-labelledby="togli-app-titolo"
          className="flex max-w-2xl flex-col gap-2 border-l-[3px] border-flag pl-3"
          data-testid="conferma-togli-applicazione"
        >
          <p id="togli-app-titolo" className="m-0 font-semibold">
            {t("change.apps.confirmTitle", { name: target.title })}
          </p>
          <p className="m-0 text-[13px] text-muted">{t("change.apps.confirmText")}</p>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn btn-primary touch-44"
              disabled={save.isPending}
              onClick={() => save.mutate({ remove: [target.key] })}
            >
              {t("change.apps.confirmYes")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setRemoving(null)}>
              {t("change.apps.annulla")}
            </button>
          </div>
        </div>
      )}
      {canEdit && (
        <label className="flex max-w-md flex-col gap-1">
          <span className="label">{t("change.apps.add")}</span>
          <EntitySelect
            kind="application"
            value={pick}
            onChange={(v) => {
              setPick(v as string);
              if (v) save.mutate({ add: [v as string] });
            }}
            placeholder={t("change.apps.cerca")}
            aria-label={t("change.apps.add")}
          />
        </label>
      )}
      {closed && apps.length > 0 && <p className="m-0 text-[12.5px] text-muted">{t("change.apps.chiuso")}</p>}
      <ErrorNote error={save.error} />
      {showRequest && (
        <div className="flex flex-col gap-1 pt-1" data-testid="change-richiesta">
          <span className="label">{t("change.richiesta.titolo")}</span>
          <ChangeRequestLink
            number={c.number}
            request={c.request ? { key: c.request.key, title: c.request.title } : null}
            canLink={!!c.can_link_request}
            emptyText=""
            className="text-[13px]"
          />
        </div>
      )}
    </section>
  );
}
