#!/usr/bin/env bash
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RUNNER="$HERE/run-tests.sh"
CHECKOUT="$(cd "$HERE/.." && pwd)"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/run-tests-test.XXXXXX")"
PREP_SEED="/tmp/clawee-ght-rtt-$$"
trap 'rm -rf "$WORK" "$PREP_SEED" "$PREP_SEED".t-*' EXIT
FAILED=0
SEED=/tmp/clawee-ght-runtests-test
PRODUCT=clawee-go-headless-term

write_stubs() {
    mkdir -p "$WORK/bin"
    cat > "$WORK/bin/ssh" <<'STUB'
#!/usr/bin/env bash
cmd="${!#}"
n=$(( $(cat "$STUB_DIR/seq" 2>/dev/null || echo 0) + 1 ))
echo "$n" > "$STUB_DIR/seq"
printf '%s\n' "$cmd" > "$STUB_DIR/call.$n.ssh"
[ "$1" = -n ] || cat > "$STUB_DIR/call.$n.stdin"
case "$cmd" in
    true) exit 0 ;;
    test\ -f\ *started) case "$STUB_STATE" in lock*) exit 1 ;; esac ;;
esac
exit 0
STUB
    cat > "$WORK/bin/rsync" <<'STUB'
#!/usr/bin/env bash
n=$(( $(cat "$STUB_DIR/seq" 2>/dev/null || echo 0) + 1 ))
echo "$n" > "$STUB_DIR/seq"
printf '%s\n' "$@" > "$STUB_DIR/call.$n.rsync"
exit 0
STUB
    cat > "$WORK/bin/helmee" <<'STUB'
#!/usr/bin/env bash
n=$(( $(cat "$STUB_DIR/seq" 2>/dev/null || echo 0) + 1 ))
echo "$n" > "$STUB_DIR/seq"
printf '%s\n' "$@" > "$STUB_DIR/call.$n.helmee"
trap 'echo TERM > "$STUB_DIR/helmee.signal"; exit 143' TERM
case "$STUB_STATE" in
    lock75) exit 75 ;;
    lock2) exit 2 ;;
    hang) : > "$STUB_DIR/helmee.ready"; while :; do sleep 1; done ;;
    [0-9]*) exit "$STUB_STATE" ;;
esac
exit 0
STUB
    cat > "$WORK/bin/ci-watch" <<'STUB'
#!/usr/bin/env bash
n=$(( $(cat "$STUB_DIR/seq" 2>/dev/null || echo 0) + 1 ))
echo "$n" > "$STUB_DIR/seq"
printf '%s\n' "$*" > "$STUB_DIR/call.$n.ciwatch"
exit "${STUB_ENSURE_RC:-0}"
STUB
    chmod +x "$WORK/bin/ssh" "$WORK/bin/helmee" "$WORK/bin/rsync" "$WORK/bin/ci-watch"
}

run_runner() {
    local state="$1"
    STUB_DIR="$WORK/run.$state"
    rm -rf "$STUB_DIR"; mkdir -p "$STUB_DIR"
    RC=0
    env PATH="$WORK/bin:$PATH" STUB_ENSURE_RC="${STUB_ENSURE_RC:-0}" STUB_DIR="$STUB_DIR" STUB_STATE="$state" \
        CLAWEE_CI_DIR="$SEED" CLAWEE_CI_LOCK_PROJECT=proj-x \
        perl -e 'alarm 30; exec @ARGV' "$RUNNER" ./internal/nothing \
        > "$STUB_DIR/out" 2> "$STUB_DIR/err" < /dev/null || RC=$?
}

fail() {
    printf 'FAIL %s: %s\n' "$1" "$2"
    FAILED=1
}

pass() {
    printf 'ok   %s\n' "$1"
}

launch_call() {
    grep -l 'cat > "$run/run.sh"' "$STUB_DIR"/call.*.ssh 2>/dev/null | head -1
}

