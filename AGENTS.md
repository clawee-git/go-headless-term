# go-headless-term

## Tests

The suite's needs are in `ci/ci.tsv` (`arch` and `needs`); the CI order lives in `Clawee/resources` `ci/pool.tsv`.

The suite is **`ci/run-tests.sh [options] [pkg...]`**, and it runs on the shared CI machine
(the overlay's `CI_MACHINE`, `masdetta-ci` by default), never on the workstation. Packages default to `./...` — the root module's three:
`github.com/clawee-git/go-headless-term`, `internal/generate_width_table`, and `examples/basic`
(no test files). `wasm/` is a separate `js/wasm` module with no tests and is not part of the run.

| Invocation | What it does |
|---|---|
| `ci/run-tests.sh` | the plain suite: `go build ./...`, then `go test -count=1 ./...` — land gates and the runtime of record |
| `ci/run-tests.sh ./internal/...` | the same, for named packages — the red/green loop |
| `ci/run-tests.sh --artifacts <dir>` | **evidence mode**: `-json` with a set-mode profile over `./...` (whatever packages are named); the log adds per-package and module test/case counts with skips, each skipped and failed name; `test.json`, `cover.out` and `covered.txt` are copied to `<dir>`, which must not exist. `covered.txt` is the sorted covered set without `<pkg>_test/` support packages. Named packages without test files (`examples/basic`) are left out of this run and listed in the log |
| `ci/run-tests.sh --shuffle --repeat <n> [--artifacts <dir>]` | evidence mode shuffled (`-shuffle=on`, seed per package in the log) and repeated (`-count=<n>`) |

- **It runs under the product lock `clawee-go-headless-term`, taken on the Mac.** The run is
  `helmee ci lock clawee-go-headless-term --box <CI_MACHINE> --timeout 600 --project
  <CLAWEE_CI_LOCK_PROJECT> --session <run id> -- "umask 002; cd <run dir> && exec bash run.sh
  2>&1"`, attached: the lock lives under the Mac's lock root for that machine and is held for as
  long as the ssh run lives; the machine never runs `ci-lock` itself. Other Clawee products run
  beside it. The name is the constant `CI_LOCK_PRODUCT`, and `ci/run-tests_test.sh` asserts it
  equals `helmee ci lock products --path <checkout>`. A held lock is **waited on**, up to the
  suite bound (600 s, go test's default `-timeout`), and `helmee ci lock status --box
  masdetta-ci` names the holder. Not acquired in time → **exit 75**; not provisioned for the
  machine on this Mac → exit 1, naming `helmee ci lock install --box <machine>` (the operator's).
  The run script writes a `started` marker first, so a suite that fails is never reported as a
  lock failure.
- **A tree per run.** `CLAWEE_CI_DIR` (default `/tmp/clawee-ght-<user>-<cksum of checkout>`) is
  the checkout's SEED; each run syncs into its own `<seed>.t-<run id>` (plus `.run/` for its
  files and `.deps` for go.work modules) with `rsync --copy-dest=<seed>` (never `--link-dest`:
  every tree holds its own files), refreshes the seed from it, and removes it when it ends.
  Before syncing, a run removes earlier trees of this checkout only when they are PROVABLY its
  account's finished runs: owned by this account, named for this user's run id, whose `.run/id`
  holds that id (written over a minute ago), and with no process on the machine carrying that
  `CI_RUN_ID`. An empty run id is refused on the workstation and the machine.
- **Containment.** helmee exports the run id on the machine as `CI_RUN_ID` to every process of
  the run. When the run ends, or the runner is interrupted (it sends the locked run TERM and
  waits for it), helmee stops the remote process group and every own process carrying
  `CI_RUN_ID=<id>`, then releases the lock; the runner then removes its tree. A run stranded by a
  dead Mac is `helmee ci lock reap <run id>`.
- Environment: `CI_MACHINE` (the overlay's machine name; `ci-watch ensure "$CI_MACHINE"` runs before the first ssh unless `CI_NO_AUTOSTART` is set), `CLAWEE_CI_DIR`, `CLAWEE_CI_LOCK_PROJECT`;
  `CLAWEE_CI_DIR` must be `/tmp/clawee-ght-<name>` (letters,
  digits, `._-`, no `..`, not ending in `.`). Every command that deletes or overwrites on the
  machine refuses any path outside that prefix.
- The suite runs attached over ssh under the Mac-side lock. A signal (INT/TERM/HUP, also to the
  script's pid alone) stops the remote run at once during the locked run, the wait for the lock
  included. These remote steps are bounded and finish before the signal is acted on: the probe,
  the stale-tree cleanup, the sync, the staging of the run script and the evidence copy-back.
  Once the teardown (stop, then the tree's removal) has begun, further signals are ignored and
  the exit is the run's own status.
  Exit status, unchanged by a closed stderr:
  - `0`: build and tests passed;
  - `1`: build or test failure, machine unreachable, `clawee-go-headless-term` not provisioned
    for the machine on this Mac, helmee ci lock failed before the suite started, evidence not
    copied home;
  - `2`: usage, refused before any contact — including a bad environment value (`CLAWEE_CI_DIR`
    outside `/tmp/clawee-ght-<name>`, or a `<name>` ending in `.`), a derived remote path the
    machine guard would refuse, and a local `go.work` whose `use` is not a directory or names a
    module that cannot be mirrored safely (empty, a `.` segment, `..` anywhere);
  - `75`: the `clawee-go-headless-term` lock was not acquired within the suite bound;
  - `130`/`143`/`129`: interrupted; `141`: stdout closed with SIGPIPE — after the stop.

  A signal or SIGPIPE replaces the run's status only when it lands before the teardown (the
  copy-back included); during the teardown it is ignored. A closed stdout without SIGPIPE
  (`>&-`, or SIGPIPE ignored) does not stop the run: messages continue on stderr and the status
  is the run's. `ci/run-tests.sh --help` has the rest.
- The runner's own suite is `bash ci/run-tests_test.sh`: it runs on the workstation with `ssh`
  `rsync` and `helmee` stubbed on `PATH`, runs the real stale-tree script against a fake `/proc`
  and seed, and never contacts the machine.
- Cross-module coverage: none from this runner. A local `go.work` is mirrored to the machine, but
  never widens `-coverpkg`. This module imports no other Clawee module; code here reached only by
  another module's tests (`cli` pins this one) is measured by **that** module's runner, with
  `--cover-module github.com/clawee-git/go-headless-term` and this checkout in its `go.work`.
- Workstation checks before a run: `gofmt -s -w .`, `goimports -w .` and `GOOS=linux go build ./...`.
