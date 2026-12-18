// Sulla scheda «Piano» della richiesta: il suo progetto, oppure «Crea il progetto» se è approvata.
// Prima di crearlo si sceglie il PM (predefinito: quello della richiesta, altrimenti chi crea) e, se la
// richiesta non lo ha, il referente di business (facoltativo): verifica di usabilità, N1.
import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { projectKeys, projectsApi } from "../../projectsApi";
import { ruoliApi } from "../../ruoliApi";
import { EntitySelect } from "../../select";
import { useMe } from "../../shell";
import { ErrorNote, useInvioUnico } from "../../ui";
import { Trans } from "../../i18n/Trans";
import { useT } from "../../i18n/react";

export function RequestProjectBanner({ refKey }: { refKey: string }) {
  const t = useT();
  const nav = useNavigate();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: projectKeys.ofRequest(refKey), queryFn: () => projectsApi.ofRequest(refKey) });
  const [asking, setAsking] = useState(false);
  const create = useInvioUnico({
    mutationFn: (roles: { manager_id?: string; business_owner_id?: string }) =>
      ruoliApi.projectFromRequest(refKey, roles),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: projectKeys.ofRequest(refKey) });
      qc.invalidateQueries({ queryKey: projectKeys.list });
      nav({ to: "/e/$key", params: { key: r.project.key }, search: { scheda: "piano" } });
    },
  });
  if (q.error || !q.data) return null;
  const { project, approved } = q.data;
  if (project && q.data.cancelled) return <RequestProjectBorn refKey={refKey} />;
  if (project) {
    return (
      <div
        className="mb-3 flex flex-wrap items-center gap-x-4 gap-y-1 border-l-2 border-accent pl-3"
        data-testid="progetto-della-richiesta"
      >
        <p className="m-0">
          <Trans
            k="progetti.request.is"
            slots={{
              key: <span className="font-mono text-[12px] font-semibold">{project.key}</span>,
              title: project.title,
            }}
          />
        </p>
        <Link
          to="/e/$key"
          params={{ key: project.key }}
          search={{ scheda: "piano" }}
          className="touch-44 inline-flex items-center text-accent underline"
        >
          {t("progetti.request.open")}
        </Link>
      </div>
    );
  }
  if (approved) {
    return (
      <div className="mb-3 flex flex-wrap items-center gap-3 border-l-2 border-accent pl-3">
        {asking ? (
          <CreateForm
            refKey={refKey}
            pending={create.isPending}
            onCancel={() => setAsking(false)}
            onCreate={(roles) => create.mutate(roles)}
          />
        ) : (
          <>
            <button type="button" className="btn btn-primary" onClick={() => setAsking(true)}>
              {t("progetti.request.create")}
            </button>
            <span className="text-[12.5px] text-muted">{t("progetti.request.createHint")}</span>
          </>
        )}
        <ErrorNote error={create.error} />
      </div>
    );
  }
  return <p className="m-0 mb-3 text-[12.5px] text-muted">{t("progetti.request.notYet")}</p>;
}

/**
 * In testa alla Sintesi della richiesta: «È nato il progetto PRJ-6 · Apri il progetto». Chi arriva sulla richiesta
 * approvata (PM, PMO) trova il progetto senza cercare la scheda «Piano». Niente se il progetto non c'è.
 */
export function RequestProjectBorn({ refKey }: { refKey: string }) {
  const t = useT();
  const q = useQuery({
    queryKey: projectKeys.ofRequest(refKey),
    queryFn: () => projectsApi.ofRequest(refKey),
    retry: false,
  });
  const project = q.data?.project;
  if (!project) return null;
  // Annullato: non è più il progetto che porta avanti la richiesta. Una riga lo dice, senza il pulsante in evidenza.
  if (q.data?.cancelled) {
    return (
      <p className="m-0 max-w-3xl text-[13px] text-muted" data-testid="progetto-annullato">
        {t("ondata.annullato.born", { key: project.key })}{" "}
        <Link to="/e/$key" params={{ key: project.key }} className="text-accent underline">
          {t("ondata.compiti.c.request.openProject")}
        </Link>
      </p>
    );
  }
  return (
    <section
      aria-label={t("ondata.compiti.c.request.born", { key: project.key })}
      className="flex max-w-3xl flex-wrap items-center gap-x-4 gap-y-2 border-l-[3px] border-accent bg-sel/40 px-3 py-2"
      data-testid="progetto-nato"
    >
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="font-semibold">{t("ondata.compiti.c.request.born", { key: project.key })}</span>
        <span className="text-[12.5px] break-words text-muted">{project.title}</span>
      </span>
      <Link to="/e/$key" params={{ key: project.key }} className="btn btn-primary touch-44 no-underline">
        {t("ondata.compiti.c.request.openProject")}
      </Link>
    </section>
  );
}

/** Il PM e il referente di business del nuovo progetto. */
function CreateForm({
  refKey,
  pending,
  onCancel,
  onCreate,
}: {
  refKey: string;
  pending: boolean;
  onCancel: () => void;
  onCreate: (r: { manager_id?: string; business_owner_id?: string }) => void;
}) {
  const t = useT();
  const me = useMe();
  const meId = me.data?.active_tenant?.member_id ?? "";
  const detail = useQuery({ queryKey: ["element", refKey], queryFn: () => api.element(refKey) });
  const sh = detail.data?.stakeholders ?? [];
  const reqPM = sh.find((s) => s.role === "project_manager" && s.member_id);
  const reqBO = sh.find((s) => s.role === "business_owner");
  const [pm, setPm] = useState("");
  const [bo, setBo] = useState("");
  const pmValue = pm || reqPM?.member_id || meId;
  return (
    <form
      className="flex w-full max-w-xl flex-col gap-3 py-1"
      aria-label={t("ruoli.create.title")}
      data-testid="crea-progetto"
      onSubmit={(e) => {
        e.preventDefault();
        onCreate({ manager_id: pmValue || undefined, business_owner_id: reqBO ? undefined : bo || undefined });
      }}
    >
      <span className="font-semibold">{t("ruoli.create.title")}</span>
      <label className="flex flex-col gap-1">
        <span className="label">{t("ruoli.create.pm")}</span>
        <EntitySelect
          kind="member"
          value={pmValue}
          hints={reqPM?.member_id ? { [reqPM.member_id]: reqPM.name } : undefined}
          aria-label={t("ruoli.create.pm")}
          onChange={(v: string) => setPm(v)}
        />
        <span className="text-[12px] text-muted">{t("ruoli.create.pmHelp")}</span>
      </label>
      <div className="flex flex-col gap-1">
        <span className="label">{t("ruoli.create.bo")}</span>
        {reqBO ? (
          <span className="text-[13px]">{t("ruoli.create.boInherited", { name: reqBO.name })}</span>
        ) : (
          <>
            <EntitySelect
              kind="member"
              value={bo}
              noneLabel={t("ruoli.create.boNone")}
              aria-label={t("ruoli.create.bo")}
              onChange={(v: string) => setBo(v)}
            />
            <span className="text-[12px] text-muted">{t("ruoli.create.boHelp")}</span>
          </>
        )}
      </div>
      <span className="flex gap-2">
        <button className="btn btn-primary" disabled={pending || !pmValue}>
          {pending ? t("progetti.request.creating") : t("ruoli.create.confirm")}
        </button>
        <button type="button" className="btn" onClick={onCancel}>
          {t("ruoli.create.cancel")}
        </button>
      </span>
    </form>
  );
}