lock_call() {
    ls "$STUB_DIR"/call.*.helmee 2>/dev/null | head -1
}

test_launch_runs_under_product_lock() {
    local t=launch_runs_under_product_lock f args id
    run_runner 0
    f="$(lock_call)"
    [ -n "$f" ] || { fail $t "helmee ci lock was not called"; return; }
    args="$(head -12 "$f" | tr '\n' ' ')"
    id="$(sed -n '11p' "$f")"
    case "$args" in "ci lock $PRODUCT --box masdetta-ci --timeout 600 --project proj-x --session $id -- ") ;; *) fail $t "helmee was called as: $args"; return ;; esac
    case "$id" in [A-Za-z0-9_]*-[0-9]*-[0-9]*) ;; *) fail $t "the session is not a run id: $id"; return ;; esac
    grep -q "^umask 002; cd $SEED.t-$id.run && exec bash run.sh 2>&1\$" "$f" || { fail $t "remote command is: $(tail -1 "$f")"; return; }
    [ "$RC" = 0 ] || { fail $t "a passing suite exited $RC: $(tail -3 "$STUB_DIR/err")"; return; }
    pass $t
}

test_the_box_runs_no_lock_of_its_own() {
    local t=the_box_runs_no_lock_of_its_own hits
    run_runner 0
    hits="$(grep -l -e ci-lock -e nohup -e setsid -e systemd-run "$STUB_DIR"/call.*.ssh "$STUB_DIR"/call.*.stdin 2>/dev/null)"
    [ -z "$hits" ] || { fail $t "machine commands take a lock or detach: $hits"; return; }
    hits="$(grep -n -e /usr/local/bin/ci-lock -e nohup -e 'run.pid' "$RUNNER")"
    [ -z "$hits" ] || { fail $t "the runner still names the box lock or a pid file: $hits"; return; }
    pass $t
}

test_an_interrupt_stops_the_locked_run() {
    local t=an_interrupt_stops_the_locked_run pid i
    STUB_DIR="$WORK/run.hang"
    rm -rf "$STUB_DIR"; mkdir -p "$STUB_DIR"
    env PATH="$WORK/bin:$PATH" STUB_DIR="$STUB_DIR" STUB_STATE=hang CLAWEE_CI_DIR="$SEED" \
        "$RUNNER" ./internal/nothing > "$STUB_DIR/out" 2> "$STUB_DIR/err" < /dev/null &
    pid=$!
    for i in $(seq 1 600); do [ -e "$STUB_DIR/helmee.ready" ] && break; sleep 0.1; done
    [ -e "$STUB_DIR/helmee.ready" ] || { kill "$pid"; fail $t "helmee never started"; return; }
    kill -TERM "$pid"
    RC=0; wait "$pid" || RC=$?
    [ "$RC" = 143 ] || { fail $t "a TERMed run exited $RC, not 143"; return; }
    [ "$(cat "$STUB_DIR/helmee.signal" 2>/dev/null)" = TERM ] || { fail $t "helmee was not sent TERM"; return; }
    grep -l 'rm -rf -- "$t" "$t.run" "$t.deps"' "$STUB_DIR"/call.*.ssh >/dev/null 2>&1 || { fail $t "the run tree was not removed"; return; }
    pass $t
}

test_no_command_names_the_brand_lock() {
    local t=no_command_names_the_brand_lock hits
    run_runner 0
    hits="$(grep -l -e '/tmp/ci-lock' -e 'heartbeat' "$STUB_DIR"/call.* 2>/dev/null)"
    [ -z "$hits" ] || { fail $t "machine commands name the hand-rolled lock: $hits"; return; }
    hits="$(grep -n -e '/tmp/ci-lock' -e 'heartbeat' -e 'HEARTBEAT' -e 'STALE' "$RUNNER")"
    [ -z "$hits" ] || { fail $t "the runner still names the hand-rolled lock: $(printf '%s' "$hits" | head -3 | tr '\n' ' ')"; return; }
    pass $t
}

