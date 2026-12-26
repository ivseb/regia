import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { kb } from "../../api/knowledgeApi";
import { fieldsApi } from "../../api/fieldsApi";
import { EntitySelect } from "../../components/select";
import { ErrorNote, useSingleSubmission, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";

// «Documenti collegati» nel dettaglio di ogni elemento (piano, passo 19): le pagine che lo
// documentano (relazione «documenta») o lo citano nel testo, che chi guarda può leggere.

/** card: nella pagina di un'applicazione è una sezione come le altre, non un gruppo da aprire. */
export function LinkedDocuments({ refKey, open, card }: { refKey: string; open: boolean; card?: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const docs = useQuery({
    queryKey: ["kb", "documents", refKey],
    queryFn: () => kb.documents(refKey),
    staleTime: 30_000,
  });
  // I collegamenti dell'elemento dicono se chi guarda può collegare pagine e con quale relazione si tolgono.
  const links = useQuery({ queryKey: ["links", refKey], queryFn: () => fieldsApi.links(refKey) });
  const items = docs.data?.items ?? [];
  const canAdd =
    !!links.data?.can_add && !!links.data.add_types.some((x) => x.key === "documents" && x.direction === "in");
  const [adding, setAdding] = useState(false);
  const [touched, setTouched] = useState(false); // dopo «Aggiungi» la sezione resta aperta, anche col primo documento
  const [page, setPage] = useState("");
  const refresh = (data?: unknown) => {
    if (data) qc.setQueryData(["links", refKey], data);
    qc.invalidateQueries({ queryKey: ["links"] });
    qc.invalidateQueries({ queryKey: ["kb", "documents"] });
    qc.invalidateQueries({ queryKey: ["activity"] });
    qc.invalidateQueries({ queryKey: ["element"] });
  };
  const add = useSingleSubmission({
    mutationFn: () => fieldsApi.addLink(refKey, { type: "documents", direction: "in", target: page }),
    onSuccess: (data) => {
      refresh(data);
      setPage("");
      setAdding(false);
    },
  });
  const remove = useSingleSubmission({
    mutationFn: (relationId: string) => fieldsApi.removeLink(refKey, relationId),
    onSuccess: (data) => refresh(data),
  });
  // Senza documenti la sezione c'è solo per chi può collegarne uno.
  if (docs.data && items.length === 0 && !canAdd) return null;
  const relationOf = (key: string) =>
    links.data?.relations.find((r) => r.relation_key === "documents" && r.key === key && r.can_remove)?.relation_id;
  const content = (
    <div className="flex flex-col gap-1 pt-2">
      <ErrorNote error={docs.error} />
      {adding && (
        <form
          className="flex flex-col gap-2 rounded border border-hair p-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (page) add.mutate();
          }}
        >
          <div className="flex flex-col gap-1 text-[12.5px] text-muted">
            <span>{t("links.docs.page")}</span>
            <EntitySelect
              kind="element"
              types={["page"]}
              aria-label={t("links.docs.page")}
              placeholder={t("links.docs.placeholder")}
              filter={(o) => !items.some((d) => o.label.startsWith(`${d.key} `))}
              value={page}
              onChange={setPage}
            />
          </div>
          <ErrorNote error={add.error} />
          <div className="flex gap-2">
            <button type="submit" className="btn btn-primary min-h-[44px] sm:min-h-0" disabled={!page || add.isPending}>
              {t("links.submit")}
            </button>
            <button
              type="button"
              className="btn min-h-[44px] sm:min-h-0"
              onClick={() => {
                setAdding(false);
                setPage("");
              }}
            >
              {t("links.cancel")}
            </button>
          </div>
        </form>
      )}
      {items.map((d) => {
        const rel = d.via === "link" ? relationOf(d.key) : undefined;
        const row = (
          <div key={d.key} className="min-w-0 flex-1">
            <Link
              to="/documents/$key"
              params={{ key: d.key }}
              className="flex min-w-0 flex-col py-0.5 text-[13px] text-fg no-underline hover:text-accent"
            >
              <span className="min-w-0 break-words">{d.title}</span>
              <span className="text-[11.5px] text-muted">
                <span className="font-mono">{d.key}</span> · {d.space_name} ·{" "}
                {d.via === "link"
                  ? t("knowledge.sections.documents")
                  : d.via === "snapshot"
                    ? t("sandbox.history")
                    : t("knowledge.sections.cited")}
                {d.controlled && d.state
                  ? ` · ${d.state}${d.approved_version ? ` (${t("knowledge.sections.inForce", { version: d.approved_version })})` : ""}`
                  : ""}
              </span>
            </Link>
            {d.points?.length ? (
              <div data-testid="document-points" className="flex flex-col items-start gap-1">
                {d.points[0]?.changed && <strong className="text-[13px] text-flag">{t("sandbox.changed")}</strong>}
                {d.points.slice(0, 1).map((p) => (
                  <Link
                    className="text-[13px]"
                    key={p.at}
                    to="/documents/$key"
                    params={{ key: d.key }}
                    search={{ view: "history", v: p.revision }}
                  >
                    {t(p.decision ? "sandbox.decision" : "sandbox.link", {
                      n: p.revision,
                      at: new Date(p.at).toLocaleString(),
                    })}
                  </Link>
                ))}
                {d.points.length > 1 && (
                  <details>
                    <summary className="cursor-pointer text-[13px]">
                      {t("sandbox.previous", { n: d.points.length - 1 })}
                    </summary>
                    {d.points.slice(1).map((p, i) => (
                      <Link
                        className="block py-1 text-[13px]"
                        key={i}
                        to="/documents/$key"
                        params={{ key: d.key }}
                        search={{ view: "history", v: p.revision }}
                      >
                        {t(p.decision ? "sandbox.decision" : "sandbox.link", {
                          n: p.revision,
                          at: new Date(p.at).toLocaleString(),
                        })}
                      </Link>
                    ))}
                  </details>
                )}
              </div>
            ) : null}
          </div>
        );
        if (!rel) return row;
        return (
          <div key={d.key} className="flex items-start gap-2">
            <div className="min-w-0 flex-1">{row}</div>
            <button
              type="button"
              className="flex min-h-[44px] shrink-0 items-center text-[12px] text-accent underline sm:min-h-0 sm:py-0.5"
              aria-label={t("links.docs.removeAria", { key: d.key })}
              disabled={remove.isPending}
              onClick={() => remove.mutate(rel)}
            >
              {t("links.remove")}
            </button>
          </div>
        );
      })}
      <ErrorNote error={remove.error} />
      {/* Fuori dal titolo della sezione: un pulsante dentro <summary> non si raggiunge con le tecnologie assistive. */}
      {canAdd && !adding && (
        <button
          type="button"
          className="touch-44 self-start text-[12.5px] text-accent underline"
          onClick={() => {
            setAdding(true);
            setTouched(true);
          }}
        >
          {t("links.add")}
        </button>
      )}
    </div>
  );
  if (card)
    return (
      <section
        className="flex min-w-0 flex-col gap-1"
        aria-label={t("ea.application.docs")}
        data-testid="application-docs"
      >
        <SectionTitle>{t("ea.application.docs")}</SectionTitle>
        {docs.data && items.length === 0 && <p className="m-0 text-muted">{t("ea.application.noDocs")}</p>}
        {content}
      </section>
    );
  return (
    <details open={open || (!!docs.data && items.length === 0) || touched} className="group flex flex-col">
      <summary className="flex cursor-pointer list-none items-baseline justify-between max-md:min-h-11 max-md:items-center border-b-2 border-rule pb-1.5 [&::-webkit-details-marker]:hidden">
        <span className="label m-0">
          <span aria-hidden="true" className="mr-1.5 inline-block w-2 text-muted group-open:rotate-90">
            ›
          </span>
          {t("knowledge.sections.title")}
        </span>
        <span className="font-mono text-[11.5px] text-muted tabular">{items.length || ""}</span>
      </summary>
      {content}
    </details>
  );
}
