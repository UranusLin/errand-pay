"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useConnection } from "wagmi";
import { ConnectButton } from "@/components/wallet";

/** Primary action: connect, then continue to the vault (which asks for the sign-in signature). */
export function LandingConnect() {
  const router = useRouter();
  const { isConnected } = useConnection();
  if (isConnected) {
    return (
      <Link
        href="/vault"
        className="inline-flex min-h-11 items-center rounded-md bg-leash px-5 text-sm font-semibold text-leash-ink hover:brightness-110"
      >
        Open your vault
      </Link>
    );
  }
  return <ConnectButton onConnected={() => router.push("/vault")} />;
}
