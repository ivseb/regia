import { useState, type FormEvent } from "react";
import { OwnerUnitField, useOwnerUnit } from "../../components/OwnerUnitField";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { call } from "../../api";
import { projectKeys, projectsApi } from "../../api/projectsApi";
import { plandocApi } from "../../api/docplanApi";
import { useMe } from "../../shell";
import { useT } from "../../i18n/react";
import { Select } from "../../components/select";
import { ErrorNote, useSingleSubmission } from "../../components/ui";

type Match = { status: string; key?: string; title?: string };

export function AlreadyStarted() {
  const tenant = useMe().data?.active_tenant?.tenant_id;
  const qc = useQueryClient();
  const nav = useNavigate();
  const t = useT();
  const [values, set] = useState({ title: "", origin: "", summary: "", phase: "" });
  const [result, show] = useState<Match>();
  const unit = useOwnerUnit();
  const phases = useQuery({
    queryKey: ["brief-phases", tenant, null],
    queryFn: async () => {
      const [settings, templates] = await Promise.all([projectsApi.settings(), plandocApi.templates()]);
      return (
        templates.items.find((m) => !m.archived && m.key === settings.default_template)?.phases.map((p) => p.name) ?? []
      );
    },
  });
  const ready = !!values.title.trim() && !!values.origin.trim() && !!values.summary.trim();
  const save = useSingleSubmission({
    mutationFn: () =>
      call<Match>("POST", "/projects/brief", {
        tenant,
        unit_id: unit.unitId,
        mode: result?.status === "new" ? "save" : "check",
        document: {
          ...values,
          kind: "other",
          sources: [
            { id: 1, text: values.origin.trim() },
            { id: 2, text: values.title.trim() },
            { id: 3, text: values.summary.trim() },
          ],
          requirements: [],
          systems: [],
          questions: [],
        },
      }),
    onSuccess: async (reply) => {
      if (reply.status === "saved" && reply.key) {
        await qc.invalidateQueries({ queryKey: projectKeys.list });
        await nav({ to: "/e/$key", params: { key: reply.key } });
      } else show(reply);
    },
  });
  const update = (k: keyof typeof values, value: string) => {
    show(undefined);
    set({ ...values, [k]: value });
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ready && !save.isPending && (!result || result.status === "new")) save.mutate();
  };
  return (
    <form
      data-testid="project-resume"
      className="flex max-w-[660px] flex-col gap-4 px-4 py-4 md:px-7"
      onSubmit={submit}
    >
      <p className="m-0">{t("requestPaths.start")}</p>
      <fieldset disabled={save.isPending} className="m-0 flex min-w-0 flex-col gap-4 border-0 p-0">
        <label className="flex flex-col gap-1">
          {t("projects.new.name")}
          <input
            className="field"
            required
            maxLength={150}
            value={values.title}
            onChange={(e) => update("title", e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          {t("requestPaths.ref")}
          <input
            className="field"
            required
            maxLength={96}
            value={values.origin}
            onChange={(e) => update("origin", e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          {t("requestPaths.phase")}
          <Select className="field" value={values.phase} onChange={(e) => update("phase", e.target.value)}>
            <option value="">{t("requestPaths.choose")}</option>
            {phases.data?.map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </Select>
        </label>
        <ErrorNote error={phases.error} />
        <label className="flex flex-col gap-1">
          {t("requestPaths.description")}
          <textarea
            className="field min-h-28"
            required
            maxLength={600}
            value={values.summary}
            onChange={(e) => update("summary", e.target.value)}
          />
        </label>
        <OwnerUnitField unit={unit} />
      </fieldset>
      {result && (
        <p className="m-0 border-l-2 border-accent pl-3" role="status">
          {t(
            result.status === "new" ? "requestPaths.fresh" : result.key ? "requestPaths.found" : "requestPaths.unknown",
          )}
          {result.key && (
            <>
              {" "}
              <Link to="/e/$key" params={{ key: result.key }}>
                {result.key} · {result.title}
              </Link>
            </>
          )}
        </p>
      )}
      <ErrorNote error={save.error} />
      {(!result || result.status === "new") && (
        <button className="btn btn-primary self-start" disabled={!ready || save.isPending}>
          {t(result ? "requestPaths.create" : "requestPaths.check")}
        </button>
      )}
    </form>
  );
}
