# Ownership / Authorization Framework

## Responsibility split

```
Middleware   -> Who is this? (validate JWT, build an Actor)
Service      -> What resource, in what business operation?
Authorize    -> Is this Actor allowed to access this Resource?
Repository   -> Enforce the scope in the query itself (defense in depth)
```

Concretely:

- **Middleware** (`internal/middlewares/jwt.go`) authenticates and produces
  claims. It should *not* decide ownership — it doesn't know which resource
  is being touched or what the action is.
- **Handlers** stay thin: parse input, resolve the `Actor`, call the service.
  No `if resource.OwnerID != actor.UserID` checks in handler code.
- **Services** are where authorization happens: resolve the target's
  `Resource`, call `authz.Authorize`, then call the repo. This is the
  layer that knows how to look up the resource's ownership.
- **Repositories** should still scope mutating/reading queries by
  `restaurant_id` scope as a second line of
  defense — not rely on the service check alone.

## Types (all in `internal/authz`)

| File | What | Purpose |
|------|------|---------|
| `actor.go` | `Actor{UserID, Role}` | The authenticated caller. Built via `NewActorFromClaims(utils.JWTClaims)`. Carries no DB state. |
| `resource.go` | `Resource{RestaurantID, OwnerUserID}` | Who owns what is being accessed. `RestaurantID` is the tenant boundary — every entity in this system hangs off a restaurant (see root `CLAUDE.md`). |
| `policy.go` | `Authorize(actor, resource) error` | The whole policy: the admin role bypasses everything; otherwise `Resource.OwnerUserID == Actor.UserID`, or it returns `apperr.ErrForbidden` (see `documentation/ErrorHandlingFramework.md`). |

Reads and writes follow the same rule, so there is no action to pass. Add one
when a role needs to do only some of them.

## Applying to a resource (per entity)

1. Add a repo method that resolves an `authz.Resource` for a given ID. For
   restaurant this is trivial (`Resource{RestaurantID: id, OwnerUserID:
   row.OwnerID}`). Every other entity joins up to its `Restaurant`, because
   `OwnerUserID` only lives there:
   - **The entity has a `restaurant_id`** (category, menu item, modifier,
     order): one hop, see `CategoryRepository.GetAuthorizationResource`.
   - **The entity is nested under one that does** (e.g. `ModifierOption` under
     `Modifier`): it needs no method of its own. It is only written through
     its parent, so authorize the parent, see `modifierService.Update`. Don't
     copy `restaurant_id` onto the child: the two could disagree.
   - **The entity is nested but has its own endpoints** (`DiningTable` under
     `Area`): join through the parent, see
     `TableRepository.GetAuthorizationResource`. Creating one authorizes the
     parent.

   Ent compiles the chained `Query...()` calls to one SQL
   statement, joined on primary keys.
2. The actual check takes one of two shapes, depending on what's being
   authorized:
   - **Against the entity's own resource** (read/update/delete an existing
     row): resolve it via the repo method from step 1, then call
     `authz.Authorize(actor, resource)` directly — see
     `categoryService.authorize`, a small per-service helper that does this
     and returns the resolved `Resource` so the caller can scope the
     follow-up repo query.
   - **Against a restaurant the entity doesn't exist under yet, or is being
     listed under** (create, or list-scoped-by-`restaurant_id`): don't
     duplicate the resolve-then-authorize dance in every entity service —
     call `RestaurantService.AuthorizeOwnership(ctx, actor, restaurantID)`
     instead. This is why `CategoryService` takes a
     `RestaurantService` dependency rather than a `RestaurantRepository` —
     see `categoryService.Create` and `categoryService.List`.
3. Add a scoped repo method (`UpdateInRestaurant(ctx, restaurantID, id, ...)`)
   so the query itself is filtered by the authorized scope — don't rely on
   the service check as the only safeguard.
4. In the handler, do nothing special — `apperr.WriteHTTPError(c.Writer, err,
   fallback)` already renders `apperr.ErrForbidden` as a 404 (see "403 vs
   404" below).

A nested entity's scoped repo queries filter by the parent's ID and its
restaurant, see `liveOptionOf` in `internal/repos/modifier_option_repo.go`.

## Decisions deferred to when we apply this

These are open questions the framework doesn't need answered yet, but each
resource's integration should make an explicit choice:

  (`errors.Is(err, apperr.ErrForbidden)` keeps working for logging/audit) —
  only the HTTP response collapses forbidden into not-found. There is no
  per-endpoint opt-out; if a future endpoint genuinely needs to reveal "this
  exists but you can't touch it" (e.g. a paywalled resource), that would be a
  deliberate new sentinel, not a flag on this one.
- **Roles vs permissions** — `Actor.Role` is a single string today (matching
  the existing `JWTClaims.Role` claim). If more granular roles show up
  (manager, cashier, ...), prefer adding permission checks inside
  `authz.Authorize` over branching on role strings at call sites.
- **Membership store** — if/when restaurants gain multiple owning users,
  put the lookup behind `authz.Authorize` (e.g. a `MembershipRepository`
  dependency) instead of every service doing its own membership check.
