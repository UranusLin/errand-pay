"use client";

import { useQuery } from "@tanstack/react-query";
import { ApiError, apiFetch } from "./api";
import { directoryRate, fetchMerchantDirectory } from "./merchants";

export interface Vault {
  vault: string;
  owner: string;
  paused: boolean;
  dailyLimit: string;
  autoApproveThreshold: string;
  createdBlock: number;
  balance: string;
  remainingToday: string;
}

export interface Payee {
  payee: string;
  allowed: boolean;
}

export const VAULT_KEY = ["vault"] as const;
export const PAYEES_KEY = ["payees"] as const;
export const MERCHANTS_KEY = ["merchants"] as const;

/** GET /v1/vault; null when the owner has no indexed vault (404 vault-not-found). */
export async function getVault(): Promise<Vault | null> {
  try {
    return await apiFetch<Vault>("/api/v1/vault");
  } catch (e) {
    if (e instanceof ApiError && e.problem.status === 404) return null;
    throw e;
  }
}

const noRetryOnClientErrors = (count: number, e: unknown) =>
  count < 2 && !(e instanceof ApiError && e.problem.status >= 400 && e.problem.status < 500);

export function useVault() {
  return useQuery({ queryKey: VAULT_KEY, queryFn: getVault, retry: noRetryOnClientErrors, refetchInterval: 30_000 });
}

export function usePayees() {
  return useQuery({
    queryKey: PAYEES_KEY,
    queryFn: () => apiFetch<{ items: Payee[] }>("/api/v1/payees").then((r) => r.items),
    retry: noRetryOnClientErrors,
  });
}

const directoryQuery = { queryKey: MERCHANTS_KEY, queryFn: () => fetchMerchantDirectory(), staleTime: 5 * 60_000, retry: false } as const;

export function useKnownMerchants() {
  return useQuery({ ...directoryQuery, select: (d) => d?.items ?? null });
}

/** The demo rate: the server's top-level `rate` when sent, else derived from the merchants. */
export function useDemoRate(): string | null {
  return useQuery({ ...directoryQuery, select: (d) => directoryRate(d) }).data ?? null;
}
