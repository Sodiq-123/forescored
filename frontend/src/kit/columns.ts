/** A column's name, and how it sits: 'r' to the right, 'wide' on its own line when the table folds. */
export type Column = string | [string, 'r' | 'wide']

/** What a cell needs to know about its column once the header is out of sight. */
export function foldRow(column: Column | undefined, i: number): Record<string, string> {
  if (i === 0) return { role: 'rowheader' }
  const [name, kind] = typeof column === 'string' ? [column] : (column ?? [''])
  return { role: 'cell', 'data-h': name, ...(kind === 'wide' && { 'data-wide': '' }) }
}
