import { useMutation, useQueryClient } from "@tanstack/react-query";
import { programsApi, type Config, type Settings } from "../../api/programsApi";
import { ErrorNote } from "../../components/ui";
import { TextField, panel, useLabels } from "./Fields";
export function Publication({ program, settings }: { program: Config; settings: Settings }) {
  const l = useLabels();
  const qc = useQueryClient();
  const save = useMutation({
    mutationFn: async (form: HTMLFormElement) => {
      const data = new FormData(form);
      await programsApi.publish({
        ...Object.fromEntries(data),
        program: program.id,
        participants: data.getAll("participants"),
      });
      form.reset();
    },
    onSuccess: () => qc.invalidateQueries(),
  });
  const others = settings.programs.filter((x) => x.id !== program.id && !x.archived);
  return (
    <details className={panel}>
      <summary className="cursor-pointer font-semibold">{l("assignItem")}</summary>
      <form
        className="grid gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate(e.currentTarget);
        }}
        onChange={() => save.reset()}
      >
        <p>{l("shareHelp")}</p>
        <TextField name="ref" />
        {!!others.length && (
          <fieldset className="grid gap-2">
            <legend>{l("participants")}</legend>
            {others.map((x) => (
              <label key={x.id}>
                <input type="checkbox" name="participants" value={x.id} /> {x.name}
              </label>
            ))}
          </fieldset>
        )}
        {program.mode === "summary" && (
          <>
            <TextField name="headline" optional />
            <TextField name="summary" long optional />
            <TextField name="milestone" type="date" optional />
          </>
        )}
        <ErrorNote error={save.error} />
        {save.isSuccess && <span role="status">{l("saved")}</span>}
        <button className="btn btn-primary justify-self-start" disabled={save.isPending}>
          {l("assignItem")}
        </button>
      </form>
    </details>
  );
}
