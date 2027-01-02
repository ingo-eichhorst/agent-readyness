# Security Policy

## Report a vulnerability

Please do not open a public issue for a vulnerability.

Use [Report a vulnerability](https://github.com/ingo-eichhorst/agent-readyness/security/advisories/new) instead. You can also find it in this repository under **Security**. Only the maintainers can read your report.

It helps if you include:

- the version or commit of ARS, and your operating system
- the command that you ran
- a small example that shows the problem
- what an attacker could do with it

We aim to answer within 7 days. We tell you if we can confirm the problem, and we work on the fix with you in private. When the fix is out, we publish an advisory and name you in it, if you want that.

There is no bug bounty.

## Supported versions

Only the [latest release](https://github.com/ingo-eichhorst/agent-readyness/releases/latest) gets security fixes. Please update before you report a problem, and check if it is still there.

ARS is built on your computer, so your version of Go matters too. Use one that [Go still supports](https://go.dev/doc/devel/release#policy).

## What counts as a vulnerability

ARS reads code that other people wrote. So these are vulnerabilities, for example:

- A scan with `--no-llm` runs code from the scanned repository.
- ARS writes or deletes files that you did not ask it to.
- The HTML report runs scripts that come from the scanned repository.
- A scan with `--no-llm` sends your code somewhere.

A score that is wrong, or a scan that is slow or crashes, is a bug. Please open an [issue](https://github.com/ingo-eichhorst/agent-readyness/issues) for it.

## Scan code that you do not trust

- **Use `--no-llm`.** Without it, ARS starts the Claude CLI if it is installed. The CLI then works in a copy of the scanned repository, and parts of the code go to the provider of the model.
- **Use a container or a virtual machine.** ARS runs `git` in the scanned folder, and for Go projects also the `go` command, which can download modules.
