# Contributing to retry

Thanks for helping! retry is BinX's package for trying again, with pauses, a budget and a breaker.

## Reporting a problem or an idea

Questions and open-ended ideas go to the [discussions board](https://github.com/orgs/binx-lang/discussions), shared by every BinX repository. For a bug or a concrete change, use the issue forms: they ask for what's needed to act on it (the policy, how the work failed, what you expected, `binx --version`). Search the issues first; it may already be there. A security problem (a header that stops a program or makes it wait far too long, for example) goes to GitHub's private [Report a vulnerability](https://github.com/binx-packages/retry/security/advisories/new) form, never a public issue.

## Pull requests

Every change comes with a test, and `./test.sh` passes: it runs the tests and requires every line of the package to run. Format with `binx fmt`, and say what changed in the README.

Two rules come before all others. **Never more tries than somebody asked for**: whoever uses this package does it when a service is in trouble. And **the package needs no permission**: `binx check --permissions retry.bx` says that nothing reaches the network.

- Tests run with `--seed 1`, which simulates time: write `time.sleep` in them as if it cost nothing.
- What several processes share (the budget, the breaker) also runs in many orders: `binx test tests/sharing_test.bx --seeds 200`.
- The files of `tests/data/` are written by `tools/compare/go`, which says at its top how to run it. Don't edit them by hand.
- A change that touches speed comes with the numbers of `bench/run.sh` before and after.

For anything bigger than a fix, open an issue first. One pull request per change.

Everything else (how to behave, what makes a good change) is in the [BinX contributing guide](https://github.com/binx-lang/compiler/blob/main/CONTRIBUTING.md).

## License of contributions

This repository is licensed under the [Apache License, Version 2.0](LICENSE). By sending a pull request, you agree that your contribution is licensed the same way (section 5 of the license), including its patent grant. Only send code you wrote yourself, or code whose license allows it.
