// Lettura e azioni di «Servizi esterni». Un cambiamento si vede subito nell'elenco, nel servizio e nelle applicazioni.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { externalsApi, type External, type ExternalInput, type StepInput } from "../../api/externalsApi";
import { useMe } from "../../shell";
import { moduleOn, pathVisible } from "../../modules";
import { reads } from "../../lib/reads";

const KEY = "external-services";

export const useExternals = (application?: string, enabled = true) =>
  useQuery({
    queryKey: [KEY, application ?? ""],
    queryFn: () => externalsApi.list(application),
    enabled,
    retry: false,
  });

export function useExternalActions(id: string) {
  const qc = useQueryClient();
  const done = () => qc.invalidateQueries({ queryKey: [KEY] });
  return {
    save: useMutation({
      mutationFn: (body: ExternalInput): Promise<External> =>
        id ? externalsApi.update(id, body) : externalsApi.create(body),
      onSuccess: done,
    }),
    step: useMutation({ mutationFn: (body: StepInput) => externalsApi.step(id, body), onSuccess: done }),
    use: useMutation({
      mutationFn: (v: { application: string; uses: boolean }) => externalsApi.use(id, v.application, v.uses),
      onSuccess: done,
    }),
  };
}

/** La sezione c'è finché serve a uno dei due moduli; l'area da cui si apre è Architettura, se è accesa. */
export function useExternalsPlace() {
  const me = useMe().data;
  return { shown: pathVisible(me, "/external-services"), architecture: moduleOn(me, "architecture") };
}

/** La scheda di un'applicazione: quella della sicurezza se si può aprire, altrimenti quella del catalogo. */
export function useApplicationPath(): (key: string) => string {
  const me = useMe().data;
  const secure = pathVisible(me, "/devsecops/applications") && reads(me?.active_tenant?.permissions ?? [], "vuln.read");
  return (key) => (secure ? `/devsecops/applications/${key}` : `/e/${key}`);
}
