// Gli asset di Vite entrano nel binario Go. Comprimi una volta sola alla build,
// conservando gli originali per i client che non accettano gzip.
import { readFileSync, readdirSync, writeFileSync } from "node:fs";
import { gzipSync } from "node:zlib";
import { fileURLToPath } from "node:url";
import { join } from "node:path";

const assets = fileURLToPath(new URL("../internal/webui/dist/app/assets/", import.meta.url));
for (const name of readdirSync(assets)) {
  if (!/\.(js|css)$/.test(name)) continue;
  const path = join(assets, name);
  const bytes = readFileSync(path);
  const compressed = gzipSync(bytes, { level: 9 });
  if (compressed.length < bytes.length) writeFileSync(path + ".gz", compressed);
}
