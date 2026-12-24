// Configurazione → Inizia da qui: una pagina sola. La prima volta chiede come si vuole lavorare; da lì in poi mostra un solo
// elenco di passi, con il prossimo in evidenza. Lo stato lo calcola il server da ciò che c'è davvero.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { setupApi, type SetupPreview } from "../../api/setupApi";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { PageHeader } from "../../shell";
import { SetupApplied } from "./SetupApplied";
import { SetupList } from "./SetupList";
import { SetupStart } from "./SetupStart";

/** start: la domanda iniziale; applied: che cosa ha portato; list: l'elenco. Senza indicazione decide lo stato. */
export type SetupTab = "start" | "applied" | "list";

export function AvvioPage({ tab }: { tab?: SetupTab }) {
  const t = useT();
  const state = useQuery({ queryKey: ["avvio"], queryFn: setupApi.state });
  // Appena applicata la scelta lo stato passa all'elenco: il riepilogo di ciò che si è preparato resta finché non si va avanti.
  const [applied, setApplied] = useState<SetupPreview | null>(null);
  const view = tab ?? (state.data?.fresh || applied ? "start" : "list");
  return (
    <>
      <PageHeader path={t("settings.avvio.path")} title={t("settings.avvio.title")} aiuto={t("settings.avvio.intro")} />
      <div className="flex max-w-[860px] flex-col gap-5 px-4 pb-12 md:px-7">
        {state.isPending && <Loading />}
        <ErrorNote error={state.error} />
        {state.data && view === "start" && (
          <SetupStart fresh={state.data.fresh} result={applied} onApplied={setApplied} />
        )}
        {state.data && view === "list" && <SetupList state={state.data} />}
        {view === "applied" && (
          <>
            <div className="flex flex-wrap gap-3">
              <Link to="/settings/setup" search={{ tab: "list" }} className="btn no-underline">
                {t("settings.avvio.backToSteps")}
              </Link>
              <Link to="/settings/setup" search={{ tab: "start" }} className="btn no-underline">
                {t("settings.avvio.start.add")}
              </Link>
            </div>
            <SetupApplied />
          </>
        )}
      </div>
    </>
  );
}
