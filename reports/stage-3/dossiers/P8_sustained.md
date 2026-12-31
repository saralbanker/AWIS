# Phase 8 Dossier — Sustained Mixed Workload Stability

- **Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00`
- **Binary SHA-256:** `81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772`

Each batch submitted 5 distinct workflows: 8-step sequential, 4-arm parallel fork, signal wait+deliver, retry-then-succeed, and linear compensation.

## Sustained 60s Run (`7,980` completed, `0` unexpected, avg `132.897` inst/s, stderr log `24.88` MB)

| Elapsed s | Cum Done | Window TPS | Tick P50 ms | Lat P50 ms | Lat P95 ms | RSS MB | HeapAlloc MB | Goroutines | FDs | DB MB | WAL MB |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 10.0 | 1,845 | 183.94 | 1.89 | 18.52 | 31.12 | 26.8 | 1.52 | 2 | 14 | 9.25 | 3.96 |
| 20.0 | 3,365 | 152.11 | 2.29 | 20.70 | 40.04 | 26.7 | 1.83 | 2 | 14 | 16.77 | 3.97 |
| 30.0 | 4,645 | 128.15 | 2.65 | 24.67 | 48.74 | 27.2 | 2.35 | 2 | 14 | 23.18 | 3.99 |
| 40.1 | 6,005 | 135.01 | 2.91 | 23.20 | 40.51 | 28.4 | 2.54 | 2 | 14 | 30.00 | 3.99 |
| 50.0 | 7,110 | 111.13 | 3.97 | 26.42 | 49.42 | 29.1 | 2.97 | 2 | 14 | 35.53 | 3.99 |
| 60.0 | 7,980 | 86.99 | 4.76 | 30.50 | 66.97 | 31.1 | 3.57 | 2 | 14 | 39.86 | 3.99 |

## Sustained 180s Run (`16,535` completed, `0` unexpected, avg `91.78` inst/s, stderr log `51.55` MB)

| Elapsed s | Cum Done | Window TPS | Tick P50 ms | Lat P50 ms | Lat P95 ms | RSS MB | HeapAlloc MB | Goroutines | FDs | DB MB | WAL MB |
|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| 30.1 | 4,700 | 156.28 | 2.19 | 20.20 | 43.25 | 27.1 | 2.39 | 2 | 14 | 23.45 | 3.96 |
| 60.1 | 7,940 | 108.07 | 3.92 | 26.62 | 56.90 | 30.8 | 3.57 | 2 | 14 | 39.70 | 3.96 |
| 90.0 | 10,480 | 84.78 | 5.41 | 31.43 | 64.35 | 31.3 | 4.06 | 2 | 14 | 52.32 | 3.96 |
| 120.1 | 12,715 | 74.37 | 6.42 | 34.40 | 70.97 | 31.5 | 4.39 | 2 | 14 | 63.65 | 3.97 |
| 150.1 | 14,700 | 66.12 | 7.18 | 37.95 | 79.43 | 34.1 | 5.61 | 2 | 14 | 73.44 | 3.97 |
| 180.2 | 16,535 | 61.05 | 8.08 | 39.39 | 84.25 | 37.6 | 6.26 | 2 | 14 | 82.63 | 3.97 |

