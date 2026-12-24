// La pagina di uno strumento esterno, che collega solo chi amministra. Il permesso si guarda prima di montarla:
// aspettando il rifiuto del server si vedrebbe per un po' una pagina che sembra utilizzabile, con «Nuova integrazione».
import type { ReactNode } from "react";
import { Loading } from "../../components/ui";
import { hasAnyPerm } from "../../configHub/configIndex";
import { useT } from "../../i18n/react";
import { PageHeader, useMe } from "../../shell";

export function ToolAccess({ path, title, children }: { path: string; title: string; children: ReactNode }) {
  const t = useT();
  const me = useMe().data;
  if (me && hasAnyPerm(me, ["tenant.admin"])) return children;
  return (
    <>
      <PageHeader path={path} title={title} />
      <div className="px-4 pb-8 md:px-7">
        {me ? <p className="m-0 max-w-3xl">{t("connections.toolsAdminOnly")}</p> : <Loading />}
      </div>
    </>
  );
}
