// La pagina iniziale («/»), dalla verifica per compiti: ognuno parte dal proprio lavoro. «Da fare» ha in
// testa «Per Regia sei» con il primo passo e la pagina da cui partire; solo il demand manager parte
// dalle richieste, che sono il suo lavoro. Il revisore parte dal suo spazio, il richiedente dal portale,
// la persona di un fornitore dal portale del fornitore.
// Prima tutti tranne l'auditor arrivavano sull'elenco delle richieste, che a molti non dice niente.
import { useEffect } from "react";
import { useNavigate } from "@tanstack/react-router";
import type { Me } from "./api";
import { dafareApi } from "./dafareApi";
import { isAuditorProfile, moduleOn } from "./modules";
import { useMe } from "./shell";

/** Dove parte la persona; null senza sessione (si mostra l'accesso, poi si torna qui). */
export async function startPath(me: Me | null | undefined): Promise<string | null> {
  if (!me?.active_tenant) return null;
  // Le persone dei fornitori hanno solo il loro portale: nessun'altra API risponde loro.
  if (me.active_tenant.member_type === "supplier") return "/fornitore";
  if (isAuditorProfile(me) && moduleOn(me, "grc")) return "/audit-spazio";
  if (me.active_tenant.member_type === "requester") return "/portale";
  // Senza la domanda accesa (per esempio un'organizzazione di una persona sola) si parte da «Da fare».
  if (!moduleOn(me, "demand")) return "/da-fare";
  const prof = await dafareApi.profile().catch(() => null);
  return prof?.profiles.includes("demand_manager") ? "/richieste" : "/da-fare";
}

/** «/» dopo l'accesso dal modulo: la sessione è nuova, si va alla pagina iniziale della persona. */
export function Partenza() {
  const me = useMe().data;
  const navigate = useNavigate();
  useEffect(() => {
    let live = true;
    void startPath(me).then((to) => {
      if (live && to) void navigate({ to: to as never, replace: true });
    });
    return () => {
      live = false;
    };
  }, [me, navigate]);
  return null;
}
