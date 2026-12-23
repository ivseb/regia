// La cornice delle pagine dei servizi esterni: stanno in Architettura; se quel modulo è spento, in DevSecOps.
import type { ReactNode } from "react";
import { PageHeader } from "../../shell";
import { crumbs } from "../../lib/crumbs";
import { AreaTabs } from "../ea/tabs";
import { useExternalsPlace } from "./data";

export function Frame({
  title,
  help,
  actions,
  children,
}: {
  title: string;
  help?: string;
  actions?: ReactNode;
  children: ReactNode;
}) {
  const { architecture } = useExternalsPlace();
  return (
    <>
      <PageHeader
        path={crumbs(architecture ? "architecture" : "devsecops")}
        title={title}
        actions={actions}
        aiuto={help}
        under={architecture ? "/architecture" : "/devsecops"}
      />
      {architecture && <AreaTabs external />}
      <div
        className="pannello flex max-w-[1320px] min-w-0 flex-col gap-6 px-4 pt-5 pb-24 md:px-7"
        data-testid="servizi-esterni"
      >
        {children}
      </div>
    </>
  );
}
