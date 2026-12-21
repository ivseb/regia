// I programmi delle prove creano dati e possono disattivare fsync. Devono
// usare solo il database temporaneo, anche se la shell configura un'istanza.
export function testEnvironment(source: NodeJS.ProcessEnv = process.env): NodeJS.ProcessEnv {
  const clean = { ...source };
  for (const name of Object.keys(clean)) {
    if (name.startsWith("REGIA_") && name !== "REGIA_PG_BIN" && name !== "REGIA_DEV_PASSWORD") delete clean[name];
  }
  delete clean.DATABASE_URL;
  delete clean.DATABASE_URL_FILE;
  clean.REGIA_PG_TEST_NOFSYNC = "1";
  return clean;
}
