# Media Upload Framework

Direct-to-storage media uploads: the client uploads bytes straight to the
object store (Cloudflare R2) using a short-lived presigned URL, and the
application server never proxies file bytes. The server's job is limited to
issuing that URL, and later verifying — from the storage provider's own
metadata, never from the client's say-so — that what actually landed there
matches what was promised.

## Responsibility split

```
Client          -> requests an upload for one resource's image slot (purpose
                    is implied by the slot; the client declares the file's
                    content-type and exact size, which are bound into the
                    presigned URL — see Flow 1 below)
ResourceHandler -> auth + request shape only, calls its own ResourceService
                    (e.g. RestaurantHandler -> RestaurantService)
ResourceService -> authorizes the actor against the resource, resolves purpose
                    from resource + slot, then calls MediaService
MediaService    -> purpose policy, key generation, session lifecycle — internal
                    only, no HTTP route of its own
StorageProvider -> presigned grants, StatObject/DeleteObject (pkg/storage)
Repository      -> MediaUpload (session) / MediaAsset (finalized) persistence
```

Concretely:

- **`MediaService`** It is an internal-only service, always reached through a resource-scoped route
- **`internal/services/media_service.go`** (`MediaService`) is where all the
  actual policy lives: which content-types/sizes a purpose accepts,
  authorization, object-key generation, and the finalize-time verification
  that the uploaded object satisfies that policy.
- **`pkg/storage`** (`StorageProvider` interface) is the provider-neutral
  boundary. **`internal/r2storage`** is the only implementation, backed by
  Cloudflare R2's S3-compatible API.
- **`internal/repos/media_upload_repo.go`** / **`media_asset_repo.go`**
  persist the two entities and own the transactional finalize step.

## Data model

Two entities, both under `internal/ent/schema/`:

| Entity | Schema file | Purpose |
|--------|-------------|---------|
| `MediaUpload` | `media_upload.go` | A *pending* upload: the object key and expiry granted to one caller for one purpose. The row exists only until the upload is consumed. The declared content-type and size are not persisted — they are enforced by the presigned URL's signature instead (see Flow 1). |
| `MediaAsset` | `media_asset.go` | A *finalized* upload: an object confirmed to exist in storage, ready for a resource to reference. |

`MediaUpload` has no status column. Its lifecycle is the row's existence:

```
CreateUpload  -> row inserted        (pending)
ConsumeUpload -> row deleted, MediaAsset inserted, in one transaction
past expires_at, never consumed -> row stays (abandoned; nothing consumes it)
```

Deleting the row is what makes an upload single-use: a second consume finds
no row and gets `apperr.ErrNotFound` (404), the same as an unknown or foreign
upload. Expiry is derived from `expires_at` alone. Abandoned rows are left
in place, since there is no sweep job yet (see "Deferred / not yet done");
because only pending/abandoned rows exist, such a sweep would simply be
`DELETE WHERE expires_at < now()`.

`MediaAsset.status`: `active` -> `deleted` (soft delete). An asset's object
is deleted from storage before its row is soft-deleted (see Flow 5).

Key invariants encoded in the schema, not just in application code:

- `MediaUpload.object_key` is `Unique` — two sessions can never collide on
  the same storage key.
- At most one asset per upload: `MediaUploadRepository.Consume` deletes the
  upload row with a conditional `DELETE` (owner + not expired) and checks the
  row count before creating the asset. Two transactions racing to consume
  the same upload serialize on the row, and the loser's `DELETE` affects
  zero rows. Assets keep no link back to the upload; `uploaded_by_user_id`
  and `create_time` record who uploaded it and when.
- `MediaAsset.uploaded_by_user_id` is **provenance only, not an ACL** — once
  an asset is attached to a resource (a menu item, a restaurant), that
  resource's own ownership/restaurant scope governs access, not who
  originally uploaded the file. `MediaService.ClearMedia` reflects this: it
  performs no authorization check of its own (see Flow 5).

## Purpose policy

`mediaupload.Purpose` (ent-generated enum) has three values, each mapped to
an allow-list of content-types and a max size in `purposeConstraints`
(`internal/services/media_service.go`):

| Purpose | Allowed content-types | Max size |
|---------|------------------------|----------|
| `menu_item_image` | image/jpeg, image/png, image/webp | 10 MiB |
| `restaurant_logo` | image/jpeg, image/png, image/webp | 5 MiB |
| `restaurant_cover_image` | image/jpeg, image/png, image/webp | 10 MiB |

SVG is deliberately excluded from every purpose, including logos — it can
embed scripts and this content is potentially served back to other users.

This table is code, not config: the set of purposes is fixed and small, and
each one already maps to a specific place in the product that changing
requires a code change anyway. Adding a new purpose means adding an ent enum
value (`internal/ent/schema/media_upload.go`, then `go generate
./internal/ent`) and a matching entry in `purposeConstraints`.

## Storage abstraction (`pkg/storage`)

