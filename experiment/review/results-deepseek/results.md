| Diff | Reviewer | Time | Cost | Caught | False positives | Clean runs |
|---|---|---:|---:|---:|---:|---:|
| small (38 lines) | sloglint | 0.60 s | $0 | 2/2 | 0 | - |
| small (38 lines) | Pi + Kimi K3.1 Pro, 10 runs | 3.2 s (2.4–4.0) | $0.045 total, 0.0043 (0.0031–0.0066) per run | 2/2 | 0 | 10/10 |
| medium (190 lines) | sloglint | 0.36 s | $0 | 5/5 | 0 | - |
| medium (190 lines) | Pi + Kimi K3.1 Pro, 10 runs | 4.9 s (3.7–7.6) | $0.113 total, 0.0105 (0.0074–0.0171) per run | 5/5 | 0 | 10/10 |
| large (586 lines) | sloglint | 0.44 s | $0 | 9/9 | 0 | - |
| large (586 lines) | Pi + Kimi K3.1 Pro, 10 runs | 6.9 s (4.1–11.2) | $0.200 total, 0.0194 (0.0128–0.0282) per run | 9/9 | 0 | 10/10 |

AI cells show the median, with min–max across runs in brackets. A clean run caught every violation with no false positive.