test_help_describes_the_product_lock() {
    local t=help_describes_the_product_lock out
    out="$("$RUNNER" --help)"
    case "$out" in *CLAWEE_CI_LOCK_HEARTBEAT_S* | */tmp/ci-lock*) fail $t "--help still names the hand-rolled lock"; return ;; esac
    case "$out" in *"helmee ci lock $PRODUCT --box"*) ;; *) fail $t "--help does not name helmee ci lock $PRODUCT --box"; return ;; esac
    case "$out" in *"75 "*) ;; *) fail $t "--help does not list exit 75"; return ;; esac
    pass $t
}

test_lock_timeout_is_reported() {
    local t=lock_timeout_is_reported
    run_runner lock75
    [ "$RC" = 75 ] || { fail $t "a lock timeout exited $RC, not 75: $(tail -3 "$STUB_DIR/err")"; return; }
    grep -Eq "the $PRODUCT lock was not acquired within [0-9]+s" "$STUB_DIR/out" "$STUB_DIR/err" ||
        { fail $t "no timeout message: $(tail -3 "$STUB_DIR/err")"; return; }
    pass $t
}

test_unprovisioned_lock_names_install() {
    local t=unprovisioned_lock_names_install
    run_runner lock2
    [ "$RC" = 1 ] || { fail $t "an unprovisioned lock exited $RC, not 1 (2 is usage here): $(tail -3 "$STUB_DIR/err")"; return; }
    if ! grep -q "$PRODUCT is not provisioned for masdetta-ci" "$STUB_DIR/out" "$STUB_DIR/err" ||
        ! grep -q 'helmee ci lock install --box masdetta-ci' "$STUB_DIR/out" "$STUB_DIR/err"; then
        fail $t "no not-provisioned message naming helmee ci lock install: $(tail -3 "$STUB_DIR/err")"; return
    fi
    pass $t
}

test_machine_is_ensured_before_first_ssh() {
    local t=machine_is_ensured_before_first_ssh w first_ssh
    run_runner 0
    w="$(ls "$STUB_DIR"/call.*.ciwatch 2>/dev/null | head -1)"
    [ -n "$w" ] || { fail $t "ci-watch was not called"; return; }
    [ "$(cat "$w")" = "ensure masdetta-ci" ] || { fail $t "ci-watch was called with '$(cat "$w")', not 'ensure masdetta-ci'"; return; }
    first_ssh="$(ls "$STUB_DIR"/call.*.ssh | sed 's|.*/call\.\([0-9]*\)\.ssh|\1|' | sort -n | head -1)"
    w="${w##*/call.}"; w="${w%.ciwatch}"
    [ "$w" -lt "$first_ssh" ] || { fail $t "ci-watch (call $w) did not precede the first ssh (call $first_ssh)"; return; }
    CI_MACHINE=other-ci run_runner 0
    [ "$(cat "$STUB_DIR"/call.*.ciwatch)" = "ensure other-ci" ] || { fail $t "CI_MACHINE was not honoured: $(cat "$STUB_DIR"/call.*.ciwatch)"; return; }
    pass $t
}

test_no_autostart_skips_ensure() {
    local t=no_autostart_skips_ensure
    CI_NO_AUTOSTART=1 run_runner 0
    ls "$STUB_DIR"/call.*.ciwatch >/dev/null 2>&1 && { fail $t "ci-watch was called under CI_NO_AUTOSTART"; return; }
    ls "$STUB_DIR"/call.*.ssh >/dev/null 2>&1 || { fail $t "the run did not proceed to ssh"; return; }
    pass $t
}

test_failed_ensure_stops_before_ssh() {
    local t=failed_ensure_stops_before_ssh
    STUB_ENSURE_RC=1 run_runner 0
    [ "$RC" != 0 ] || { fail $t "a failed ensure exited 0"; return; }
    ls "$STUB_DIR"/call.*.ssh >/dev/null 2>&1 && { fail $t "ssh ran after a failed ensure"; return; }
    pass $t
}

