/**
 * An owner op needs the vault address (the typed data must be for it). A page opened directly
 * (e.g. /tasks/<id>) may not have read the vault yet: the control waits, disabled, instead of
 * failing with "Your vault isn't loaded yet".
 */
export function vaultGate(q: { isPending: boolean; isError: boolean; data: { vault: string } | null | undefined }): { ready: boolean; note: string | null } {
  if (q.data) return { ready: true, note: null };
  if (q.isPending) return { ready: false, note: "Loading your vault…" };
  if (q.isError) return { ready: false, note: "Could not read your vault. Reload to try again." };
  return { ready: false, note: "No vault found for this wallet." };
}
