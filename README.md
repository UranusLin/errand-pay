# Errand

Send your AI on errands — not with your wallet.

Errand is an agent-payment platform on QDay Aevum testnet (chainId 44005): agents pay for work with scoped, signed authorizations instead of holding a wallet. Solidity contracts live in `contracts/` (Foundry, Solidity 0.8.28, EVM `shanghai`).

## Commands

```sh
task contracts:build      # forge build --sizes
task contracts:test       # unit tests (no fork)
task contracts:fmt        # forge fmt
task contracts:lint       # forge lint + fmt --check
task contracts:fork-test  # fork tests against Aevum
task contracts:deploy     # deploy to Aevum
task go:build             # build bin/errand
task go:test              # go test ./...
task go:lint              # golangci-lint + gofumpt
task db:up / db:down      # local Postgres 17 on host port 55432
```

After cloning: `git submodule update --init --recursive && lefthook install`.

## Go backend

Configuration is read from `ERRAND_*` environment variables (see `core/config`). Required: `ERRAND_DATABASE_URL` and `ERRAND_SESSION_SECRET` (at least 32 bytes). Local dev database: `task db:up`, then `ERRAND_DATABASE_URL=postgres://errand:errand@localhost:55432/errand?sslmode=disable`.
