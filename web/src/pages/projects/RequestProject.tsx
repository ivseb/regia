// Sulla richiesta, nella Sintesi e nel Piano: i suoi progetti, «Crea il progetto» se è approvata e non ne ha, «Crea un
// altro progetto» se ne ha già uno. Budget e interventi restano sul primo: quelli aggiuntivi hanno piano e conti propri.
// Prima di crearlo si sceglie il PM (predefinito: quello della richiesta, altrimenti chi crea) e, se la
// richiesta non lo ha, il referente di business (facoltativo).
import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api";
import { projectKeys, projectsApi, type RequestProjectRef } from "../../api/projectsApi";
import { rolesApi, type RequestProjectInput } from "../../api/rolesApi";
import { EntitySelect } from "../../components/select";
import { useMe } from "../../shell";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { Trans } from "../../i18n/Trans";
import { useT } from "../../i18n/react";

/** summary: in testa alla Sintesi, dove chi arriva sulla richiesta approvata trova i progetti senza cercare la scheda «Piano». */
export function RequestProjectBanner({ refKey, summary = false }: { refKey: string; summary?: boolean }) {
  const t = useT();
  const nav = useNavigate();
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: projectKeys.ofRequest(refKey),
    queryFn: () => projectsApi.ofRequest(refKey),
    retry: false,
  });
  // La chiave nasce con il modulo: se la risposta si perde, riprovare ritrova lo stesso progetto invece di farne due.
  const [form, setForm] = useState<{ additionalKey?: string } | null>(null);
  const create = useSingleSubmission({
    mutationFn: (input: RequestProjectInput) => rolesApi.projectFromRequest(refKey, input),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: projectKeys.ofRequest(refKey) });
      qc.invalidateQueries({ queryKey: projectKeys.list });
      setForm(null);
      nav({ to: "/e/$key", params: { key: r.project.key }, search: { tab: "plan" } });
    },
  });
  if (q.error || !q.data) return null;
  const { projects, approved, can_create, can_add } = q.data;
  if (!projects.length && !can_create) {
    return approved || summary ? null : (
      <p className="m-0 mb-3 text-[12.5px] text-muted">{t("projects.request.notYet")}</p>
    );
  }
  return (
    <div className="mb-3 flex flex-col gap-3">
      {projects.map((project, i) =>
        summary || project.cancelled ? (
          <BornProject key={project.id} project={project} first={i === 0} />
        ) : (
          <PlannedProject key={project.id} project={project} only={projects.length === 1} />
        ),
      )}
      {(can_create || can_add) && (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          {form ? (
            <CreateForm
              refKey={refKey}
              additionalKey={form.additionalKey}
              pending={create.isPending}
              onCancel={() => {
                setForm(null);
                create.reset();
              }}
              onCreate={(input) => create.mutate(input)}
            />
          ) : (
            <>
              <button
                type="button"
                className={can_add ? "btn" : "btn btn-primary"}
                onClick={() => setForm(can_add ? { additionalKey: crypto.randomUUID() } : {})}
              >
                {t(can_add ? "projects.request.add" : "projects.request.create")}
              </button>
              <span className="text-[12.5px] text-muted">
                {t(can_add ? "projects.request.addHint" : "projects.request.createHint")}
              </span>
            </>
          )}
          <ErrorNote error={create.error} />
        </div>
      )}
    </div>
  );
}

/** Nel Piano della richiesta: il progetto e il collegamento al suo piano. */
function PlannedProject({ project, only }: { project: RequestProjectRef; only: boolean }) {
  const t = useT();
  return (
    <div
      className="flex flex-wrap items-center gap-x-4 gap-y-1 border-l-2 border-accent pl-3"
      data-testid="progetto-della-richiesta"
    >
      <p className="m-0">
        <Trans
          k={only ? "projects.request.is" : "projects.request.linked"}
          slots={{
            key: <span className="font-mono text-[12px] font-semibold">{project.key}</span>,
            title: project.title,
          }}
        />
      </p>
      <Link
        to="/e/$key"
        params={{ key: project.key }}
        search={{ tab: "plan" }}
        className="touch-44 inline-flex items-center text-accent underline"
      >
        {t("projects.request.open")}
      </Link>
    </div>
  );
}