test_each_run_gets_its_own_tree() {
    local t=each_run_gets_its_own_tree f tree id
    run_runner 0
    f="$(grep -l -- "--copy-dest=$SEED\$" "$STUB_DIR"/call.*.rsync 2>/dev/null | head -1)"
    [ -n "$f" ] || { fail $t "the tree sync is not seeded with --copy-dest=$SEED"; return; }
    if grep -q -- '--link-dest' "$STUB_DIR"/call.* "$RUNNER"; then
        fail $t "a sync still hard-links with --link-dest; the seed and the run trees must not share inodes"; return
    fi
    tree="$(sed -n "s|^masdetta-ci:\\($SEED\\.t-[A-Za-z0-9_-]*\\)/\$|\\1|p" "$f")"
    [ -n "$tree" ] || { fail $t "the tree sync does not target a per-run tree $SEED.t-<run id>: $(tr '\n' ' ' < "$f")"; return; }
    id="${tree#"$SEED".t-}"
    grep -l -F "t=$tree id=$id;" "$STUB_DIR"/call.*.ssh | xargs grep -l -F 'rm -rf -- "$t" "$t.run" "$t.deps"' >/dev/null 2>&1 ||
        { fail $t "no removal call 't=$tree id=$id' with rm -rf -- \"\$t\" \"\$t.run\" \"\$t.deps\""; return; }
    pass $t
}

test_launch_pins_the_toolchain_and_checks_it() {
    local t=launch_pins_the_toolchain_and_checks_it f script check first
    run_runner 0
    f="$(launch_call)"
    [ -n "$f" ] || { fail $t "no launch command was sent (exit $RC)"; return; }
    script="${f%.ssh}.stdin"
    grep -q 'export GOTOOLCHAIN=go1.27.5 ' "$script" || { fail $t "the launch does not export GOTOOLCHAIN=go1.27.5: $(grep GOTOOLCHAIN "$script")"; return; }
    if grep -q 'GOTOOLCHAIN=auto' "$script"; then fail $t "the launch still exports GOTOOLCHAIN=auto"; return; fi
    grep -q 'GOPROXY=off go version' "$script" || { fail $t "the launch does not print go version offline"; return; }
    check="$(grep -n -F "grep -q '^go version go1.27.5 '" "$script" | head -1 | cut -d: -f1)"
    first="$(grep -n -E '(^| )go (build|test) ' "$script" | head -1 | cut -d: -f1)"
    [ -n "$check" ] || { fail $t "the launch does not refuse a go version other than go1.27.5"; return; }
    [ -n "$first" ] && [ "$check" -lt "$first" ] || { fail $t "the version check does not precede the first go build or go test"; return; }
    pass $t
}

test_product_name_matches_registry() {
    local t=product_name_matches_registry want got
    if ! command -v helmee >/dev/null || [ ! -f "${CODING_ROOT:-/nonexistent}/PROJECTS.md" ]; then
        printf 'skip %s: helmee is not on PATH or $CODING_ROOT/PROJECTS.md is missing; owner: the operator (helmee install, CODING_ROOT set); re-enable: both present\n' $t
        return
    fi
    want="$(sed -n 's/^CI_LOCK_PRODUCT=\([a-z0-9-]*\)$/\1/p' "$RUNNER")"
    got="$(helmee ci lock products --path "$CHECKOUT")"
    [ -n "$want" ] && [ "$want" = "$got" ] ||
        { fail $t "CI_LOCK_PRODUCT '$want' != helmee ci lock products --path: '$got'"; return; }
    pass $t
}

prep_tree() {
    local id="$1" age="$2"
    [ -e "$PREP_SEED.t-$id" ] || mkdir -p "$PREP_SEED.t-$id"
    [ "$age" = none ] && return
    mkdir -p "$PREP_SEED.t-$id.run"
    printf '%s\n' "$id" > "$PREP_SEED.t-$id.run/id"
    [ "$age" = old ] && touch -t 202001010000 "$PREP_SEED.t-$id.run/id"
}

