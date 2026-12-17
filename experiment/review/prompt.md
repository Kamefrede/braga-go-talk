Review this change against one house rule.

Rule: every key passed to `log/slog` must be kebab-case: lowercase words joined by hyphens, such as `payment-id` or `amount-cents`.

List every slog key added or changed by the diff that breaks the rule. Write one finding per line, in this format:

```
path/to/file.go:LINE: offending-key
```

LINE is the line number in the new version of the file. When nothing breaks the rule, write `no findings`. Report nothing else.
