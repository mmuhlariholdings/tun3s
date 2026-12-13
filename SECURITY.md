# Security policy

tun3s is pre-release. Until there is a tagged release, only the `main` branch is supported.

## Reporting a vulnerability

Report vulnerabilities privately through GitHub's **Report a vulnerability** button on the repository's *Security* tab. Don't open a public issue.

Please include:

- what is affected (file, command or view) and the commit you tested;
- steps to reproduce, using synthetic files only (generate them with `tools/fixturegen`, or build a minimal XDF and bin by hand). **Never attach real calibration files or logs;**
- what happens, and what you expected.

## AI-generated reports

**A human must have reproduced every report.** You may use AI tools to find or explain an issue, but we close unverified, AI-generated reports, including ones citing code that doesn't exist or behaviour you haven't observed, without discussion. See [`AI_POLICY.md`](AI_POLICY.md).

## Scope

In scope: crashes or memory exhaustion from crafted XDF, bin or CSV input; writes outside the workspace or to imported originals; anything that causes a network connection, other than an AI explanation the user configured and asked for (ADR-0018); a connection made without both is in scope.

Out of scope: whether a tune is safe for an engine. tun3s doesn't validate tunes, and says so.
