// «Chi approva» come pagina a sé (/configurazione/chi-approva): tutti gli iter di approvazione in un
// posto, per chi è responsabile di un iter (o delle approvazioni) e non ha la pagina dei processi.
// Chi non può modificare un iter lo vede in sola lettura, con «Lo gestisce: …».
import { PageHeader } from "../../shell";
import { useT } from "../../i18n/react";
import { ChiApprova } from "./ChiApprova";

export function ChiApprovaPage() {
  const t = useT();
  return (
    <>
      <PageHeader path={t("responsabili.chiApprova.path")} title={t("responsabili.chiApprova.title")} />
      <div className="flex flex-col gap-4 px-4 pb-12 md:px-7">
        <p className="m-0 max-w-3xl text-muted">{t("responsabili.chiApprova.intro")}</p>
        <ChiApprova />
      </div>
    </>
  );
}