| File | Type | Notes |
|------|------|-------|
| `provider.go` | `StorageProvider` interface | `CreateUploadGrant`, `StatObject`, `CopyObject` (server-side), `DeleteObject`. Implementations live in infrastructure packages (`internal/r2storage`); nothing provider-specific leaks through this interface. |
| `object.go` | `ObjectKey`, `ObjectMetadata`, `StoredObject` | `ObjectKey` is provider-neutral — no bucket/path semantics implied here. |
| `upload.go` | `UploadRequest`, `UploadGrant` | `UploadGrant` is everything a client needs for a direct upload: method, URL, headers, expiry. `UploadRequest` carries the required `ContentType` and `SizeBytes` the provider must bind into the grant — see below. |

`internal/r2storage.Provider` is the only implementation today, over
Cloudflare R2's S3-compatible API. Two properties of it matter for how
`MediaService` is written:

- **`CreateUploadGrant` never touches the network** — presigning is a local
  computation. Only `StatObject`/`DeleteObject` make real HTTP calls (with a
  10s timeout). This is why constructing a `Provider` at server startup with
  fake-but-valid test credentials is safe (see `config.LoadTestConfig`) —
  nothing actually talks to R2 unless a test calls `StatObject`/`DeleteObject`.
- **The presigned PUT binds the exact content-type and size.**
  `CreateUploadGrant` sets both `ContentType` and `ContentLength` on the
  presigned `PutObjectInput`, so the URL is signed with
  `X-Amz-SignedHeaders=content-length;content-type;host`. R2 answers a PUT
  whose `Content-Type` or `Content-Length` differs with a 403, before any
  object lands. `ContentLength` is load-bearing: the SDK's presign stack
  (`awshttp.RemoveContentTypeHeader`) strips `Content-Type` from the
  signature whenever the request's content length is zero, which it always
  is when presigning without a body — setting `ContentType` alone silently
  yields a host-only signature.
- **`Host` and `Content-Length` are signed but not returned in the grant's
  headers.** Every HTTP client derives them from the URL and body, and
  browsers refuse to set either explicitly. The grant's `headers` therefore
  holds only `Content-Type`.

## Flow 1 — `CreateUpload` (request an upload)

`MediaService.CreateUpload` has no HTTP route of its own — like
`ConsumeUpload` (Flow 3), every upload purpose is always attached to a
specific resource, so requesting an upload is always a step inside that
resource's own flow. Today the only caller is Restaurant's
`POST /restaurants/{id}/images/{slot}/uploads` (see Flow 4):
`RestaurantHandler.CreateRestaurantImageUpload` ->
`RestaurantService.CreateImageUpload` -> `MediaService.CreateUpload`.
`RestaurantService` resolves the purpose from the resource + `:slot` (the
same `restaurantImageSlotPurposes` mapping `UpdateImage` uses) and passes it
in — the client never supplies purpose directly.

```
1. Authorize the actor against the resource     (e.g. RestaurantService.AuthorizeOwnership)
2. Resolve the purpose from resource + slot     (e.g. restaurantImageSlotPurposes)
3. Validate the purpose                          (mediaupload.PurposeValidator)
4. Authorize the actor for media_upload:create   (authz.PolicyAuthorizer, self-ownership)
5. Look up the purpose's constraints             (purposeConstraints for that purpose)
6. Check the declared content-type/size against them (apperr.Invalid, 400, if not)
7. Generate the staging key and final key       (uploads/{uuid} and
                                                  media/{yyyy}/{mm}/{uuid} — backend-only)
8. Request an upload grant binding the declared  (StorageProvider.CreateUploadGrant)
   content-type and size
9. Persist the MediaUpload session               (ExpiresAt = the grant's actual expiry)
10. Return {upload_id, expires_at, upload, constraints}
```

Notes on ordering vs. what you might expect from the step list above: the
grant is requested *before* the session is persisted (not after), and the
session's `expires_at` is taken from the grant's actual (possibly
provider-capped) expiry — not a locally-computed guess. This avoids ever
persisting a session for which no grant was successfully issued.

The client never supplies the object key — it is always backend-generated
as a staging key `uploads/{uuid}`, and never derived from the original
filename. Staging keys are flat: they are short-lived and never served, so
date folders would add nothing. The finalized asset lives under a different key — see
Flow 3, step 8.

**Request** (`POST /restaurants/{id}/images/{slot}/uploads`,
`dto.CreateUploadRequest`):

```json
{ "content_type": "image/png", "size_bytes": 204800 }
```

Both fields are required. `content_type` must be one of the purpose's allowed
types and `size_bytes` must be between 1 and the purpose's max, or the request
is rejected with 400 before any grant is issued. Both are then bound into the
presigned URL (see "Storage abstraction" above), so the upload in Flow 2 must
use exactly this `Content-Type` and a body of exactly `size_bytes`.

There is deliberately no `purpose` field — the route's own `{id}/images/{slot}`
already determines it.

**Response** (`201 Created`, wrapped in the standard `utils.APIResponse`
envelope):

