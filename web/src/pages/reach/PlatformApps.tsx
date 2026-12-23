// Che cosa gira su una piattaforma: un'applicazione per riga, con i suoi ambienti e chi la raggiunge. Si legge solo
// quando qualcuno apre l'elenco.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { envApi, environmentName, type Installation } from "../../components/environments";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { Platform } from "../../api/reachApi";
import { SaidByPipeline } from "../devsecops/InstallationFields";
import { LongList } from "../posture/LongList";
import { reachText } from "./parts";

type App = { name: string; key: string | null; items: Installation[] };

function byApplication(items: Installation[]): App[] {
  const out = new Map<string, App>();
  for (const i of items) {
    const k = i.application_ref ?? i.service;
    const a = out.get(k) ?? { name: i.application ?? i.service, key: i.application_ref, items: [] };
    a.items.push(i);
    out.set(k, a);
  }
  return [...out.values()];
}

export function PlatformApps({ p }: { p: Platform }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const q = useQuery({
    queryKey: ["reach", "platform-apps", p.id],
    queryFn: () => envApi.allInstallations({ platform: p.id }),
    enabled: open,
  });
  return (
    <details onToggle={(e) => setOpen(e.currentTarget.open)} data-testid="reach-platform-apps">
      <summary className="cursor-pointer text-accent">{t("reach.pf.which")}</summary>
      <div className="pt-2">
        <ErrorNote error={q.error} />
        {open && q.isPending && <Loading rows={2} />}
        {q.data && (
          <LongList
            items={byApplication(q.data.items)}
            name={(a) => `${a.name} ${a.items.map((i) => i.service).join(" ")}`}
            render={(a) => <AppRow key={a.key ?? a.name} a={a} />}
          />
        )}
        {q.data?.truncated && <p className="m-0 pt-2 text-muted">{t("reach.pf.whichMore")}</p>}
      </div>
    </details>
  );
}

function AppRow({ a }: { a: App }) {
  return (
    <li className="flex flex-col gap-0.5 border-t border-hair py-2">
      {a.key ? (
        <Link to="/e/$key" params={{ key: a.key }} search={{ tab: "production" }} className="self-start font-semibold">
          {a.name}
        </Link>
      ) : (
        <span className="font-semibold">{a.name}</span>
      )}
      {a.items.map((i) => (
        <span key={i.id} className="flex flex-wrap items-baseline gap-x-2 text-[13px]">
          <span>{environmentName(i.environment)}</span>
          {a.items.length > 1 && i.service !== a.name && <span className="text-muted">{i.service}</span>}
          <span className={i.exposure === "internet" ? "font-semibold" : "text-muted"}>{reachText(i.exposure)}</span>
          {i.url && <span className="text-muted [overflow-wrap:anywhere]">{i.url}</span>}
          <SaidByPipeline i={i} />
        </span>
      ))}
    </li>
  );
}
