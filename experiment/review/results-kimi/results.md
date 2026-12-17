| Diff | Reviewer | Time | Cost | Caught | False positives | Clean runs |
|---|---|---:|---:|---:|---:|---:|
| small (38 lines) | sloglint | 0.60 s | $0 | 2/2 | 0 | - |
| small (38 lines) | Pi + Kimi K3.1 Pro, 10 runs | 3.3 s (2.2–10.2) | $0.088 total, 0.0084 (0.0032–0.0140) per run | 2/2 | 0 | 10/10 |
| medium (190 lines) | sloglint | 0.36 s | $0 | 5/5 | 0 | - |
| medium (190 lines) | Pi + Kimi K3.1 Pro, 10 runs | 9.8 s (6.7–20.1) | $0.232 total, 0.0246 (0.0168–0.0296) per run | 5/5 | 0 | 10/10 |
| large (586 lines) | sloglint | 0.44 s | $0 | 9/9 | 0 | - |
| large (586 lines) | Pi + Kimi K3.1 Pro, 10 runs | 13.8 s (6.8–31.0) | $0.317 total, 0.0299 (0.0154–0.0583) per run | 9/9 | 0 | 10/10 |

AI cells show the median, with min–max across runs in brackets. A clean run caught every violation with no false positive.
