// La voce del menu della persona: compare solo se l'accesso d'emergenza è acceso e la persona ha un ruolo che lo dà.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { emergencyApi } from "../../api/emergencyApi";

export function EmergencyMenuLink({ onOpen }: { onOpen?: () => void }) {
  const t = useT();
  const mine = useQuery({ queryKey: ["emergency", "mine"], queryFn: emergencyApi.mine, staleTime: 60_000 });
  if (!mine.data?.enabled || mine.data.roles.length === 0) return null;
  return (
    <Link
      to="/access-emergency"
      className="self-start text-left text-[13px] text-fg underline decoration-hair underline-offset-4 hover:decoration-fg"
      onClick={onOpen}
    >
      {t("access.emergency.menu")}
    </Link>
  );
}