```json
{
  "success": true,
  "data": {
    "upload_id": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
    "expires_at": "2026-08-16T18:00:00Z",
    "upload": {
      "method": "PUT",
      "url": "https://<account>.r2.cloudflarestorage.com/media/...&X-Amz-SignedHeaders=content-length%3Bcontent-type%3Bhost&X-Amz-Signature=...",
      "headers": { "Content-Type": "image/png" }
    },
    "constraints": {
      "max_size_bytes": 10485760,
      "allowed_content_types": ["image/jpeg", "image/png", "image/webp"]
    }
  },
  "timestamp": "2026-08-16T17:45:00Z"
}
```

`constraints` is derived from the same per-purpose policy (`purposeConstraints`
in `MediaService`) that Flow 1 step 6 enforces server-side, so the
two can never drift apart — it exists so the client can validate a file
before requesting an upload without hardcoding limits.

The storage object key is **deliberately never included** in this response
(`dto.UploadGrant.ObjectKey` is `json:"-"`) — the client never needs it, it
only ever refers to this upload again by `upload_id`.

## Flow 2 — the client uploads (outside this API)

The client issues the HTTP request described by `upload` directly to the
storage provider: `PUT <url>` with every header in `upload.headers` and the
raw file bytes as the body (not multipart/form data). The body must be
exactly the declared `size_bytes`; the client's HTTP stack sets
`Content-Length` from it. A mismatching `Content-Type` or length gets a 403
from R2 and nothing is stored — the upload is still pending, so the client
can fix the request and PUT again until the grant expires.
The application server is not involved in this step at all — this is the
entire point of a presigned-URL flow.

## Flow 3 — `ConsumeUpload` (finalize)

`MediaService.ConsumeUpload` has no HTTP route of its own — every upload
purpose is always attached to a specific resource, so finalizing a session
is always a step inside that resource's own flow (e.g. Restaurant's
`PUT /restaurants/{id}/images/{slot}` — see Flow 4), never a standalone
"finalize this upload" action a client calls directly. The upload ID plus
the JWT actor is everything `ConsumeUpload` needs.

```
1. Load the pending upload, scoped to the caller   (MediaUploadRepository.GetByID)
   — a foreign, unknown or already-consumed upload all look the same:
   apperr.ErrNotFound (404), since consuming deletes the row
2. Fast-path check: not past expires_at?             (else apperr.Conflict)
3. Fast-path check: purpose matches the caller's      (else apperr.Invalid —
   expected purpose                                   see Flow 3b)
4. StatObject against the storage provider            (confirms the object exists)
5. Self-check: the returned object's key matches the upload's own key
   (an opaque 500 if not — this guards against a bug in our own code or the
   provider, not against anything a client controls)
6. Finalize: server-side CopyObject from the staging key to the
   upload's final_key (MediaService.finalizeObject)
7. MediaUploadRepository.Consume, in a transaction: conditional DELETE of
   the upload row (owner + not expired; zero rows → apperr.ErrNotFound),
   then create the MediaAsset pointing at the *final* key with the
   content-type/size StatObject reported. If this fails, the copy is left
   in place (see below).
```

### Failed consumes and retries

The final key is chosen in `CreateUpload` and stored on the upload row
(`final_key`), not generated at consume time. So when consume fails after
the copy (database error, `write` error, rollback), nothing is cleaned up
inline:

- **The client can retry** with the same `upload_id`. The rollback restored
  the upload row, the staging object is still there, and the retry copies to
  the same `final_key`, overwriting the earlier copy. Repeated failures never
  pile up copies.
- **If the client never retries**, the copy stays recorded on the upload row
  until the expired-upload sweep deletes both (see "Deferred / not yet done").

A copy under `media/` is therefore always referenced by either a
`MediaAsset` (consumed) or a `MediaUpload` row (not yet consumed), so the
sweep can find it without listing the bucket. Deleting the copy inline would
also be unsafe: if two consumes of the same upload race, the loser's cleanup
would delete the object the winner's asset now points at.

Accepted edge case: in that same race, the loser's copy can land after the
winner commits and overwrite the final object with the current staging
bytes — same Content-Type and size, triggerable only by the upload's owner
against their own upload.

There is deliberately no content-type/size policy check here. `CreateUpload`
validated the declared values against the purpose's policy, and the
presigned grant binds both, so R2 refused any upload that differs (Flow 2).
Re-checking at consume would only matter for a provider that doesn't enforce
the signature. The server never inspects the bytes themselves, so there is
nothing else to validate.

### Why the asset never points at the upload's own key

The presigned grant stays valid until it expires, even after consume, so the
staging object can still be overwritten (same Content-Type and size, any
bytes). This is not a security boundary — the uploader already controls what
they upload — but copying to a separate key buys two things:

- **Automatic cleanup of abandoned uploads.** Uploads that are never
  consumed (cancelled, tab closed, consume failed) stay under `uploads/`,
  where an R2 lifecycle rule deletes them — no sweep job, no database check.
  If consumed assets also lived there, a lifecycle rule would delete them
  too.
- **Assets are immutable once consumed.** No grant covers a `media/` key, so
  an asset's bytes never change after consume. That makes long-lived
  `Cache-Control: immutable` serving safe, and gives any future processing
  (thumbnails, content checks) a stable object to work on.

