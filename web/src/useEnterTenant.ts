import { useNavigate } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "./api";

/** Cambia organizzazione come fa il menu: si azzerano i dati dell'altra e si ricaricano. */
export function useEnterTenant() {
  const qc = useQueryClient();
  const navigate = useNavigate();
  return useMutation({
    mutationFn: (tenantId: string) => api.switchTenant(tenantId),
    onSuccess: (m) => {
      qc.setQueryData(["me"], m);
      qc.resetQueries({ predicate: (q) => !(q.queryKey.length === 1 && q.queryKey[0] === "me") });
      navigate({ to: "/configurazione/prova" as never });
    },
  });
}