test_prep_removes_only_proven_own_trees() {
    local t=prep_removes_only_proven_own_trees f me kept
    run_runner 0
    f="$(grep -l 'removed the finished run tree' "$STUB_DIR"/call.*.ssh 2>/dev/null | head -1)"
    [ -n "$f" ] || { fail $t "no stale-tree cleanup call is sent before the sync"; return; }
    me="$(id -un | tr -c 'A-Za-z0-9\n' '_')"
    rm -rf "$PREP_SEED" "$PREP_SEED".t-*
    prep_tree "$me-1-100" old
    prep_tree "$me-2-200" young
    prep_tree "$me-3-300" none
    prep_tree "$me-4-400" old
    prep_tree "other-5-500" old
    ln -s / "$PREP_SEED.t-$me-6-600"
    prep_tree "$me-6-600" old
    mkdir -p "$WORK/pproc/77"
    printf 'CI_RUN_ID=%s\0' "$me-4-400" > "$WORK/pproc/77/environ"
    sed -e "s|^seed=$SEED |seed=$PREP_SEED |; s| seeddeps=$SEED.deps | seeddeps=$PREP_SEED.deps |; s|^proc=/proc\$|proc=$WORK/pproc|" "$f" > "$WORK/prep.sh"
    grep -q "^proc=$WORK/pproc\$" "$WORK/prep.sh" || { fail $t "the cleanup call has no proc=/proc line to point at a fake /proc"; return; }
    bash "$WORK/prep.sh" > "$WORK/prep.out" 2>&1 || { fail $t "the cleanup exited non-zero: $(cat "$WORK/prep.out")"; return; }
    [ ! -e "$PREP_SEED.t-$me-1-100" ] && [ ! -e "$PREP_SEED.t-$me-1-100.run" ] ||
        { fail $t "a finished own tree with its id file was not removed: $(cat "$WORK/prep.out")"; return; }
    for kept in "$me-2-200" "$me-3-300" "$me-4-400" "other-5-500" "$me-6-600"; do
        [ -e "$PREP_SEED.t-$kept" ] || { fail $t "tree $kept was removed without proof: $(cat "$WORK/prep.out")"; return; }
    done
    pass $t
}

test_suite_script_marks_started_first() {
    local t=suite_script_marks_started_first f first
    run_runner 0
    f="$(launch_call)"
    f="${f%.ssh}.stdin"
    first="$(grep -v '^case ' "$f" | grep -v '^$' | head -1)"
    case "$first" in ": > "*"/started") ;; *) fail $t "the suite's first command is not the started marker: '$first'"; return ;; esac
    pass $t
}

test_go_failure_codes_exit_1() {
    local t=go_failure_codes_exit_1 code
    for code in 2 75; do
        run_runner "$code"
        [ "$RC" = 1 ] || { fail $t "a suite rc $code exited $RC, not 1"; return; }
        if grep -q -e 'not provisioned' -e 'not acquired' -e 'helmee ci lock exited' "$STUB_DIR/out" "$STUB_DIR/err"; then
            fail $t "a suite rc $code is reported as a lock failure"; return
        fi
    done
    pass $t
}

write_stubs
test_launch_runs_under_product_lock
test_no_command_names_the_brand_lock
test_the_box_runs_no_lock_of_its_own
test_an_interrupt_stops_the_locked_run
test_help_describes_the_product_lock
test_lock_timeout_is_reported
test_unprovisioned_lock_names_install
test_machine_is_ensured_before_first_ssh
test_no_autostart_skips_ensure
test_failed_ensure_stops_before_ssh
test_each_run_gets_its_own_tree
test_product_name_matches_registry
test_prep_removes_only_proven_own_trees
test_suite_script_marks_started_first
test_go_failure_codes_exit_1
test_launch_pins_the_toolchain_and_checks_it
exit "$FAILED"