/** «È nato il progetto PRJ-6 · Apri il progetto»; in evidenza solo il primo. */
function BornProject({ project, first }: { project: RequestProjectRef; first: boolean }) {
  const t = useT();
  // Annullato: non è più un progetto che porta avanti la richiesta. Una riga lo dice, senza il pulsante in evidenza.
  if (project.cancelled) {
    return (
      <p className="m-0 max-w-3xl text-[13px] text-muted" data-testid="progetto-annullato">
        {t("projects.requestProject.cancelled.born", { key: project.key })}{" "}
        <Link to="/e/$key" params={{ key: project.key }} className="text-accent underline">
          {t("projects.requestProject.openProject")}
        </Link>
      </p>
    );
  }
  return (
    <section
      aria-label={t("projects.requestProject.born", { key: project.key })}
      className="flex max-w-3xl flex-wrap items-center gap-x-4 gap-y-2 border-l-[3px] border-accent bg-sel/40 px-3 py-2"
      data-testid="progetto-nato"
    >
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="font-semibold">{t("projects.requestProject.born", { key: project.key })}</span>
        <span className="text-[12.5px] break-words text-muted">{project.title}</span>
      </span>
      <Link
        to="/e/$key"
        params={{ key: project.key }}
        className={`btn touch-44 no-underline ${first ? "btn-primary" : ""}`}
      >
        {t("projects.requestProject.openProject")}
      </Link>
    </section>
  );
}

/** Il PM e il referente di business del nuovo progetto; per un progetto in più anche il titolo. */
function CreateForm({
  refKey,
  additionalKey,
  pending,
  onCancel,
  onCreate,
}: {
  refKey: string;
  additionalKey?: string;
  pending: boolean;
  onCancel: () => void;
  onCreate: (input: RequestProjectInput) => void;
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
  const [title, setTitle] = useState("");
  const pmValue = pm || reqPM?.member_id || meId;
  const formTitle = t(additionalKey ? "projects.request.add" : "roles.create.title");
  return (
    <form
      className="flex w-full max-w-xl flex-col gap-3 py-1"
      aria-label={formTitle}
      data-testid="crea-progetto"
      onSubmit={(e) => {
        e.preventDefault();
        onCreate({
          manager_id: pmValue || undefined,
          business_owner_id: reqBO ? undefined : bo || undefined,
          additional_project_key: additionalKey,
          title: additionalKey ? title.trim() : undefined,
        });
      }}
    >
      <span className="font-semibold">{formTitle}</span>
      {additionalKey && (
        <label className="flex flex-col gap-1">
          <span className="label">{t("projects.request.additionalTitle")}</span>
          <input className="field" value={title} onChange={(e) => setTitle(e.target.value)} maxLength={500} required />
        </label>
      )}
      <label className="flex flex-col gap-1">
        <span className="label">{t("roles.create.pm")}</span>
        <EntitySelect
          kind="member"
          value={pmValue}
          hints={reqPM?.member_id ? { [reqPM.member_id]: reqPM.name } : undefined}
          aria-label={t("roles.create.pm")}
          onChange={(v: string) => setPm(v)}
        />
        <span className="text-[12px] text-muted">{t("roles.create.pmHelp")}</span>
      </label>
      <div className="flex flex-col gap-1">
        <span className="label">{t("roles.create.bo")}</span>
        {reqBO ? (
          <span className="text-[13px]">{t("roles.create.boInherited", { name: reqBO.name })}</span>
        ) : (
          <>
            <EntitySelect
              kind="member"
              value={bo}
              noneLabel={t("roles.create.boNone")}
              aria-label={t("roles.create.bo")}
              onChange={(v: string) => setBo(v)}
            />
            <span className="text-[12px] text-muted">{t("roles.create.boHelp")}</span>
          </>
        )}
      </div>
      <span className="flex gap-2">
        <button className="btn btn-primary" disabled={pending || !pmValue || (!!additionalKey && !title.trim())}>
          {pending ? t("projects.request.creating") : t("roles.create.confirm")}
        </button>
        <button type="button" className="btn" disabled={pending} onClick={onCancel}>
          {t("roles.create.cancel")}
        </button>
      </span>
    </form>
  );
}
