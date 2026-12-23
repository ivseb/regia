/** Il testo di un titolo Markdown («## Da dove partire»), o null. «#12» senza spazio non è un titolo. */
export const headingText = (line: string): string | null => /^#{1,6}\s+(\S.*?)\s*#*\s*$/.exec(line)?.[1] ?? null;