The staging object is **not** deleted on consume. `ConsumeUpload` runs the
caller's `write` (e.g. `RestaurantRepository.SwapImage`, via
`RestaurantService.UpdateImage`) in the same transaction as the consume; if that transaction rolls back, the
upload row's deletion rolls back with it, and a retry needs the staging
object to still be there.

`ConsumeUpload` owns its transaction: the storage calls (stat + copy) run
first, outside any transaction, and only the DB writes — the consume,
`write`, and retiring whatever `write` displaced — run inside it. Callers
must therefore not wrap `ConsumeUpload` in their own `WithinTx`; anything
that has to commit atomically with the new asset goes in `write`. Staging objects are never served or
referenced once consumed; they are cleaned up by an R2 lifecycle rule on the
`uploads/` prefix (see "Deferred / not yet done").

**Return value**: the new asset's ID — the same ID `write` receives. The
asset ID is the only thing a caller ever stores (e.g. in a restaurant's
image column); the storage key, content type and the rest stay inside
`MediaService`.

**The `MediaFieldWriter` contract.** `ConsumeUpload` and `ClearMedia` (Flow 5)
take the same callback, `MediaFieldWriter(ctx, newID) (displaced, err)`: the
caller sets its own field to `newID` (nil clears it) and returns the asset
the field held before. The caller only reports what it displaced;
`MediaService` decides what happens to that asset, and retires it (Flow 5).
So no resource ever deletes media itself, and a new resource can't forget
to.

**Never trust the client's "upload succeeded" report.** Step 4 confirms an
object actually exists and reads its real metadata, rather than trusting
whatever the frontend claims. Two caveats worth knowing:

- The content-type is a **declared header, not sniffed content** — the
  signature guarantees the PUT carried the declared `Content-Type`, not that
  the bytes really are that format. It keeps disallowed types out, not
  adversarial content smuggled under an allowed type.
- Steps 1–2 are a fast path so a consumed or expired upload fails before
  ever touching the storage provider. The *authoritative*, race-safe version
  runs inside `MediaUploadRepository.Consume`'s conditional `DELETE` — see
  that method's doc comment for how it stays safe under two callers racing
  to consume the same upload.

## Flow 3b — purpose enforcement at consume time

`MediaService.ConsumeUpload` takes an `expectedPurpose mediaupload.Purpose`
parameter. When non-empty, it must match the purpose the session was
actually created with (`mediaupload.Purpose`, loaded from the session row)
or the call is rejected with `apperr.Invalid` (400) before the storage
provider is ever consulted.

This closes a real gap: without it, a caller could open a
`menu_item_image` upload session (10 MiB cap) and hand that same
`upload_id` to a feature that expects a `restaurant_logo` (5 MiB cap),
silently inheriting the wrong purpose's constraints. Every caller resolves
an upload on behalf of a specific attachment point — the Restaurant
integration below is the first one — and passes its own purpose here.
`""` (skipping the check) is only used by tests exercising the rest of
`ConsumeUpload`'s validation independently of purpose enforcement; there is
no real caller that needs it.

## Flow 4 — Restaurant logo / cover image as independent subresources

Restaurant is the first (and, per current scope, only) resource wired up to
this framework. It has two independent image slots — `logo_media_asset_id`
and `cover_image_media_asset_id` — each a nullable FK to `MediaAsset`,
resolved through `mediaupload.PurposeRestaurantLogo` /
`PurposeRestaurantCoverImage` respectively. They replaced the old
`logo_url`/`cover_image_url` raw-string columns entirely (a breaking schema
change, not a dual-write migration — there was no production data to
preserve). The client never sends a URL or a storage key for either slot,
only an `upload_id` obtained from that slot's own upload route.

Each slot is its own subresource, addressed by `dto.RestaurantImageSlot` —
an allow-list (`logo`, `cover`; see `dto.ParseRestaurantImageSlot`), never an
arbitrary client-supplied column name:

- `POST /restaurants/{id}/images/{slot}/uploads` — request a presigned
  upload for that slot (see Flow 1); the purpose is derived from the slot,
  never supplied by the client.
- `PUT /restaurants/{id}/images/{slot}` — assign the asset resolved from
  `upload_id` to that slot.
- `DELETE /restaurants/{id}/images/{slot}` — delete the asset assigned to
  that slot: its object is removed from storage, the slot is cleared, and
  the asset is soft-deleted.

Both live entirely outside `PATCH /restaurants/{id}`: an image assignment
and a plain-attribute update never share a request or a failure boundary.
Updating the name and replacing the logo are two independent HTTP calls,
each succeeding or failing on its own.

`RestaurantHandler` and `RestaurantRepository` know nothing about R2, S3, or
`MediaService` — all of that lives in `RestaurantService`, which is the only
caller of `MediaService` in this stage. This keeps the "never import R2/S3
code into Restaurant services" and "never pass raw object keys through
Restaurant handlers" rules structurally true rather than just documented.

### Create and the plain Update never touch media

