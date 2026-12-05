// Impostazioni dell'architettura: ciò che le pagine di lavoro usano ma che si configura di rado.
// Tipi di relazione fra gli elementi, catalogo delle tecnologie, soglie dell'analisi.
import { useQuery } from "@tanstack/react-query";
import { useMe } from "../../shell";
import { ErrorNote } from "../../ui";
import { canWriteEA, eaApi } from "../../eaApi";
import { EaPage } from "./tabs";
import { RelationTypes } from "./DependenciesPage";
import { SettingsForm, Technologies } from "./RationalizationPage";
import { useT } from "../../i18n/react";

export function SettingsPage() {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canWrite = canWriteEA(perms);
  const types = useQuery({
    queryKey: ["ea", "relation-types"],
    queryFn: eaApi.relationTypes,
    enabled: canWrite,
  });
  const settings = useQuery({
    queryKey: ["ea", "settings"],
    queryFn: eaApi.settings,
    enabled: canWrite,
  });
  return (
    <EaPage active="impostazioni" title={t("altro.eaordine.impostazioni")}>
      {!canWrite ? (
        <p
          className="m-0 max-w-3xl text-muted"
          data-testid="impostazioni-senza-permesso"
        >
          {t("altro.eaordine.impostazioniPermesso")}
        </p>
      ) : (
        <>
          <p className="m-0 max-w-3xl text-muted">
            {t("altro.eaordine.impostazioniIntro")}
          </p>
          <ErrorNote error={types.error ?? settings.error} />
          <RelationTypes types={types.data?.items ?? []} canWrite />
          <Technologies canWrite />
          {settings.data && <SettingsForm settings={settings.data} />}
        </>
      )}
    </EaPage>
  );
}
