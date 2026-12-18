// «Nuovo change»: registra un change di esercizio dal calendario dei change e dalla pagina Rilasci
// (server: POST /api/v1/changes, change/create.go). Il server chiede solo il titolo; qui si chiedono anche
// classe, applicazioni e finestra, che sono ciò che serve per pianificare. Alla fine si apre la scheda del change.
// Il comando lo vede solo chi può crearlo: chi scrive gli elementi o pianifica i rilasci (lo stesso del server).
import { useState, type FormEvent } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { changeApi, type ChangeClass } from "../../changeApi";
import { EntitySelect } from "../../select";
import { useMe } from "../../shell";
import { ErrorNote, useSingleSubmission } from "../../ui";
import { useT } from "../../i18n/react";

const CLASSES: ChangeClass[] = ["Normale", "Standard", "Emergenza"];

/** Chi può registrare un change: scrive gli elementi o pianifica i rilasci (change/create.go). */
export function useCanCreateChange(): boolean {
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  return perms.some((p) => p === "*" || p === "element.write" || p === "release.manage");
}

/** Pulsante che apre il riquadro; sul telefono è alto 44 px. */
export function NewChangeButton({ onClick }: { onClick: () => void }) {
  const t = useT();
  return (
    <button type="button" className="btn touch-44" onClick={onClick} data-testid="nuovo-change">
      {t("change.nuovo.apri")}
    </button>
  );
}

const toIso = (local: string) => (local ? new Date(local).toISOString() : undefined);

export function NewChangeDialog({ onClose }: { onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [title, setTitle] = useState("");
  const [cls, setCls] = useState<ChangeClass>("Normale");
  const [apps, setApps] = useState<string[]>([]);
  const [start, setStart] = useState("");
  const [end, setEnd] = useState("");
  const wrongOrder = !!start && !!end && new Date(end) <= new Date(start);
  const half = !!start !== !!end;
  const create = useSingleSubmission({
    mutationFn: () =>
      changeApi.create({
        title: title.trim(),
        class: cls,
        applications: apps,
        window_start: toIso(start),
        window_end: toIso(end),
      }),
    onSuccess: (c) => {
      void qc.invalidateQueries({ queryKey: ["change-calendar"] });
      void qc.invalidateQueries({ queryKey: ["change-register"] });
      void qc.invalidateQueries({ queryKey: ["releases"] });
      void navigate({ to: "/e/$key", params: { key: c.key } });
    },
  });
  const ready = title.trim() !== "" && !wrongOrder && !half;
  return (
    <section
      className="flex max-w-3xl flex-col gap-3 border border-hair bg-bg p-3"
      aria-label={t("change.nuovo.titolo")}
      data-testid="nuovo-change-form"
    >
      <h2 className="m-0 text-[16px] font-bold">{t("change.nuovo.titolo")}</h2>
      <p className="m-0 text-[13px] text-muted">
        {t("change.nuovo.aiuto")} {t("scale.create")}
      </p>
      <form
        className="grid grid-cols-1 gap-3 sm:grid-cols-2"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          if (ready) create.mutate();
        }}
      >
        <label className="flex min-w-0 flex-col gap-1 sm:col-span-2">
          <span className="label">{t("change.nuovo.titoloCampo")}</span>
          <input
            className="field"
            required
            maxLength={300}
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder={t("change.nuovo.titoloEsempio")}
            data-testid="nuovo-change-titolo"
          />
        </label>
        <div className="flex min-w-0 flex-col gap-1" role="group" aria-label={t("change.nuovo.classe")}>
          <span className="label">{t("change.nuovo.classe")}</span>
          <div className="flex flex-wrap gap-2">
            {CLASSES.map((c) => (
              <label
                key={c}
                className="touch-44 flex cursor-pointer items-center gap-2 border border-rule px-3 py-1.5 text-[13px] has-[:checked]:border-accent has-[:checked]:font-semibold"
              >
                <input type="radio" name="classe-change" checked={cls === c} onChange={() => setCls(c)} />
                {t(`change.nuovo.classe.${c}`)}
              </label>
            ))}
          </div>
          <span className="text-[12px] text-muted">{t("change.nuovo.classeAiuto")}</span>
        </div>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("change.nuovo.applicazioni")}</span>
          <EntitySelect
            kind="application"
            multiple
            value={apps}
            onChange={(v) => setApps(v as string[])}
            aria-label={t("change.nuovo.applicazioni")}
          />
          <span className="text-[12px] text-muted">{t("change.nuovo.applicazioniAiuto")}</span>
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("change.nuovo.inizio")}</span>
          <input
            className="field"
            type="datetime-local"
            value={start}
            onChange={(e) => setStart(e.target.value)}
            data-testid="nuovo-change-inizio"
          />
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label">{t("change.nuovo.fine")}</span>
          <input
            className="field"
            type="datetime-local"
            value={end}
            onChange={(e) => setEnd(e.target.value)}
            data-testid="nuovo-change-fine"
          />
        </label>
        <p className="m-0 text-[12px] text-muted sm:col-span-2">
          {wrongOrder ? (
            <span className="text-danger">{t("change.nuovo.ordine")}</span>
          ) : (
            t("change.nuovo.finestraAiuto")
          )}
        </p>
        <div className="flex flex-wrap gap-2 sm:col-span-2">
          <button
            className="btn btn-primary touch-44"
            disabled={!ready || create.isPending}
            data-testid="nuovo-change-crea"
          >
            {create.isPending ? t("change.nuovo.inCorso") : t("change.nuovo.crea")}
          </button>
          <button type="button" className="btn touch-44" onClick={onClose}>
            {t("change.nuovo.annulla")}
          </button>
        </div>
        <div className="sm:col-span-2">
          <ErrorNote error={create.error} />
        </div>
      </form>
    </section>
  );
}