`POST /restaurants` (`dto.CreateRestaurantRequest`) has no logo/cover fields
at all and never calls `MediaService`. `RestaurantService.Create` is a
plain pass-through to `RestaurantRepository.Create`. Likewise,
`dto.UpdateRestaurantRequest` (the body of `PATCH /restaurants/{id}`) has no
upload-ID fields — `RestaurantService.Update` is a plain pass-through to
`RestaurantRepository.Update` and never resolves an upload.

This is deliberate: it keeps a restaurant's plain-attribute writes
independent of R2/media health, and it means an API consumer only ever has
one way to attach an image (a follow-up call to its own slot endpoint), not
two competing ones that invite a fragile flow being built around whichever
happens to work.

The recommended client flow is therefore: `POST /restaurants` with plain
data (fast, and its success is independent of R2 entirely) → for each image
the user wants attached, `POST /restaurants/{id}/images/{slot}/uploads` →
upload to R2 → `PUT /restaurants/{id}/images/logo` or
`PUT /restaurants/{id}/images/cover` with that slot's `upload_id`. Each
image can be done independently and in any
order (including concurrently — see below), and a failed image attach only
needs *that* step retried, not restaurant creation or any other attribute
update.

### UpdateImage / ClearImage each own exactly one image slot

A restaurant is never expected to replace both images in the same request,
so both endpoints take the slot as a path parameter and only ever touch that
one column:

- `PUT /restaurants/{id}/images/{slot}` (`dto.UpdateRestaurantImageRequest{upload_id}`)
  → `RestaurantHandler.UpdateRestaurantImage` → `RestaurantService.UpdateImage`
- `DELETE /restaurants/{id}/images/{slot}` →
  `RestaurantHandler.DeleteRestaurantImage` → `RestaurantService.ClearImage`

Attaching a restaurant's first-ever logo and replacing an existing one go
through the exact same `UpdateImage` call. Replacing simply displaces an
asset where a first attach displaces nothing, so there is no "first attach"
special case.
Because each call only ever writes its own slot's column, calling both slots
concurrently against the same restaurant (e.g. the logo and cover image
uploaded independently) is safe — there's no read-modify-write overlap
between them.

