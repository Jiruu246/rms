# Media Upload Framework

How images get into the system, how they are replaced and removed, and what
happens when something fails along the way.

This document covers behaviour and the reasons behind it. For names, limits,
routes and configuration, see the code and the API docs.

## Overview

Clients upload files **directly to object storage** (Cloudflare R2) using a
short-lived presigned URL. The server never handles the file bytes. It decides
what may be uploaded, issues the URL, and checks with storage that the file
arrived before attaching it to anything.

```
Client                      Server                      Storage
  |-- 1. request upload ----->|                            |
  |<---- presigned URL -------|                            |
  |-- 2. upload file ------------------------------------->|
  |-- 3. attach upload ------>|-- check, copy to final --->|
  |<---- updated resource ----|                            |
```

## Concepts

- **Upload:** a pending, single-use permission for one user to upload one file
  for one purpose. It expires, and it is gone once attached.
- **Asset:** a finished file that a resource can use. Its content never changes.
- **Slot:** a named place on a resource that holds at most one image, such as a
  restaurant's logo or cover, or a menu item's main image.
- **Purpose:** what the image is for. It determines the allowed file types and
  maximum size, and is derived from the slot, never sent by the client.
- **Staging and final locations:** clients can only write to staging. Attaching
  an upload copies the file to its final location, which no client can write to.
  Storage expires staging files automatically.

## Responsibilities

- **The resource** (restaurant, menu item) decides who may change its images and
  which slots it has.
- **The media service** owns everything else: upload rules, storage, retiring old
  images and handling failures. It is internal, with no routes of its own.
- **The storage provider** sits behind a provider-neutral interface, so nothing
  outside it knows about R2.

A new resource type gets media support by declaring its slots, their purposes and
its authorization rule. The rest is shared. A slot holds one image, so a gallery
would need a different design.

## Flows

### Request an upload

The server authorizes the user, checks the declared file type and size against
the purpose, and returns a presigned URL that only accepts that type and size.

### Attach an image (new or replacement)

1. Check that the upload is valid for this user and slot, and that the file is in
   storage.
2. Copy the file to its final location.
3. In one transaction, use up the upload, create the asset, put it in the slot,
   and retire the image it replaces, if any.
4. After the commit, delete the replaced file from storage.

This all happens within the request, so the image is ready when it returns.

### Remove an image

1. Find which asset the slot holds. If it is empty, there is nothing to do.
2. Delete the file from storage. If that fails, stop; nothing has changed.
3. In one transaction, mark the asset as deleted and empty the slot, so a slot
   never points to a deleted asset.

The slot side knows which asset to remove; the media service only knows how to
delete an asset.

## When to delete the file

**If the user asked to remove the image, delete the file first. If the image is
being replaced, delete the old file last, after the commit.**

- **Replace** can't delete first: if the database then failed, the user would lose
  the old image without getting the new one.
- **Remove** can: if the database then fails, the image is broken, but the user
  wanted it gone and can retry. In return, a storage failure is reported instead
  of silently leaving a public file behind.

Storage is never called inside a transaction, because that would hold a database
connection and row locks for as long as storage takes to answer.

## What happens when something fails

### Attaching or replacing

| What fails | What the user sees | What is left behind | Recovery |
|---|---|---|---|
| Checking or copying the file | Error; the slot is unchanged | At most an unused copy in the final location | Retry the same upload until it expires |
| A database write or the commit | Error; the slot is unchanged and any old image still works | An unused copy in the final location | Retry the same upload; it overwrites the copy |
| Deleting the old file after a replace | Success; the new image is live | The old file, still public | None today (case 1 below) |

### Removing

| What fails | What the user sees | What is left behind | Recovery |
|---|---|---|---|
| Deleting the file | Error; nothing changed | Nothing extra | Retry |
| The database transaction after that | Error; the slot is still filled but its **image is broken** | Nothing extra | Retry; deleting a missing file is not an error |
| Deleting a menu item, after its images were removed | Error; the item is still there **without its images** | Nothing extra | Retry the delete |

