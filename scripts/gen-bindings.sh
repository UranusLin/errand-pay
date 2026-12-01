#!/usr/bin/env bash
# Regenerates the Go contract bindings. Run from the repository root (task go:bindings).
set -euo pipefail

ABIGEN="github.com/ethereum/go-ethereum/cmd/abigen@$(go list -m -f '{{.Version}}' github.com/ethereum/go-ethereum)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

(cd contracts && forge build >/dev/null)

# abigen emits one Go type per ABI struct and does not dedupe across files of one package, so
# structs shared through the VaultTypes library are namespaced per contract everywhere except
# AgentVault (which keeps the canonical VaultTypesRules / VaultTypesIntent / ... names).
extract() { # <source dir> <Name>
  local json="contracts/out/$1/$2.json"
  if [ "$2" = AgentVault ]; then
    jq '.abi' "$json" >"$tmp/$2.abi"
  else
    jq --arg n "$2" '.abi | walk(if type == "object" and has("internalType")
      then .internalType |= sub("^struct VaultTypes\\."; "struct " + $n + ".") else . end)' \
      "$json" >"$tmp/$2.abi"
  fi
  jq -r '.bytecode.object' "$json" >"$tmp/$2.bin"
}

gen() { # <pkg> <outdir> <Name> [bin]
  local args=(--pkg "$1" --type "$3" --abi "$tmp/$3.abi" --out "$2/$3.go")
  if [ "${4:-}" = bin ]; then args+=(--bin "$tmp/$3.bin"); fi
  go run "$ABIGEN" "${args[@]}"
}

mkdir -p core/chain/bindings core/chain/bindings/testbind
for n in AgentVault AgentVaultFactory Escrow PaymentChannel; do
  extract "$n.sol" "$n"
  gen bindings core/chain/bindings "$n" bin
done
cp core/chain/bindings/abi/IERC20Metadata.json "$tmp/IERC20Metadata.abi"
gen bindings core/chain/bindings IERC20Metadata

for n in MockTUSD8 FlipRevert; do
  extract "$n.sol" "$n"
  gen testbind core/chain/bindings/testbind "$n" bin
done
