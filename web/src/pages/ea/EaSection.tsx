// Architettura nel dettaglio di un asset logico e di una capability: capability sostenute, legami nei due versi e
// dipendenti. L'applicazione ha la sua pagina (application/).
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMe } from "../../shell";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { canWriteEA, eaApi, type C4Level, type Profile, type Relation } from "../../api/eaApi";
import { attrLabel } from "./DependenciesPage";
import { useT } from "../../i18n/react";
import { Trans } from "../../i18n/Trans";
import { ContinuityBlock } from "../continuity/ContinuityBlock";

export function EaSection({ refKey }: { refKey: string }) {
  const p = useQuery({ queryKey: ["ea", "profile", refKey], queryFn: () => eaApi.profile(refKey) });
  if (p.error) return null; // l'elemento non è un nodo del grafo (o l'architettura non è visibile)
  if (!p.data) return null;
  return <ProfileView profile={p.data} />;
}

function ProfileView({ profile }: { profile: Profile }) {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canWrite = canWriteEA(perms);
  const qc = useQueryClient();
  const n = profile.node;
  const isAsset = n.type === "logical_asset";
  // Le applicazioni di un asset le elenca già la sua composizione (AssetComposition.tsx).
  const composed = (r: Relation) => isAsset && (r.type === "composed_of" || r.type === "uses");
  const out = profile.relations.filter((r) => r.source_id === n.id && !composed(r));
  const inc = profile.relations.filter((r) => r.target_id === n.id);
  const schema = new Map(profile.relation_types.map((t) => [t.key, t.attrs_schema?.fields ?? []]));
  const nav = useNavigate();
  const c4 = useMutation({
    mutationFn: (level: C4Level) => eaApi.generateC4(n.id, level),
    onSuccess: (d) => {
      qc.invalidateQueries({ queryKey: ["ea", "diagrams"] });
      nav({ to: "/architecture/diagrams/$id", params: { id: d.id } });
    },
  });
  const remove = useMutation({
    mutationFn: (id: string) => eaApi.deleteRelation(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["ea"] }),
  });
  const row = (r: Relation, other: "target" | "source") => {
    const key = other === "target" ? r.target_key : r.source_key;
    const name = other === "target" ? r.target_name : r.source_name;
    const verb =
      other === "target"
        ? r.type_name
        : (profile.relation_types.find((t) => t.key === r.type)?.inward_name ?? r.type_name);
    const attrs = (schema.get(r.type) ?? []).map((f) => attrLabel(f, r.attrs[f.key])).filter(Boolean);
    return (
      <li key={r.id} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5 text-[12.5px]">
        <span className="text-muted">{verb}</span>
        <Link to="/e/$key" params={{ key: key }} className="font-medium text-fg no-underline hover:underline">
          {name}
        </Link>
        {attrs.length > 0 && <span className="text-muted">· {attrs.join(" · ")}</span>}
        {canWrite && r.category === "dependency" && (
          <button
            className="ml-auto text-[12px] text-muted underline hover:text-danger"
            onClick={() => remove.mutate(r.id)}
          >
            {t("ea.sections.delete")}
          </button>
        )}
      </li>
    );
  };
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle
        aside={
          <span className="flex gap-3 text-[12px]">
            {!isAsset && (
              <Link to="/architecture/map" search={{ node: n.key }} className="text-accent underline">
                {t("ea.sections.onMap")}
              </Link>
            )}
            <a className="text-accent underline" href={eaApi.impactCsvUrl(n.key, "dependents")} download>
              {t("ea.sections.impactCsv")}
            </a>
          </span>
        }
      >
        {t("ea.sections.title")}
      </SectionTitle>
      <p className={`m-0 flex-wrap gap-x-5 gap-y-1 text-[12.5px] ${isAsset ? "hidden" : "flex"}`}>
        <span>
          <Trans
            k="ea.sections.dependents"
            params={{ count: profile.dependents }}
            slots={{ num: <span className="font-mono font-semibold">{profile.dependents}</span> }}
          />
          {profile.direct_dependents !== profile.dependents && (
            <span className="text-muted"> {t("ea.sections.direct", { count: profile.direct_dependents })}</span>
          )}
        </span>
        <span>
          <Trans
            k="ea.sections.dependsOn"
            params={{ count: profile.dependencies }}
            slots={{ num: <span className="font-mono font-semibold">{profile.dependencies}</span> }}
          />
        </span>
      </p>
      {canWrite && isAsset && (
        <div className="flex flex-wrap items-center gap-2">
          <span className="label">{t("ea.sections.c4")}</span>
          <button className="btn" disabled={c4.isPending} onClick={() => c4.mutate("context")}>
            {t("ea.sections.genContext")}
          </button>
          <button className="btn" disabled={c4.isPending} onClick={() => c4.mutate("component")}>
            {t("ea.sections.genComponent")}
          </button>
          <ErrorNote error={c4.error} />
        </div>
      )}
      {profile.capabilities.length > 0 && (
        <p className="m-0 text-[12.5px]">
          <span className="text-muted">{t("ea.sections.capabilities")}</span>
          {profile.capabilities.map((c, i) => (
            <span key={c.id}>
              {i > 0 && ", "}
              <Link
                to="/e/$key"
                params={{ key: c.key }}
                className="text-fg underline decoration-hair underline-offset-2 hover:text-accent"
                title={c.path.join(" / ")}
              >
                {c.name}
              </Link>
            </span>
          ))}
        </p>
      )}
      {out.length > 0 && <ul className="m-0 flex list-none flex-col p-0">{out.map((r) => row(r, "target"))}</ul>}
      {inc.length > 0 && <ul className="m-0 flex list-none flex-col p-0">{inc.map((r) => row(r, "source"))}</ul>}
      <ErrorNote error={remove.error} />
      {n.type === "capability" && <ContinuityBlock kind="capability" refKey={n.key} />}
    </section>
  );
}
