// «Modelli comuni dei documenti» (quinta ondata di correzioni di usabilità): i modelli di pagina che
// valgono in tutti gli spazi. Li gestisce l'amministratore e chi è responsabile dell'area
// «Documenti», che prima non aveva una strada: non amministra nessuno spazio, quindi non vedeva le
// impostazioni dove stavano. Si apre dalla pagina Impostazioni.
import { useQuery } from "@tanstack/react-query";
import { kb } from "../knowledgeApi";
import { PageHeader } from "../shell";
import { useT } from "../i18n/react";
import { TemplatesSection } from "./Knowledge";

export function ModelliComuniPage() {
  const t = useT();
  const q = useQuery({ queryKey: ["kb", "templates", "common"], queryFn: kb.commonTemplates });
  return (
    <>
      <PageHeader path={t("usabilita.c5.modelli.path")} title={t("usabilita.c5.modelli.title")} />
      <div className="flex max-w-[920px] min-w-0 flex-col gap-4 px-4 pb-10 md:px-7">
        <p className="m-0 max-w-3xl text-[13px] text-muted">{t("usabilita.c5.modelli.intro")}</p>
        <TemplatesSection spaceKey={null} items={q.data?.items ?? []} canCreate={!q.error} error={q.error} />
      </div>
    </>
  );
}
