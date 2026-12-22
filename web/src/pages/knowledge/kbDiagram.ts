// Una figura rimane un'immagine Markdown comprensibile anche fuori da Regia.
// Il frammento resta nel testo della versione e non modifica la richiesta dell'allegato.
const uuid = "[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}";
const reference = new RegExp(
  "^(/api/v1/attachments/" + uuid + "/content)#regia-(" + uuid + ")-v([1-9][0-9]{0,8})-(fixed|live)$",
  "i",
);

export function diagramRef(src?: string) {
  const match = src && reference.exec(src);
  return match
    ? { image: match[1], id: match[2], version: Number(match[3]), live: match[4].toLowerCase() === "live" }
    : null;
}
export function diagramImage(url: string, id: string, version: number, live: boolean) {
  const src = `${url}#regia-${id}-v${version}-${live ? "live" : "fixed"}`;
  if (!diagramRef(src)) throw new Error("diagram");
  return src;
}
