# Contributing to dns

Thanks for helping! dns is BinX's package for the names of the internet: it asks name servers, reads and changes zones, signs and checks them, and answers as a server.

## Reporting a problem or an idea

Questions and open-ended ideas go to the [discussions board](https://github.com/orgs/binx-lang/discussions), shared by every BinX repository. For a bug or a concrete change, use the issue forms: they ask for what's needed to act on it (the record, the zone file or the bytes of the message, what you expected, `binx --version`, your system). Search the issues first; it may already be there. A security problem (an answer that is believed and shouldn't be, a signature that counts and is wrong, a crash, a hang or much memory for a stranger's message) goes to GitHub's private [Report a vulnerability](https://github.com/binx-packages/dns/security/advisories/new) form, never a public issue.

## Pull requests

Every change comes with a test, and `./test.sh` passes: it runs the tests and requires every line of the package to run. Format with `binx fmt`, and say what changed in the README.

Some changes need more:

- **Reading or writing messages, records and zone files**: `(cd tools/go && go run . ../../tests/data)` makes the cases anew with Go's library; change the seed at its top for others. `tools/rust/compare.sh` asks hickory-proto too.
- **What a zone answers, and signing**: `tools/bind/run.sh`, `tools/bind/keys.sh` and `tools/bind/files.sh` make the cases anew with a real BIND. They need Docker.
- **The network**: `interop/run.sh` runs everything against a live BIND, both ways. It needs Docker too.
- **Something that a stranger sends**: a case in `tests/hostile_test.bx`, which looks at the time and the memory.
- **Speed**: the numbers of `bench/run.sh`, and of `bench/serve.sh` for the server, before and after.

The files of `tests/data/` are written by the programs in `tools/`. Don't edit them by hand.

For anything bigger than a fix, open an issue first. One pull request per change.

Everything else (how to behave, what makes a good change) is in the [BinX contributing guide](https://github.com/binx-lang/compiler/blob/main/CONTRIBUTING.md).

## License of contributions

This repository is licensed under the [Apache License, Version 2.0](LICENSE). By sending a pull request, you agree that your contribution is licensed the same way (section 5 of the license), including its patent grant. Only send code you wrote yourself, or code whose license allows it.
