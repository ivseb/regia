// La pagina iniziale («/»): chi ha una vista per la sua attività (richieste, progetti, rilasci, sicurezza) parte da
// lì, gli altri da «Da fare», che ha in testa «Per Regia sei» con il primo passo. Il revisore parte dal suo spazio,
// il richiedente dal portale, la persona di un fornitore dal portale del fornitore.
import { useEffect } from "react";
import { useNavigate } from "@tanstack/react-router";
import type { Me } from "../../api";
import { homeApi } from "../../api/homeApi";
import { cveOnly, isAuditorProfile, moduleOn } from "../../modules";
import { queryClient } from "../../session";
import { useMe } from "../../shell";

/** Dove parte la persona; null senza sessione (si mostra l'accesso, poi si torna qui). */
export async function startPath(me: Me | null | undefined): Promise<string | null> {
  if (!me?.active_tenant) return null;
  // Le persone dei fornitori hanno solo il loro portale: nessun'altra API risponde loro.
  if (me.active_tenant.member_type === "supplier") return "/supplier";
  if (isAuditorProfile(me) && moduleOn(me, "grc")) return "/audit-space";
  if (me.active_tenant.member_type === "requester") return "/portal";
  if (cveOnly(me)) return "/todo";
  try {
    const home = await queryClient.fetchQuery({ queryKey: ["home"], queryFn: homeApi.get, staleTime: 60_000 });
    return home.views.length > 0 ? "/home" : "/todo";
  } catch {
    return "/todo";
  }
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
