// Portare avanti un rilascio pianificato (docs/rilasci.md; server: devsecops/plans_manual.go):
//   - «Prossimo passo»: una frase su che cosa manca, chi lo fa e con quale pulsante;
//   - la modifica sul posto (versione, change o richiesta, data) finché il rilascio è pianificato;
//   - la registrazione a mano, dove non c'è una pipeline: data e ora, motivo obbligatorio, gate dell'ambiente;
//   - la scritta «dichiarato a mano da … il …: motivo», usata qui, nell'elenco e nella certificazione.
import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { grantorNames, rilasciApi, type ReleaseDetail } from "../releasesApi";
import { changeLabel } from "../releaseNotes";
import type { ManualDecl } from "../devsecopsApi";
import { EntitySelect, Select } from "../select";
import { ErrorNote, date } from "../ui";
import { ChangeField } from "./devsecops/ChangeField";
import { ReleaseWindowFields } from "./devsecops/ReleaseWindowFields";
import { localToIso, toLocal } from "./devsecops/ReleaseWindow";
import { useT } from "../i18n/react";
import { fmtDateTime } from "../i18n/format";
import { nomeAmbiente } from "../environments";

/** «Dichiarato a mano da … il …: motivo». */
export function ManualNote({
  m,
  className = "",
  testId = "dichiarato-a-mano",
}: {
  m: ManualDecl;
  className?: string;
  testId?: string;
}) {
  const t = useT();
  return (
    <span className={className} data-testid={testId}>
      {t("rilasci.pianificato.a_mano", { nome: m.by ?? "—", quando: fmtDateTime(m.at), motivo: m.reason })}
    </span>
  );
}

