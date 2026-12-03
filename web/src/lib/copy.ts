/**
 * Looks a backend-supplied key up in one of our copy tables. Own properties only: keys such as
 * "constructor", "toString" or "__proto__" never reach Object.prototype.
 */
export function lookupCopy<T>(table: Readonly<Record<string, T>>, key: unknown, fallback: NoInfer<T>): T {
  return typeof key === "string" && Object.hasOwn(table, key) ? (table[key] as T) : fallback;
}

/** True when `key` is one of the table's own keys. */
export const hasCopy = (table: Readonly<Record<string, unknown>>, key: unknown): key is string => typeof key === "string" && Object.hasOwn(table, key);
