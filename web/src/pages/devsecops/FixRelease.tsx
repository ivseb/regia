// Correggere un rilascio già uscito (server: devsecops/release_void.go):
//   - «Collega un change» / «Cambia il change»: per chi gestisce i rilasci, quando la pipeline non ha indicato il
//     change o ne ha indicato uno sbagliato. Le decisioni del gate già prese non cambiano, e il testo lo dice;
//   - «Annulla questa registrazione»: solo per un rilascio registrato a mano, con il motivo; il piano torna
//     «pianificato». Chiede conferma in pagina.
import { useState, type FormEvent } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { rilasciApi, type ReleaseDetail } from "../../releasesApi";
import { EntitySelect } from "../../select";
import { ErrorNote, useInvioUnico } from "../../ui";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { ChangeField } from "./ChangeField";

function useRefresh() {
  const qc = useQueryClient();
  return () => {
    for (const k of ["release", "releases", "pannelli", "devsecops", "certification", "change", "change-calendar"])
      void qc.invalidateQueries({ queryKey: [k] });
  };
}

/** Il comando e il modulo per collegare o cambiare il change. `has`: il rilascio ne ha già uno. */
export function CollegaChange({
  releaseId,
  has,
  current,
  className = "",
}: {
  releaseId: string;
  has: boolean;
  current?: string;
  className?: string;
}) {
  const t = useT();
  const refresh = useRefresh();
  const [open, setOpen] = useState(false);
  const [change, setChange] = useState("");
  const [request, setRequest] = useState("");
  const save = useInvioUnico({
    mutationFn: () =>
      rilasciApi.setReleaseChange(releaseId, { change: change.trim() || undefined, request: request || undefined }),
    onSuccess: () => {
      setOpen(false);
      setChange("");
      setRequest("");
      refresh();
    },
  });
  if (!open)
    return (
      <button
        type="button"
        className={`touch-44 self-start text-[12.5px] text-accent underline ${className}`}
        onClick={() => setOpen(true)}
        data-testid="collega-change-rilascio"
      >
        {t(has ? "releases.correggi.cambia" : "releases.correggi.collega")}
      </button>
    );
  const ready = change.trim() !== "" || request !== "";
  return (
    <form
      className={`flex w-full max-w-2xl flex-col gap-3 border border-hair bg-bg p-3 ${className}`}
      aria-label={t(has ? "releases.correggi.titoloCambia" : "releases.correggi.titoloCollega")}
      data-testid="form-collega-change"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        if (ready) save.mutate();
      }}
    >
      <p className="m-0 font-semibold">
        {t(has ? "releases.correggi.titoloCambia" : "releases.correggi.titoloCollega")}
      </p>
      {current && <p className="m-0 text-[13px]">{t("releases.correggi.adesso", { change: current })}</p>}
      <ChangeField value={change} onChange={setChange} />
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{t("releases.correggi.richiesta")}</span>
        <EntitySelect
          kind="element"
          types={["business_request"]}
          memory="change-richiesta"
          value={request}
          onChange={setRequest}
          noneLabel={t("releases.manage.piano.nessuna")}
          placeholder={t("selectors.change.cerca")}
        />
      </label>
      <p className="m-0 text-[12.5px] text-muted">{t("releases.correggi.nota")}</p>
      <div className="flex flex-wrap items-center gap-2">
        <button
          className="btn btn-primary touch-44"
          disabled={!ready || save.isPending}
          data-testid="conferma-collega-change"
        >
          {t("releases.correggi.conferma")}
        </button>
        <button type="button" className="btn touch-44" onClick={() => setOpen(false)}>
          {t("releases.correggi.annulla")}
        </button>
        {!ready && <span className="text-[12.5px] text-muted">{t("releases.correggi.serveChange")}</span>}
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}

/** «Annulla questa registrazione»: solo per i rilasci registrati a mano. */
export function AnnullaRegistrazione({ d, id }: { d: ReleaseDetail; id: string }) {
  const t = useT();
  const refresh = useRefresh();
  const navigate = useNavigate();
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState("");
  const m = useMutation({
    mutationFn: () => rilasciApi.voidRelease(id, reason.trim()),
    onSuccess: (res) => {
      refresh();
      void navigate({ to: "/releases/$id", params: { id: res.plan?.id ?? res.release.id } });
    },
  });
  if (!d.can_void) return null;
  if (!open)
    return (
      <button
        type="button"
        className="touch-44 self-start text-[12.5px] text-muted underline"
        onClick={() => setOpen(true)}
        data-testid="annulla-registrazione"
      >
        {t("releases.annullaReg.apri")}
      </button>
    );
  return (
    <div
      role="alertdialog"
      aria-labelledby="annulla-reg-titolo"
      className="flex max-w-2xl flex-col gap-2 border-l-[3px] border-flag pl-3"
      data-testid="conferma-annulla-registrazione"
    >
      <p id="annulla-reg-titolo" className="m-0 font-semibold">
        {t("releases.annullaReg.titolo")}
      </p>
      <p className="m-0 text-[13px] text-muted">{t("releases.annullaReg.testo")}</p>
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{t("releases.annullaReg.motivo")}</span>
        <input
          className="field"
          maxLength={1000}
          required
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          data-testid="motivo-annulla-registrazione"
        />
      </label>
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary touch-44"
          disabled={!reason.trim() || m.isPending}
          onClick={() => m.mutate()}
          data-testid="conferma-annulla-registrazione-si"
        >
          {t("releases.annullaReg.conferma")}
        </button>
        <button type="button" className="btn touch-44" onClick={() => setOpen(false)}>
          {t("releases.annullaReg.no")}
        </button>
      </div>
      <ErrorNote error={m.error} />
    </div>
  );
}

/** Per un rilascio annullato: chi, quando e perché. */
export function RegistrazioneAnnullata({ d }: { d: ReleaseDetail }) {
  const t = useT();
  const v = d.release.voided;
  if (!v) return null;
  return (
    <p
      className="m-0 max-w-3xl border-l-[3px] border-flag pl-3 text-[13.5px] font-semibold"
      data-testid="registrazione-annullata"
    >
      {t("releases.annullaReg.fatta", { nome: v.by ?? "—", quando: fmtDateTime(v.at), motivo: v.reason })}
    </p>
  );
}
