# Shared Core contract tests

`contracts/tests/` is the versioned contract suite shipped inside the ignored
`.playnux-sdk/` copy of an author repository created with `make start`. It
compiles fixtures against
the real Core interfaces and tests manifest validation and JSON payloads for
game data and actions. A signature change breaks compile-time fixtures; a
validation or wire-format change breaks behavior tests.

The SDK mode (`make test` in the SDK checkout) checks the example
manifests/assets and runs their Go tests plus this suite against the Core
source. An author repository runs its own Go tests plus this suite with
`make test`, and the update check refreshes `.playnux-sdk/` when `sdkRef` moves;
the project does not copy these test sources into its Git history. Core
database, loader, and System behavior tests remain in the Core repository.

The suite does not certify every plugin's behavior or sandbox native Go code.