An error doesn't always mean nothing happened: a timeout can hide a storage delete
or a commit that went through. After an unclear failure, clients should reload the
resource.

## Edge cases

| Scenario | What happens |
|---|---|
| The file's type or size differs from what was declared | Storage refuses it. The client can upload again until the URL expires. |
| The declared type is right but the content is something else | **Not caught.** See "Known gaps". |
| Attaching before the file is uploaded | Refused; the upload stays pending. |
| Attaching an expired upload | Refused; the client requests a new one. |
| Attaching an upload made for a different purpose | Refused, so one purpose's limits can't be used for another. |
| Attaching someone else's upload | Looks the same as an upload that doesn't exist. |
| Attaching the same upload twice, even at the same time | Only one succeeds. The other is told the upload doesn't exist, so a client that lost the first response should reload before trying again. |
| Uploading again to the same URL after attaching | Harmless; the asset is a separate copy. |
| An upload is never attached | Storage expires the staging file. The upload's database record stays. |
| Clearing an empty slot | Succeeds and changes nothing. |
| Storage is down when deleting a menu item | The delete fails if the item has an image. The owner can still mark the item unavailable. |
| Restoring a deleted menu item | It would come back without its image, which can't be recovered. |
| Two changes to the same slot at the same time | Not guarded; one image can be left unused (case 3 below). |
| Attaching an image while its menu item is being deleted | Not guarded; the image can stay attached to the deleted item (case 4 below). |

## Leftover files

Staging files are not a concern, because storage expires them. Four rare cases
leave a file in its **final location** that nothing removes. None of them shows
the user a wrong or broken image, and the database always keeps a record of the
file, so it can be found and cleaned up later.

| # | Case | Was the file public? | How to resolve it |
|---|---|---|---|
| 1 | **Replace:** the new image is live, but deleting the old file failed or the server crashed first | Yes, and it still is | Delete the files of retired assets |
| 2 | **New or replace:** the file was copied, the database step failed, and the user never successfully retried | No, its address was never shared | Delete the copies of expired uploads, then their records |
| 3 | **Simultaneous changes to one slot** | Possibly, briefly | Prevent it by refusing the second change |
| 4 | **Attaching while the menu item is being deleted** | Possibly, and it still is | Clear the images still attached to deleted items |

**Decision: no cleanup job, outbox or change-data-capture for now.** They would only
tidy up leftover files, never fix something a user sees. Reconsider if:

- deleted images must provably disappear;
- failed deletes show up regularly in the logs; or
- other background work justifies a shared job system.

When we come back to this:

- **Case 1** needs a way to record that a file is really gone. Otherwise a job
  would retry every retired asset forever.
- **Case 2** is safe to clean up some time after expiry: while the upload's record
  exists, no asset uses that copy. Delete the file before the record, because the
  record is the only trace of it.
- **Case 3** should be prevented, not swept. A sweep must know every place that can
  hold an image, and missing one would delete images that are in use.

## Design rules

- **Never trust the client's word.** The server confirms with storage that the file
  exists before attaching it.
- **Clients never choose or see storage locations.** They get an upload ID, then a
  display URL.
- **Images are separate from other edits.** Creating or updating a resource never
  touches its images, so those requests don't depend on storage being up.
- **Access follows the resource, not the uploader.** Whoever may manage the
  restaurant or item may change its images, whoever uploaded them.
- **No SVG.** It can contain scripts, and images are shown to other users.
- **The media service owns its transactions.** Don't call it from inside another
  one, or the delete order above no longer holds.

## Known gaps

- **Staging expiry is set up on the storage bucket, not in code.** Every bucket
  needs a lifecycle rule that deletes files under `uploads/` after one day.
  Nothing checks that the rule exists, so confirm it for every environment.
- **File contents are not verified.** A client can upload any bytes labelled as an
  allowed image type.
- **Deleting a restaurant leaves its images behind**, both the files and their
  records.
- **Modifier option images don't use this framework yet.** They still accept a raw
  URL.