/** Adesso, nel formato di <input type="datetime-local"> (ora locale). */
function nowLocal(): string {
  const d = new Date();
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}`;
}

type Panel = "" | "modifica" | "registra";

/**
 * Il riquadro «Prossimo passo» in cima alla pagina, con il modulo che apre: la modifica (per scegliere il
 * change) o la registrazione a mano.
 */
export function NextStepBox({ d, id }: { d: ReleaseDetail; id: string }) {
  const t = useT();
  const [panel, setPanel] = useState<Panel>("");
  const n = d.next;
  const p = d.plan;
  if (!n || !p) return null;
  const open = p.status === "planned";
  const manager = grantorNames(d.grantors, t("ondata.rilasci.ruolo.amministratore"));
  const who = n.who.join(", ");
  const reference = d.release.change ? changeLabel(d.release.change) : (n.change_number ?? "");
  let text = "";
  switch (n.kind) {
    case "change":
      text = d.can_manage
        ? t("rilasci.pianificato.passo.change")
        : t("rilasci.pianificato.passo.change_altri", { nomi: manager });
      break;
    case "authorize":
      text = n.pending
        ? t("rilasci.pianificato.passo.in_autorizzazione", {
            numero: reference,
            chi: who || t("rilasci.pianificato.passo.chi_approva"),
          })
        : t("rilasci.pianificato.passo.autorizza", {
            numero: reference,
            fase: n.change_state || "—",
            chi: who
              ? t("rilasci.pianificato.passo.chi_change_manager", { nomi: who })
              : t("rilasci.pianificato.passo.il_change_manager"),
            ambiente: nomeAmbiente(p.environment),
          });
      break;
    case "pipeline":
      text = t("rilasci.pianificato.passo.pipeline", { versione: p.version, ambiente: nomeAmbiente(p.environment) });
      break;
    case "certify":
      text = t("rilasci.pianificato.passo.certifica", { numero: reference });
      break;
  }
  return (
    <section
      className="flex flex-col gap-2 border-l-4 border-accent bg-side px-4 py-3"
      aria-label={t("rilasci.pianificato.passo.titolo")}
      data-testid="prossimo-passo"
    >
      <p className="label m-0">{t("rilasci.pianificato.passo.titolo")}</p>
      <p className="m-0 max-w-3xl text-[14px]" data-testid="prossimo-passo-testo" data-passo={n.kind}>
        {text}
      </p>
      {/* il change nato dal piano è vuoto: si dice cosa manca prima di poterlo autorizzare. */}
      {n.kind === "authorize" && !n.pending && (n.missing?.length ?? 0) > 0 && (
        <p className="m-0 max-w-3xl text-[13px]" data-testid="prossimo-passo-manca">
          {t("rilasci.pianificato.passo.manca", {
            cosa: n.missing!.map((m) => t(`rilasci.pianificato.passo.manca.${m}`)).join(" e "),
          })}
        </p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        {n.kind === "change" && open && d.can_manage && (
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => setPanel("modifica")}
            data-testid="scegli-change"
          >
            {t("rilasci.pianificato.passo.scegli_change")}
          </button>
        )}
        {n.kind === "authorize" && n.change_key && (
          <Link
            to="/e/$key"
            params={{ key: n.change_key }}
            className="btn btn-primary no-underline"
            data-testid="apri-change"
          >
            {t("rilasci.pianificato.passo.apri_change", { numero: n.change_key })}
          </Link>
        )}
        {(n.kind === "pipeline" || n.kind === "authorize") && d.declare?.can && (
          <button
            type="button"
            className={n.kind === "pipeline" ? "btn btn-primary" : "btn"}
            onClick={() => setPanel("registra")}
            data-testid="apri-registra"
          >
            {t("rilasci.pianificato.registra.apri")}
          </button>
        )}
        {n.kind === "certify" && n.change_number && (
          <Link
            to="/change/$numero/certificazione"
            params={{ numero: n.change_number }}
            className="btn btn-primary no-underline"
            data-testid="prepara-certificazione"
          >
            {t("rilasci.pianificato.passo.prepara")}
          </Link>
        )}
        {open && d.can_manage && n.kind !== "change" && p.asset == null && panel !== "modifica" && (
          <button type="button" className="btn" onClick={() => setPanel("modifica")} data-testid="modifica-pianificato">
            {t("rilasci.pianificato.modifica.apri")}
          </button>
        )}
      </div>
      {n.kind === "pipeline" && d.declare?.can && panel !== "registra" && (
        <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("rilasci.pianificato.passo.senza_pipeline")}</p>
      )}
      {open && d.declare?.needs_application && (
        <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("rilasci.pianificato.registra.serve_app")}</p>
      )}
      {panel === "modifica" && <EditPlan d={d} id={id} onClose={() => setPanel("")} />}
      {panel === "registra" && <DeclarePlan d={d} id={id} onClose={() => setPanel("")} />}
    </section>
  );
}

/** Modifica sul posto: versione, data, change o richiesta. */
function EditPlan({ d, id, onClose }: { d: ReleaseDetail; id: string; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const p = d.plan!;
  const ch = d.release.change;
  // Se il numero del change è la chiave della richiesta, il change è «la richiesta»: si mostra lì.
  const byRequest = !!ch && ch.request_key === ch.number;
  const [version, setVersion] = useState(p.version);
  const [day, setDay] = useState(p.planned_for ?? "");
  const [change, setChange] = useState(ch && !byRequest ? (ch.element_id ?? ch.number) : "");
  const [request, setRequest] = useState(ch?.request_key ?? "");
  const [winStart, setWinStart] = useState(toLocal(p.window_start));
  const [winEnd, setWinEnd] = useState(toLocal(p.window_end));
  const save = useMutation({
    mutationFn: () =>
      rilasciApi.updatePlan(p.id, {
        version: version.trim(),
        planned_for: day,
        change: change.trim(),
        request,
        window_start: localToIso(winStart),
        window_end: localToIso(winEnd),
      }),
    onSuccess: (res) => {
      qc.setQueryData(["release", id], res);
      void qc.invalidateQueries({ queryKey: ["releases"] });
      void qc.invalidateQueries({ queryKey: ["change"] });
      onClose();
    },
  });
  return (
    <form
      className="mt-1 grid grid-cols-1 gap-3 border border-hair bg-bg p-3 sm:grid-cols-2"
      data-testid="form-modifica-pianificato"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <p className="m-0 text-[12.5px] text-muted sm:col-span-2">{t("rilasci.pianificato.modifica.aiuto")}</p>
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{t("ondata.rilasci.piano.versione")}</span>
        <input
          className="field"
          required
          maxLength={200}
          value={version}
          onChange={(e) => setVersion(e.target.value)}
          data-testid="modifica-versione"
        />
      </label>
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{t("ondata.rilasci.piano.data")}</span>
        <input
          className="field"
          type="date"
          value={day}
          onChange={(e) => setDay(e.target.value)}
          data-testid="modifica-data"
        />
      </label>
      <ReleaseWindowFields
        start={winStart}
        end={winEnd}
        onStart={setWinStart}
        onEnd={setWinEnd}
        testId="modifica-finestra"
      />
      <ChangeField value={change} onChange={setChange} testId="modifica-change" />
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{t("ondata.rilasci.piano.richiesta")}</span>
        <EntitySelect
          kind="element"
          types={["business_request"]}
          memory="change-richiesta"
          value={request}
          onChange={setRequest}
          noneLabel={t("ondata.rilasci.piano.nessuna")}
          placeholder={t("selettori.change.cerca")}
        />
      </label>
      <div className="flex flex-wrap gap-2 sm:col-span-2">
        <button
          className="btn btn-primary"
          disabled={save.isPending || !version.trim() || !winStart !== !winEnd}
          data-testid="salva-pianificato"
        >
          {t("rilasci.pianificato.modifica.salva")}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {t("selettori.annulla")}
        </button>
      </div>
      <div className="sm:col-span-2">
        <ErrorNote error={save.error} />
      </div>
    </form>
  );
}

/** Registrazione a mano: quando è uscita, perché a mano, quale servizio se sono più d'uno. */
function DeclarePlan({ d, id, onClose }: { d: ReleaseDetail; id: string; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const p = d.plan!;
  const info = d.declare!;
  const [at, setAt] = useState(nowLocal);
  const [reason, setReason] = useState("");
  const [service, setService] = useState("");
  const many = !info.service && info.services.length > 1;
  const declare = useMutation({
    mutationFn: () =>
      rilasciApi.declarePlan(p.id, {
        at: at ? new Date(at).toISOString() : undefined,
        reason: reason.trim(),
        service: service || undefined,
      }),
    onSuccess: (res) => {
      qc.setQueryData(["release", id], res);
      void qc.invalidateQueries({ queryKey: ["releases"] });
      void qc.invalidateQueries({ queryKey: ["certification"] });
      void qc.invalidateQueries({ queryKey: ["change"] });
      onClose();
    },
  });
  return (
    <form
      className="mt-1 flex flex-col gap-3 border border-hair bg-bg p-3"
      data-testid="form-registra-a-mano"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        declare.mutate();
      }}
    >
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">
        {t("rilasci.pianificato.registra.aiuto", { versione: p.version, ambiente: nomeAmbiente(p.environment) })}
      </p>
      {info.pipeline && (
        <p
          className="m-0 max-w-3xl border-l-2 border-flag pl-2 text-[13px] text-flag"
          role="note"
          data-testid="avviso-pipeline"
        >
          {t("rilasci.pianificato.registra.avviso_pipeline", {
            count: info.pipeline.releases,
            servizio: info.pipeline.service,
            data: date(info.pipeline.last_at),
          })}
        </p>
      )}
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex min-w-[200px] flex-col gap-1">
          <span className="label">{t("rilasci.pianificato.registra.quando")}</span>
          <input
            className="field"
            type="datetime-local"
            required
            value={at}
            onChange={(e) => setAt(e.target.value)}
            data-testid="registra-quando"
          />
        </label>
        {many && (
          <label className="flex min-w-[200px] flex-col gap-1">
            <span className="label">{t("rilasci.pianificato.registra.servizio")}</span>
            <Select
              className="field"
              required
              value={service}
              onChange={(e) => setService(e.target.value)}
              data-testid="registra-servizio"
            >
              <option value="">{t("rilasci.pianificato.registra.scegli_servizio")}</option>
              {info.services.map((s) => (
                <option key={s} value={s}>
                  {s}
                </option>
              ))}
            </Select>
          </label>
        )}
      </div>
      <label className="flex max-w-3xl flex-col gap-1">
        <span className="label">{t("rilasci.pianificato.registra.motivo")}</span>
        <textarea
          className="field min-h-[64px]"
          required
          maxLength={1000}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          placeholder={t("rilasci.pianificato.registra.motivo_esempio")}
          data-testid="registra-motivo"
        />
      </label>
      <p className="m-0 max-w-3xl text-[12px] text-muted">{t("rilasci.pianificato.registra.gate")}</p>
      <div className="flex flex-wrap gap-2">
        <button
          className="btn btn-primary"
          disabled={declare.isPending || !reason.trim() || !at || (many && !service)}
          data-testid="conferma-registra"
        >
          {declare.isPending ? t("rilasci.pianificato.registra.in_corso") : t("rilasci.pianificato.registra.conferma")}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {t("selettori.annulla")}
        </button>
      </div>
      <ErrorNote error={declare.error} />
    </form>
  );
}
