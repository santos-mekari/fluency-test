# Root Cause Analysis

The **`anniversary-cashback-distribution`** background job, launched at **08:05 AM GMT+7** on March 10, 2026, bulk-inserted cashback top-up transactions for **1,000,000 users** in batches of 200,000 into the `transactions` table. The PostgreSQL RDS instance (214 GB disk) was **already 98% full** before the job started, with only ~4 GiB free. After successfully inserting 600,000 rows (~10 GiB of data including WAL), the disk reached **0 bytes free at ~08:13 AM**, causing PostgreSQL to reject **all subsequent read and write operations** with error code **`sqlstate=53100` (disk_full)**.

This single root cause explains all three reported symptoms:

| Symptom | Cause |
|---|---|
| All state-changing transactions fail (top-up, purchase, withdrawal) | `INSERT`/`UPDATE` operations cannot write to a full disk — all return HTTP 500 with `sqlstate=53100` |
| Balance & recent transactions work for **some** users but fail for others | Balances and last-5 transactions are cached in Redis. **Cache hits** are served from Redis successfully; **cache misses** fall through to PostgreSQL, which fails with `sqlstate=53100` |
| Full transaction history has **100% failure** | The `/wallet/transactions` endpoint always queries PostgreSQL directly (not cached in Redis) — every request hits the full disk and fails |

# Timeline & Evidences

| Time (GMT+7) | Event | Evidence Source |
|---|---|---|
| 08:00 | Disk 98% full: 210 GiB used, **~4 GiB free** out of 214 GiB. CPU 24%, Memory 56%, active connections ~30 | `postgresql_storage_free_bytes=4294967296`, `postgresql_storage_used_bytes=210453397504`, `alicloud_rds_cpu_utilization=24`, `postgresql_connections_active=30` |
| 08:05 | `anniversary-cashback-distribution` job starts on pod `wallet-background-worker-7bb9c6d8f5-k2m4`: `total_users=1000000`, `batch_size=200000` | Loki INFO: `job started job=anniversary-cashback-distribution` |
| 08:06–08:12 | Batch inserts drive RDS CPU to **97%**, IOPS from 1,500 to **10,800**, active connections from 30 to **65** | `alicloud_rds_cpu_utilization`, `alicloud_rds_data_disk_iops`, `postgresql_connections_active` |
| 08:07 | Batch 1 complete: `processed=200000`. Disk free drops to ~3.5 GiB | Loki INFO: `job progress processed=200000` |
| 08:09 | Batch 2 complete: `processed=400000`. Disk free ~2.5 GiB | Loki INFO: `job progress processed=400000` |
| 08:11 | Batch 3 complete: `processed=600000`. Disk free ~0.25 GiB | Loki INFO: `job progress processed=600000`, `postgresql_storage_free_bytes=268435456` |
| **08:13:00** | **Disk reaches 0 bytes free.** `postgresql_storage_used_bytes=214748364800` (100%). All PostgreSQL write AND read operations begin failing with `sqlstate=53100` | `postgresql_storage_free_bytes=0` |
| 08:13:02 | Batch job fails at `batch_start=600001, attempt=0`: `sqlstate=53100` on INSERT INTO transactions | Loki ERROR: `wallet-background-worker-...k2m4` |
| 08:13:17 | First HTTP failure: `POST /wallet/top-up` returns 500 for `usr-3209` — `sqlstate=53100` | Loki ERROR: `wallet-http-service-...a1b2` |
| 08:14:08 | `POST /wallet/purchase` fails for `usr-1047` — `sqlstate=53100` | Loki ERROR: `wallet-http-service-...c3d4` |
| 08:15:10 | `GET /wallet/summary` fails on **cache miss** (`cache_status=miss, source=database`) — DB cannot serve fallback read | Loki ERROR: `wallet-http-service-...c3d4` |
| 08:16:02 | `GET /wallet/transactions` fails — this endpoint always queries DB directly, no cache | Loki ERROR: `wallet-http-service-...a1b2` |
| 08:16:38 | Unrelated job `expired-hold-release` also fails with `sqlstate=53100` | Loki ERROR: `wallet-background-worker-...p9q7` |
| 08:19:05 | `POST /wallet/withdraw` fails — `sqlstate=53100` | Loki ERROR: `wallet-http-service-...c3d4` |
| 08:13–08:45 | Batch job retries with exponential backoff (attempts 0 through 6), all fail immediately — disk remains at 0 bytes free | Loki ERROR + INFO retry logs on `...k2m4` |
| 08:28:42 | `settlement-reconcile` job also fails with `sqlstate=53100` | Loki ERROR: `wallet-background-worker-...p9q7` |
| 08:45:00 | `POST /wallet/top-up` still failing — `sqlstate=53100` for `usr-1102` (end of incident window) | Loki ERROR: `wallet-http-service-...c3d4` |

**Systems confirmed healthy during the incident:**
- **Redis**: Memory stable at ~1 GiB / 2 GiB, connected clients steady at 118–136, no eviction or slow commands. Cache hits continued serving balance/recent-transaction reads for users with warm cache entries.
- **Kubernetes pods**: No OOMKill or CrashLoopBackOff events. Zero restarts on http-service pods. One restart on worker pod `k2m4` (1→2), likely from job failure — not resource exhaustion.

# Recommended Action Items

### Immediate Resolution
1. **Expand the RDS disk** via the Alicloud console (e.g., from 214 GiB to 500 GiB) to restore all database operations immediately. Alternatively, free disk by running `VACUUM FULL` on large tables and clearing accumulated WAL files.
2. **Stop the `anniversary-cashback-distribution` job** to prevent further retry attempts from consuming resources once disk space is recovered.
3. **Verify data consistency** for the 600,000 users who received cashback inserts into `transactions` — confirm the corresponding `wallet.balance` updates were also committed, or flag partial-apply users for reconciliation.
4. **Invalidate stale Redis cache entries** for affected users, since cached balances may not reflect the partially-applied cashback state.

### Preventive Measures
5. **Add disk usage alerting on the RDS instance** at 80% (warning) and 90% (critical) thresholds. The disk was already 98% full before the incident — this should have triggered an alert days earlier.
6. **Implement pre-flight checks for batch jobs**: Before launching bulk inserts, estimate required disk space (`row_count × avg_row_size × WAL_overhead_factor`) and abort if insufficient free space exists.
7. **Reduce batch sizes and add throttling**: The job inserted 600K rows in ~8 minutes with 200K-row batches. Use smaller batches (10K–50K) with inter-batch pauses to reduce IOPS/CPU spikes and allow monitoring to catch disk growth.
8. **Schedule large batch operations during off-peak hours** with a defined maintenance window, not during business hours (08:00 AM).
9. **Handle `sqlstate=53100` gracefully in the application**: Implement a circuit breaker so that when disk-full errors are detected, the application returns a user-friendly "service temporarily unavailable" response instead of generic 500 errors, and triggers an ops alert.
10. **Implement a data retention or archival policy**: With ~82 GiB of application data on a 214 GiB disk (leaving ~128 GiB for WAL, indexes, and temp files), evaluate whether old transactions can be archived to cold storage or the table can be partitioned by date to manage growth.
