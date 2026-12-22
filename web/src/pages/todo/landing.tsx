// La pagina iniziale («/»), dalla verifica per compiti: tutti partono da «Da fare». Lì c'è in
// testa «Per Regia sei» con il primo passo e la pagina da cui partire; le richieste del demand manager
// sono a un clic. Il revisore parte dal suo spazio, il richiedente dal portale,
// la persona di un fornitore dal portale del fornitore.
// Prima tutti tranne l'auditor arrivavano sull'elenco delle richieste, che a molti non dice niente.
import { useEffect } from "react";
import { useNavigate } from "@tanstack/react-router";
import type { Me } from "../../api";
import { isAuditorProfile, moduleOn } from "../../modules";
import { useMe } from "../../shell";

/** Dove parte la persona; null senza sessione (si mostra l'accesso, poi si torna qui). */
export async function startPath(me: Me | null | undefined): Promise<string | null> {
  if (!me?.active_tenant) return null;
  // Le persone dei fornitori hanno solo il loro portale: nessun'altra API risponde loro.
  if (me.active_tenant.member_type === "supplier") return "/supplier";
  if (isAuditorProfile(me) && moduleOn(me, "grc")) return "/audit-space";
  if (me.active_tenant.member_type === "requester") return "/portal";
  // Tutti partono da «Da fare», anche chi gestisce le richieste: la stessa pagina iniziale per ogni ruolo.
  return "/todo";
}

/** «/» dopo l'accesso dal modulo: la sessione è nuova, si va alla pagina iniziale della persona. */
export function Landing() {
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
