// «Dove usiamo…»: quando esce una notizia su un componente, la prima domanda è se lo si usa. La risposta dice anche di
// quali applicazioni non si sa, perché non comparire nell'elenco non vuol dire non averlo.
import { useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { Dialog } from "../../components/work-ui";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { AppMeta, Row } from "./items";
import { LongList } from "./LongList";
import { postureApi, type LibraryAnswer } from "./model";

function Answer({ r }: { r: LibraryAnswer }) {
  const t = useT();
  const apps = [...new Map(r.uses.map((u) => [u.application.id, u.application])).values()];
  return (
    <div className="flex flex-col gap-3" role="status" data-testid="library-answer">
      <strong>{apps.length ? t("posture.lib.found", { count: apps.length }) : t("posture.lib.none")}</strong>
      {apps.length > 0 && (
        <LongList
          items={apps}
          name={(a) => a.title}
          render={(a) => (
            <Row key={a.id} a={a}>
              {r.uses
                .filter((u) => u.application.id === a.id)
                .map((u) => (
                  <span key={u.service + u.library + u.version} className="[overflow-wrap:anywhere]">
                    {t("posture.lib.use", { library: u.library, version: u.version, service: u.service })}
                  </span>
                ))}
            </Row>
          )}
        />
      )}
      {r.more && <span className="text-flag">{t("posture.lib.more")}</span>}
      {r.unknown.length > 0 && (
        <details>
          <summary className="cursor-pointer">{t("posture.lib.unknown", { count: r.unknown.length })}</summary>
          <LongList
            className="flex flex-col gap-2 pt-2"
            items={r.unknown}
            name={(x) => x.application.title}
            render={({ application: a, services }) => (
              <li key={a.id} className="flex flex-col">
                <span className="font-semibold">{a.title}</span>
                {services.length > 0 && (
                  <span className="[overflow-wrap:anywhere]">
                    {t("posture.lib.unlisted", { count: services.length, list: services.join(", ") })}
                  </span>
                )}
                <AppMeta a={a} />
              </li>
            )}
          />
        </details>
      )}
    </div>
  );
}

export function LibraryDialog({ onClose }: { onClose: () => void }) {
  const t = useT();
  const [name, setName] = useState("");
  const [version, setVersion] = useState("");
  const find = useMutation({ mutationFn: () => postureApi.library(name.trim(), version.trim()) });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (name.trim().length > 1) find.mutate();
  };
  return (
    <Dialog wide title={t("posture.lib.title")} onClose={onClose}>
      <form className="flex flex-wrap items-end gap-3" onSubmit={submit}>
        <label className="flex min-w-0 flex-1 basis-48 flex-col gap-1">
          <span className="label">{t("posture.lib.name")}</span>
          <input
            className="field"
            value={name}
            placeholder={t("posture.lib.nameHint")}
            onChange={(e) => setName(e.target.value)}
          />
        </label>
        <label className="flex w-32 flex-col gap-1">
          <span className="label">{t("posture.lib.version")}</span>
          <input
            className="field"
            value={version}
            placeholder={t("posture.lib.versionHint")}
            onChange={(e) => setVersion(e.target.value)}
          />
        </label>
        <button type="submit" className="btn btn-primary" disabled={name.trim().length < 2 || find.isPending}>
          {t("posture.lib.go")}
        </button>
      </form>
      <ErrorNote error={find.error} />
      {find.data && <Answer key={find.submittedAt} r={find.data} />}
    </Dialog>
  );
}
