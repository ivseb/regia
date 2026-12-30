// Scheda «Documenti» del progetto (simulazione Voltaria): le pagine di documentazione collegate al
// progetto (la stessa relazione dei «Documenti collegati»), «Scrivi la scheda di progetto» (pagina dal
// modello, già collegata) e «Collega una pagina esistente». Chi non scrive in nessuno spazio
// legge e basta; se porta avanti il progetto gli si dice che cosa manca.
import { ProjectBriefHistory } from "./ProjectBriefHistory";
import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { kb } from "../../api/knowledgeApi";
import { projectKeys, projectsApi } from "../../api/projectsApi";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { DocumentPlanTab } from "./DocumentPlanTab";
import { plandocApi } from "../../api/docplanApi";

export function ProjectDocuments({ refKey }: { refKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const docs = useQuery({ queryKey: ["kb", "documents", refKey], queryFn: () => kb.documents(refKey) });
  const spaces = useQuery({ queryKey: ["kb", "spaces"], queryFn: kb.spaces, staleTime: 30_000 });
  const [choosing, setChoosing] = useState(false);
  const [space, setSpace] = useState("");
  const [linking, setLinking] = useState(false);
  const [pick, setPick] = useState("");
  const writable = (spaces.data?.items ?? []).filter((s) => s.rights.write);
  // Un documento del piano si mostra una volta sola, con lo stato del piano: qui restano le pagine
  // che il piano non conosce. La query è quella della scheda del piano, che sta sopra.
  const plan = useQuery({
    queryKey: ["docplan", "project", refKey],
    queryFn: () => plandocApi.forProject(refKey),
    retry: false,
  });
  const inPlan = new Set((plan.data?.items ?? []).map((x) => x.page_key).filter(Boolean));
  const items = (docs.data?.items ?? []).filter((d) => !inPlan.has(d.key));
  // A chi porta avanti il progetto ma non scrive in nessuno spazio si dice che cosa manca; a chi legge soltanto no.
  const overview = useQuery({ queryKey: projectKeys.overview(refKey), queryFn: () => projectsApi.overview(refKey) });
  const stuck = writable.length === 0 && !!overview.data?.can_edit;
  const shown = items.length > 0 || writable.length > 0;

  const create = useSingleSubmission({
    mutationFn: (key: string) => projectsApi.documentationSheet(refKey, key),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["kb", "documents", refKey] });
      void navigate({ to: "/documents/$key", params: { key: r.page.key } });
    },
  });
  const link = useMutation({
    mutationFn: (page: string) => kb.link(page, refKey),
    onSuccess: () => {
      setPick("");
      setLinking(false);
      qc.invalidateQueries({ queryKey: ["kb", "documents", refKey] });
    },
  });

  if (docs.isPending || spaces.isPending) return <Loading className="text-muted" />;

  const writeSheet = () => {
    if (writable.length === 1) create.mutate(writable[0].key);
    else setChoosing((c) => !c);
  };
  const actions =
    writable.length > 0 ? (
      <div className="flex flex-wrap items-start gap-2">
        <button
          type="button"
          className="btn btn-primary touch-44"
          aria-expanded={writable.length > 1 ? choosing : undefined}
          disabled={create.isPending}
          onClick={writeSheet}
        >
          {t("projects.documenti.write")}
        </button>
        <button type="button" className="btn touch-44" aria-expanded={linking} onClick={() => setLinking((l) => !l)}>
          {t("projects.documenti.link")}
        </button>
      </div>
    ) : null;

  return (
    <section
      className="flex min-w-0 flex-col gap-4"
      data-testid="progetto-documenti"
      aria-label={t("projects.documenti.title")}
    >
      <ProjectBriefHistory refKey={refKey} />
      <DocumentPlanTab refKey={refKey} />
      {(shown || stuck) && (
        <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{items.length || ""}</span>}>
          {t("projects.documenti.title")}
        </SectionTitle>
      )}
      {shown && <p className="m-0 max-w-2xl text-[13px] text-muted">{t("projects.documenti.intro")}</p>}
      {actions}
      {choosing && writable.length > 1 && (
        <form
          aria-label={t("projects.documenti.write")}
          className="flex max-w-md flex-col gap-2 border-l-2 border-hair pl-3"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate(space || writable[0].key);
          }}
        >
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label">{t("projects.documenti.space")}</span>
            <Select className="field" value={space || writable[0].key} onChange={(e) => setSpace(e.target.value)}>
              {writable.map((s) => (
                <option key={s.key} value={s.key}>
                  {s.name}
                </option>
              ))}
            </Select>
          </label>
          <p className="m-0 text-[12px] text-muted">{t("projects.documenti.writeHelp")}</p>
          <div>
            <button className="btn btn-primary touch-44" disabled={create.isPending}>
              {t("projects.documenti.writeGo")}
            </button>
          </div>
        </form>
      )}
      {linking && (
        <div className="flex max-w-[560px] flex-col gap-1">
          <span className="label">{t("projects.documenti.linkField")}</span>
          <EntitySelect
            kind="element"
            types={["page"]}
            aria-label={t("projects.documenti.linkField")}
            value={pick}
            placeholder={t("projects.documenti.linkPlaceholder")}
            filter={(o) => !items.some((d) => d.key === o.value || d.title === o.label)}
            onChange={(id) => {
              setPick(id);
              if (id) link.mutate(id);
            }}
          />
        </div>
      )}
      <ErrorNote error={docs.error ?? spaces.error ?? create.error ?? link.error} />
      {!shown && !stuck && !docs.error && !plan.isPending && !plan.data?.has_rows && (
        <p className="m-0 text-muted">{t("projects.documenti.emptyTitle")}</p>
      )}
      {items.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0" data-testid="progetto-documenti-elenco">
          {items.map((d) => (
            <li key={d.key} className="border-b border-hair py-2">
              <Link
                to="/documents/$key"
                params={{ key: d.key }}
                className="flex min-w-0 flex-col gap-0.5 text-fg no-underline hover:text-accent"
              >
                <span className="min-w-0 break-words font-semibold">{d.title}</span>
                <span className="text-[12px] text-muted">
                  <span className="font-mono">{d.key}</span> · {d.space_name} ·{" "}
                  {t("projects.documenti.updated", { date: date(d.updated_at) })}
                  {d.via === "ref" ? ` · ${t("knowledge.sections.cited")}` : ""}
                  {d.controlled && d.state ? ` · ${d.state}` : ""}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
      {stuck && (
        <p className="m-0 max-w-2xl text-[12.5px] text-muted" data-testid="progetto-documenti-senza-spazio">
          {(spaces.data?.items.length ?? 0) === 0 ? t("projects.documenti.noSpace") : t("projects.documenti.noWrite")}{" "}
          <Link to="/documents" className="text-accent underline">
            {t("projects.documenti.goDocs")}
          </Link>
        </p>
      )}
    </section>
  );
}
