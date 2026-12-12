# ADR-0008: Own sandboxed expression evaluator with numeric inversion

- Status: Accepted
- Date: 2026-12-12

## Context
XDF scaling uses a forward equation in `X` (raw → engineering). Writing needs the inverse, which TunerPro does not store. Equations range from `X*0.1` to `(X-32768)/327.68` and occasionally use functions or conditionals.

## Decision
1. **Parser:** a hand-written Pratt parser producing an AST. Grammar: numbers (decimal and `0x` hex), the variable `X`, `+ - * / ^ %`, parentheses, unary minus, and the functions `abs, min, max, sqrt, log, exp, pow`. Unknown functions are a parse error, which marks the parameter read-only.
2. **Linearity check:** evaluate at three raw points. If the function is affine (within 1e-12), store `a, b` and invert analytically: `raw = round((y-b)/a)`.
3. **Non-linear but monotonic:** for ≤16-bit raw, build a lookup of all raw values once per parameter (≤65,536 evaluations, cached) and binary-search the nearest. For 32-bit, use bisection on the raw domain.
4. **Non-monotonic:** the parameter is read-only, and the describe view says why.
5. **Quantisation:** inversion always returns `(raw, storedValue)`, so the UI can report the difference.
6. **Float elements** (IEEE-754 32-bit) use the same path with a float raw domain; skip the lookup and use the analytic or bisection path.

## Consequences
- No `eval` and no third-party expression engine, so no injection risk from untrusted XDFs.
- Property tests: `Forward(Inverse(Forward(r))) == Forward(r)` for all raw `r` of 8- and 16-bit layouts.