Both run through the shared media-slot helpers (see "Adding media to a
resource" below): `RestaurantService` delegates to its `mediaSlots`, whose
writer calls `RestaurantRepository.SwapImage(ctx, id, slot, newID)`. That
reads what the slot holds, writes `newID` (or clears it for nil), and
returns the previous asset. The restaurant declares its slots and columns;
it never deletes media.

`UpdateImage`:

```
1. AuthorizeOwnership
2. MediaService.ConsumeUpload(ctx, actor, uploadID, expectedPurpose, writer)
     - resolves and checks the upload, verifies the object, copies it to its
       final key, and enforces the matching purpose (Flow 3, Flow 3b)
     - in one transaction: create the asset, run writer (SwapImage to the
       new asset), soft-delete the asset it displaced
     - after commit: delete the displaced asset's object, best effort
3. GetByID to return the updated restaurant
```

`ClearImage`:

```
1. AuthorizeOwnership
2. MediaService.ClearMedia(ctx, writer) — Flow 5
     - in one transaction: run writer (SwapImage to nil), soft-delete the
       asset it displaced
     - after commit: delete that asset's object, best effort
3. GetByID to return the updated restaurant
```

Clearing an empty slot displaces nothing, so it just succeeds.

How each failure point plays out:

- **Plain-attribute update**: `PATCH /restaurants/{id}` never touches an
  image slot, and `MediaService` is never called from that path.
- **Consuming the upload fails** (purpose mismatch, an expired upload, a
  missing object, an already-consumed upload): nothing is written; the slot
  keeps its current image.
- **The transaction fails** (database error, restaurant not found): it rolls
  back as a whole. The slot keeps its current image and that asset stays
  active. For `UpdateImage` the upload is pending again and can be retried;
  the `media/` copy is kept and a retry overwrites it (Flow 3, "Failed
  consumes and retries").
- **Deleting the displaced object fails after commit**: the request still
  succeeds, because the slot change is already committed. The error is
  logged, and the object is left in R2 with its asset row soft-deleted, so
  it can be found and removed later (see "Deferred / not yet done").
- **Two writes to the same slot at the same time**: accepted, not guarded.
  `SwapImage` doesn't lock the row, so both can report the same previous
  asset; that asset is retired once, and the asset written by the swap that
  commits first is left unreferenced but still active. Images are rarely
  changed, and only by the owner. See the comment on `SwapImage`.

### Idempotency

- **`DELETE .../images/{slot}`** is idempotent: clearing an already-empty
  slot displaces nothing and returns the restaurant unchanged.
- **`PUT .../images/{slot}`** is not idempotent under retry: consuming an
  upload deletes it (see "Data model" above), so retrying the exact same
  request (same `upload_id`) after an earlier attempt already consumed it
  gets 404 "media upload not found", even if that earlier attempt's response
  never reached the client — the image *is* attached in that case. Clients
  must request a fresh upload to retry an image attach.

### Display URLs

`dto.Restaurant` exposes only derived, read-only `logo_url` /
`cover_image_url` strings — never the asset ID and never the storage key.
The client has no use for the `MediaAsset` ID itself, only the image it
resolves to, so `dto.Restaurant` doesn't carry the asset IDs at all. Which
column stores which slot is known only to `RestaurantRepository` (its
`restaurantImageSlots` table); `SwapImage` is the only method that reads or
writes a slot's asset ID.
`RestaurantRepository` builds the URLs from `R2Config.PublicBaseURL`
plus the attached `MediaAsset.StorageKey`,
loaded via ent's `WithLogoAsset()`/`WithCoverImageAsset()` edge
eager-loading on every read path (`GetByID`, `GetAllForUser`, the re-read
`Create`/`Update` do after writing, and the `GetByID` that `UpdateImage` /
`ClearImage` return). If
`PublicBaseURL` isn't configured, both URL fields are simply omitted.

### Schema migration note

The old `logo_url`/`cover_image_url` string columns were dropped outright
(`internal/ent/schema/restaurant.go`), not kept alongside the new FK
columns. `cmd/migrate apply` uses ent's declarative schema sync with
`migrate.WithDropColumn(true)`, so running it against a database that still
has the old columns will drop them along with any data in them.

## Flow 5 — retiring displaced media (`ClearMedia`, and replace in `ConsumeUpload`)

Whenever a caller's `MediaFieldWriter` reports a displaced asset — a clear
through `MediaService.ClearMedia(ctx, write)`, or a replace through
`ConsumeUpload` — `MediaService` retires it the same way:

```
In the caller's write transaction:
  1. displaced := write(ctx, newID)         (newID is nil for ClearMedia)
  2. if displaced: MediaAssetRepository.GetByID(displaced)
       - missing or already deleted → skip; nothing to retire
  3. MediaAssetRepository.Delete(displaced) — soft-delete (status = deleted)
After commit (best effort, request cancellation ignored):
  4. StorageProvider.DeleteObject(displaced's storage key)
       - on failure: log it and still succeed
```

Neither method may be called inside another transaction (the transactor
rules: no external side effects inside `WithinTx`).

**Why storage goes last.** For a replace there's no other safe order:
deleting the old object before the new asset is committed would leave a
broken image if the attach then failed. Clear follows the same order so the
feature has one rule. The database is always consistent: a displaced asset
is soft-deleted in the same transaction that stops referencing it, so there
are never active-but-unreferenced rows from a successful write. The only
thing a failure can leave behind is an object in R2 whose asset row is
already soft-deleted. Users never see it, and it is easy to find later
(soft-deleted rows whose object still exists). Step 4 drops the request's
cancellation so a client disconnecting right after the commit doesn't cut
the cleanup short.

`ClearMedia` performs **no authorization check of its own**, and takes no
`actor`: there is nowhere to record who deleted an asset, and the caller has
already authorized the request.

This is deliberate, not an oversight: callers reach a specific asset through
a resource (a menu item, a restaurant) that has already authorized the actor
against *that resource's own* ownership/restaurant scope, per the schema
comment on `MediaAsset.uploaded_by_user_id` (see "Data model" above). Adding
a redundant uploader-ownership check here would be actively wrong once
assets are shared/reassigned across resources — it would block a legitimate
resource-owner deletion just because they didn't personally upload the file.

Note this is a different situation from staging cleanup: the `uploads/`
lifecycle rule only removes staging objects, while retiring an asset deletes
a *finalized* asset's object under `media/`.

## Adding media to a resource

Every resource with media fields follows the Restaurant pattern. The
behaviour is shared; each resource only declares what is specific to it.

**Shared, written once:**

| Where | What it does |
|---|---|
| `MediaService` | Uploads, consume, retiring displaced assets, storage, transactions, failure policy (Flows 1–5) |
| `services/media_slots.go`, `mediaSlots[Slot, R]` | The request-upload / attach / clear flow: authorize → look up the slot's purpose → call `MediaService` with a writer → reload the resource |
| `repos/media_slots.go`, `mediaSlotTable[Slot, E, M]` | The swap: load the row, read the slot's current asset, write the new one (or clear it), return the previous |

**Declared per resource** (using `MenuItem` as an example):

1. **Schema:** a nullable `*_media_asset_id` UUID field per slot, with an
   edge to `MediaAsset`. Regenerate ent.
2. **Purposes:** a `mediaupload.Purpose` enum value per slot, plus its
   `purposeConstraints` entry in `MediaService` (Purpose policy).
3. **Slot type:** a DTO slot type (`dto.MenuItemImageSlot`) with a
   `Parse...` function for the handler. A resource with a single image still
   gets a one-value slot type, so it fits the same helpers.
4. **Repo:** a `mediaSlotTable` declaring each slot's column (`get`/`set`/
   `clear`) and how to `load`/`update` the row, plus a one-line `SwapImage`
   that calls its `swap`.
5. **Service:** a slot → purpose map, and a `mediaSlots` built in the
   constructor from the media service, that map, the resource's
   authorization check, `repo.SwapImage` and `repo.GetByID`. The service's
   `CreateImageUpload`/`UpdateImage`/`ClearImage` methods are one-line
   delegations.
6. **Handlers and routes:** three thin handlers (`POST .../uploads`, `PUT`,
   `DELETE`) with their own swag annotations. These stay per resource:
   swag needs an annotation block on each handler function.
7. **Display:** build the URL fields from the eager-loaded asset edges, as
   `RestaurantRepository.buildAssetURL` does.

What is *not* shared on purpose: authorization (each resource has its own
ownership rules) and the declarations above. If a resource needs several
images in one field (a gallery), this slot model doesn't fit: a slot holds
one asset. That would need a different design, such as an attachments table.

## Error mapping

Same sentinels/HTTP mapping as everywhere else in the API (see
`documentation/ErrorHandlingFramework.md`) — `MediaService` constructs
these, and the calling handler (e.g. `RestaurantHandler`) never inspects
error content itself:

| Situation | Sentinel | HTTP |
|-----------|----------|------|
| Unknown purpose, declared content-type/size violates the purpose's policy (Flow 1, step 6), upload's purpose doesn't match the caller's expected purpose (Flow 3b) | `apperr.ErrInvalid` | 400 |
| Malformed upload ID or restaurant ID in the URL path, unrecognized `:slot` (anything other than `logo`/`cover`) | none — handler-level `utils.WriteBadRequest` | 400 |
| Upload is unknown, owned by someone else, or already consumed (consuming deletes the row, so all three look the same) | `apperr.ErrNotFound` | 404 |
| Upload expired, or no object uploaded yet | `apperr.ErrConflict` | 409 |
| Actor fails `authz.PolicyAuthorizer` (self-ownership check) | `apperr.ErrForbidden` | 404 (never 403 — see error-handling doc) |
| Missing/invalid `Authorization` header | `apperr.ErrUnauthorized` (via JWT middleware) | 401 |
| Anything else (provider/network failure, unexpected bug, including the object-key self-check) | none — opaque `error` | 500, generic fallback message; real error only logged server-side |

## Configuration (`internal/config/r2Config.go`)

Two independently-configurable expiries, easy to confuse:

| Field | Env var | Default | Meaning |
|-------|---------|---------|---------|
| `MaxGrantExpiry` | `R2_MAX_GRANT_EXPIRY` | 15m | **Provider-side cap.** `r2storage.Provider.CreateUploadGrant` clamps any requested expiry to this, regardless of what's asked for. |
| `UploadGrantExpiry` | `R2_UPLOAD_GRANT_EXPIRY` | 15m | **Application-level default.** What `MediaService.CreateUpload` actually requests. Independent of the cap above — tunable without touching provider settings. |

`R2Config.Validate()` requires both to be positive, plus the usual
account/credential/bucket fields.

## API surface today

| Method | Path | Auth | Handler |
|--------|------|------|---------|
| `POST` | `/api/restaurants/{id}/images/{slot}/uploads` | JWT required | `RestaurantHandler.CreateRestaurantImageUpload` |
| `PUT` | `/api/restaurants/{id}/images/{slot}` | JWT required | `RestaurantHandler.UpdateRestaurantImage` |
| `DELETE` | `/api/restaurants/{id}/images/{slot}` | JWT required | `RestaurantHandler.DeleteRestaurantImage` |

There is deliberately no generic, resource-agnostic "create an upload" or
"finalize this upload" route: every upload purpose is always attached to a
specific resource, so both `MediaService.CreateUpload` and
`MediaService.ConsumeUpload` are only ever invoked internally, as steps
inside that resource's own flow. The Restaurant image-slot routes are
ordinary resource verbs against a subresource: `POST .../uploads` requests
a presigned grant for that slot, `PUT` assigns (replacing whatever was
there, consuming the upload as part of the same request), `DELETE`
detaches — see Flow 4.

`ClearMedia` has no HTTP route of its own. Its only caller is
`RestaurantService.ClearImage`, behind `DELETE .../images/{slot}`.

## Edge cases and error handling

What happens at each point the upload flow can go off the happy path. The
details live in the flows above; this is the index.

| Scenario | What happens |
|----------|--------------|
| Declared `content_type`/`size_bytes` outside the purpose's policy | `CreateUpload` rejects with 400; no grant, no row (Flow 1). |
| Client never uses the presigned URL | The `media_uploads` row stays past `expires_at`; consume is refused (409 from the expiry check, or 404 if it expires mid-consume). The row is clutter until the expired-upload sweep exists (see "Deferred / not yet done"). |
| PUT with a different Content-Type or size than declared | R2 refuses it (403) because both are signed into the URL; nothing is stored. A consume then returns 409 "no object has been uploaded". The client can PUT again correctly while the URL is valid, or request a new upload. |
| PUT with the declared Content-Type and size but bytes that aren't that type | **Not caught.** R2 checks only the headers and the server never reads the bytes, so the asset is created. See "No content verification" under "Deferred / not yet done". |
| Consume called before anything was uploaded | `StatObject` finds nothing; 409. The upload stays pending and can be consumed once the PUT lands. |
| Upload consumed against the wrong purpose (e.g. a logo upload into the cover slot) | 400, before any storage call (Flow 3b). |
| Someone other than the owner consumes the upload | 404, indistinguishable from an unknown upload. |
| Consume called twice | The first consume deletes the row, so the second gets 404. |
| Two consumes race | Both copy to the same `final_key`; only one conditional `DELETE` matches the row, the other gets 404 and rolls back. See the accepted overwrite edge case under "Failed consumes and retries". |
| Consume fails after the copy (DB error, `write` error) | The transaction rolls back and the row comes back; the copy stays at `final_key`. A retry overwrites the same key. If never retried, the copy waits for the sweep (Flow 3, "Failed consumes and retries"). |
| Client PUTs to the staging key again after consuming | Allowed until the grant expires, but harmless: the asset is a separate copy under `media/` (see "Why the asset never points at the upload's own key"). |
| Uploaded but never consumed | The row behaves as in the unused-URL case; the staging object is removed by the `uploads/` lifecycle rule, if the bucket has one. |
| Successfully consumed | The upload row is deleted. The staging object is left behind for the lifecycle rule. |
| Restaurant image replaced or cleared | The slot is written and the displaced asset soft-deleted in one transaction; its object is deleted from R2 after commit (Flow 4, Flow 5). |
| Deleting the displaced object fails after commit | The request still succeeds. The error is logged; the object stays in R2 with its asset row soft-deleted (Flow 5). |
| Two writes to the same slot at the same time | Accepted, not guarded: the asset written by the swap that commits first is left unreferenced but still active (Flow 4). |
| Restaurant deleted | Its assets stay `active` and their objects stay in R2 (see "Deferred / not yet done"). |

## Security properties

- A finalized asset can never be overwritten through a presigned grant —
  grants only cover `uploads/` staging keys, and the asset is a copy under
  `media/` (Flow 3, step 7).
- The client can never choose or influence the storage object key — both
  staging and final keys are generated server-side, never derived from
  a client-supplied filename. `internal/r2storage/mapping.go`'s `toS3Key`
  additionally rejects any key starting with `/` or containing a `..`
  segment before it reaches an S3 call — defense-in-depth against a bug in
  our own key generation, not a client-facing control.
- The storage object key is never returned to the client either — it isn't
  needed (the client only ever refers to an upload by `upload_id`), and
  keeping it server-only reduces what a client could infer about internal
  storage layout.
- The server's own R2 credentials (account ID, access key, secret) never
  appear in any request or response — only a scoped, time-limited presigned
  URL does, which is the entire point of the presigned-URL pattern.
- Handlers never log response bodies (gin's request logger logs
  method/path/status/latency only), so presigned URLs are never written to
  logs by this code path.
- A client's claim that an upload "succeeded" is never trusted — see Flow 3.

## Deferred / not yet done

- **Staging cleanup is a bucket lifecycle rule, configured outside the
  code.** Every upload leaves its `uploads/` staging object behind (consumed
  or not — see Flow 3). The R2 bucket needs an object lifecycle rule that
  deletes objects under the `uploads/` prefix after 1 day (R2 lifecycle
  rules work in whole days, so this is the shortest possible); without it,
  staging objects accumulate indefinitely. Nothing in the code checks that
  the rule exists, so confirm it on each bucket (dev and production alike).

- **No content verification.** `Content-Type` is whatever the client
  declared, and R2 only checks the header, so a client can upload any bytes
  labelled `image/png` at the declared size. Nothing on the server reads the
  bytes. A fix would read the first bytes of the staging object on consume
  (a ranged GET) and check them with `http.DetectContentType` against the
  declared type before copying.

- **No sweep for abandoned uploads.** Consumed uploads are deleted, but an
  upload that is never consumed keeps its row past `expires_at` forever,
  along with any copy a failed consume left at its `final_key`. The sweep
  should, for each row with `expires_at < now() - 1h` (indexed):
  `DeleteObject(final_key)` (a no-op if nothing was ever copied), then delete
  the row. The hour of margin covers a consume that was mid-commit at expiry.
  Until the sweep exists nothing is lost: every stray copy is still recorded
  on its upload row.
- **No retry for objects whose delete failed after commit.** A failed
  storage delete in Flow 5 step 4 is only logged; the object stays in R2
  with its asset row soft-deleted. A sweep over `status = deleted` rows
  could retry those deletes.
- **Deleting a restaurant leaves its assets behind.** Restaurant delete
  needs to retire its logo and cover assets the same way: a writer that
  removes the row and reports both image IDs as displaced (TODO on
  `RestaurantService`).
- **No sweep for orphaned active assets.** The accepted concurrent-swap race
  (Flow 4) can leave an active asset nothing references. Nothing finds
  these yet.
- **Only Restaurant is integrated.** `MenuItem.image_url` (and any future
  resource) still stores/accepts a raw URL and does not go through this
  framework — migrating it would repeat Flow 4's schema-change + service
  work for that entity, deliberately not done as part of this stage.
- **Purpose policy (`purposeConstraints`) is not config-driven** — adding a
  new purpose is a code change (ent enum + constraints map), by design (see
  "Purpose policy" above).
