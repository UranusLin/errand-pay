"use client";

import { useMutation, useQuery, useQueryClient, type QueryClient } from "@tanstack/react-query";
import { pendingTxs } from "./pendingTxs";
import { useVault } from "./queries";
import { getConnection } from "wagmi/actions";
import { ApiError, apiFetch } from "./api";
import { buildSiweMessage } from "./siwe";
import { signMessageWithWallet } from "./walletSign";
import { wagmiConfig } from "./wagmi";

export type SessionStatus = "signed-in" | "signed-out";
export const SESSION_KEY = ["session"] as const;
/** The address the backend verified at sign-in (memory only; the cookie itself is HttpOnly). */
export const SESSION_OWNER_KEY = ["session-owner"] as const;

/**
 * There is no /me endpoint: the cookie is HttpOnly, so the session is probed with the cheapest
 * owner read. GET /v1/payees is 200 (even without a vault) when signed in and 401 otherwise.
 */
async function probeSession(): Promise<SessionStatus> {
  try {
    await apiFetch("/api/v1/payees", { silent401: true });
    return "signed-in";
  } catch (e) {
    if (e instanceof ApiError && e.problem.status === 401) return "signed-out";
    throw e;
  }
}

export function useSession() {
  return useQuery({ queryKey: SESSION_KEY, queryFn: probeSession, staleTime: 60_000, retry: 1 });
}

export function markSignedOut(qc: QueryClient) {
  pendingTxs.clearAll();
  qc.setQueryData(SESSION_KEY, "signed-out" satisfies SessionStatus);
  qc.removeQueries({ predicate: (q) => q.queryKey[0] !== SESSION_KEY[0] });
}

/** Connect is separate; this signs the EIP-4361 message (personal_sign, sends nothing). */
export function useSignIn() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      const { address } = getConnection(wagmiConfig);
      if (!address) throw new Error("Connect a wallet first.");
      const { nonce } = await apiFetch<{ nonce: string }>("/api/v1/auth/nonce");
      const message = buildSiweMessage({ address, nonce, location: window.location });
      const signature = await signMessageWithWallet(message);
      return apiFetch<{ address: string }>("/api/v1/auth/verify", {
        method: "POST",
        json: { message, signature },
        silent401: true,
      });
    },
    onSuccess: (res) => {
      qc.removeQueries({ predicate: (q) => q.queryKey[0] !== SESSION_KEY[0] });
      qc.setQueryData(SESSION_OWNER_KEY, res.address);
      qc.setQueryData(SESSION_KEY, "signed-in" satisfies SessionStatus);
    },
  });
}

export function useSignOut() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      try {
        await apiFetch("/api/v1/auth/logout", { method: "POST", silent401: true });
      } catch (e) {
        if (!(e instanceof ApiError && e.problem.status === 401)) throw e;
      }
    },
    onSuccess: () => markSignedOut(qc),
  });
}

/**
 * Who this session belongs to: the address returned by sign-in, or after a reload the vault's
 * owner. Null when unknown (reloaded and no vault yet): then the backend's ErrBadSigner decides.
 */
export function useSessionOwner(): string | null {
  const stored = useQuery({
    queryKey: SESSION_OWNER_KEY,
    queryFn: () => null as string | null,
    enabled: false,
    staleTime: Infinity,
  }).data;
  const vault = useVault().data;
  return stored ?? vault?.owner ?? null;
}
