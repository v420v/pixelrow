# Redis keys

A Redis connection lists its databases, and each the patterns of its keys. A pattern opens the keys it matches as rows.

## Sub-features

- The tree: `db0`, which opens by itself, then `*` for every key and a pattern for each prefix, as `session:*` and `user:*`.
- The line under the rows: `First 1,000 rows, reading stopped`, as the scan ends at 1,000 keys.
- The rows cannot be edited, and the line says **Read-only**.

## How to get to it (user POV)

1. Click the space **Shop**, and the connection `cache`.
2. Click `*`, or a pattern, under `db0`.

## Driving it with dev/verify

```
click Shop
click cache
see cache: Connected
see session:*
click *
see First 1,000 rows, reading stopped
```

`journeys/redis.steps` runs the whole way from a fresh window.

## Gotchas

- `db0` opens by itself once the connection is made. A click on it closes it, and `*` is gone: wait with `see session:*` and click the pattern.
- `db0` holds 1,191 keys, which is more than a scan reads.
- The server gives its keys in an order of its own, which another start of it changes. Click the heading `key` to sort them before a `shot` that is to be the same each time.
- The keys of `session:*` expire, so their seconds count down from one run to the next. `user:*` does not.
- The tab is named `cache *`.
