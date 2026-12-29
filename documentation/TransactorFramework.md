# Transactor Framework

This package gives services a way to run repo calls — and calls into other
services — as one atomic unit, without the service layer importing or
knowing about `internal/ent`. It exists to solve cross-repo/cross-service
atomicity (e.g. "create an order, its items, and its modifier options, or
none of it") without threading `*ent.Tx` through every interface signature.

## Responsibility split

```
Service      -> composes repo + service calls inside Transactor.WithinTx
Transactor   -> port for "run this atomically"; the outermost call owns
                commit/rollback, any call nested inside it just runs inline
Repository   -> resolves the active client from ctx before every operation
                (not yet wired — repos still hold a fixed client today)
```

Concretely:

- **Services** never see `*ent.Client`/`*ent.Tx`. They depend on
  `repos.Transactor` and wrap a block of repo/service calls in
  `transactor.WithinTx(ctx, func(ctx context.Context) error { ... })`.
- **`EntTransactor`** is the only piece that knows Ent. It checks whether a
  transaction is already active on `ctx`: if so it just calls `fn(ctx)`
  inline (nested case); otherwise it begins a real `*ent.Tx`, stashes the
  tx-scoped client in a child context, and commits or rolls back based on
  what `fn` returns.
- **Repositories** stop holding a single fixed client for their whole
  lifetime and instead resolve "the client to use right now" from `ctx` at
  the top of every method, falling back to their own default client when no
  transaction is active. A repo never knows or cares whether it's inside a
  transaction.

## Types (all in `internal/repos`)

| File | Type | Purpose |
|------|------|---------|
| `transactor.go` | `Transactor` interface — `WithinTx(ctx, fn func(context.Context) error) error` | The port services depend on. Contains no Ent types, so importing it doesn't pull Ent into the service layer. |
| `transactor.go` | `WithinTxResult[T](ctx, tr, fn func(context.Context) (T, error)) (T, error)` | Wraps `Transactor` for callers that need a value back. Assigns the result only after `fn` succeeds, and only returns it once `WithinTx` itself returned nil — so "don't read the result until you've checked the error" is structural, not a convention to remember. |
| `ent_transactor.go` | `EntTransactor` (impl of `Transactor`) | Begins/commits/rolls back a real `*ent.Tx` for the outermost `WithinTx` call; detects nesting and runs `fn` inline otherwise. Panic-safe: recovers just long enough to roll back, then re-panics. |
| `ent_transactor.go` | `clientFromContext(ctx, def *ent.Client) *ent.Client` (unexported) | What a migrated repo method calls instead of using its held `client` field. Returns the tx-scoped client if one is active on `ctx`, otherwise `def`. Works because `ent.Tx.Client()` returns a plain `*ent.Client` — the same type every repo already holds — so there is no separate transactional code path to maintain. |

## Behavior contract

1. **Outermost call wins.** The first `WithinTx` in a chain opens the real
   transaction and owns commit/rollback. Any `WithinTx` nested inside it —
   the same service calling itself, or a different service reached through
   the same `ctx` — detects the transaction already in context and just
   executes inline.
2. **Context propagation is mandatory.** Every nested call, service-to-service
   or service-to-repo, must forward the *same* `ctx` it received. Swapping in
   `context.Background()` (or any fresh context) anywhere in the chain
   silently breaks atomicity downstream of that point — no error is raised.
3. **Rollback on error or panic.** A non-nil error from the closure, or a
   panic, rolls back the outermost transaction. A panic is re-raised after
   rollback, never swallowed.
4. **One shared client/DB only.** This only works for in-process calls
   sharing one Ent client / database connection. It cannot span separate
   services over the network or separate databases.
5. **No external side effects inside `WithinTx`.** Network, storage, email —
   anything that isn't a DB write through this client — runs before the
   transaction opens or after it finishes, never inside the closure. A
   transaction held open across a network round trip pins a pooled
   connection (and any row locks it took) for as long as the remote end
   takes to answer, and the side effect can't be rolled back anyway.
6. **A nested `WithinTx` is not the commit point.** When it runs inline, its
   return only means "my part succeeded", not "committed". Code that reacts
   to the outcome of a `WithinTx` — compensating deletes, publishing events —
   is only correct at the outermost boundary; nested inside a caller's
   transaction, it runs before the real commit and misses a later rollback.
7. **Don't wrap a transaction around a call you can't see into.** To decide
   that another service's method belongs inside your `WithinTx`, you have to
   know it only does DB work — rule 5 — which defeats it being a black box.
   When a caller needs its own write to commit atomically with another
   service's, the other service owns the transaction and takes the caller's
   write as a callback, run inside it — e.g. `MediaService.ConsumeUpload`
   and `DeleteAndDetachAsset` take a callback that updates the caller's own field.
