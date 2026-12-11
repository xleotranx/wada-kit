# Kernel invariants and regression coverage

The model assumes serialized UI operations, finite callback nesting, an atomic
store and at most one in-flight save. Each application must honor scope
ownership and leave cached item slices untouched. Strict-mode panics can
interrupt cleanup. The model excludes OS behavior, rendering, worker scheduling,
external side effects and arbitrary code inside plugins.

## Counterexamples on a87797a

- In a six-plugin installation, the first Setup calls Close. The old active
  list was empty. Setup resumed and all six plugins activated, leaving six
  listeners and six active records. The two shutdown seeds now require exactly
  one cleanup per started activation, no leaks and attributed cleanup errors.
  A first Close inside Disable's disposer also had no way to make progress.
  Close repeatedly selected the disposing plugin, which disposal skipped.
  The kernel now reports that reentrant call and permits a later Close.
- A consumer calls Require, disables its provider and enables it again before
  returning from Setup. The old activation held generation 1 while the live
  service was generation 2. Checking service identity at setup completion
  prevents that stale activation. TestRequiredProviderGenerationDuringSetup
  checks one through four replacements and retries the consumer.

## Mechanical checks

Run `z3 docs/invariants.smt2` from the repository root. Z3 5.5.0 returned
`unsat` four times. Each query negates the property. The file models the
operations explicitly and has no generated link to the Go implementation.

1. For a key, let D be the stored value, F the in-flight operation and Q the
   newest unsent operation. Define P(a,b) to select a when present and b
   otherwise. The desired value V equals P(Q,P(F,D)). Initially both queues
   are absent and V equals D. A deletion is present with value zero. JSON null
   is a positive value.
2. An edit, dispatch, success or failure preserves this equation. Failure
   restores P(Q,F), so a newer deletion wins. When both queues drain, D equals
   V. By induction the result holds for every finite sequence of these steps.
   This is a safety property. A permanently failing store need never drain.
3. A commit starts unused with zero entries. Setting the latch before user
   callbacks makes the number of entries equal to the used bit after every
   invocation, including recursive calls. This bounds entry into the commit
   loop. A dead scope can still suppress a callback.
4. After deleting index r, surviving index i came from i when i < r and
   i+1 otherwise. This map is strictly increasing and skips r. Composition
   preserves order through arbitrary deletions. Append and stable sorting
   therefore preserve registration order among equal priorities.

For event snapshots, Go range fixes the initial slice length. Appending cannot
change the original prefix. The first removal while shared copies the prefix
before shifting entries. Each nested Emit marks its current slice shared and
restores the outer flag on return. If the outer flag was false, any earlier
reader was already detached. If true, another removal will copy conservatively.
Listener identity is shared across copies, so an unsubscribe is visible to
every reader. FuzzNestedEmit checks this argument against a delivery trace.

## History and executable checks

The inventory covers the 14 commits whose subjects start with `fix:` in the
56 commits reachable from a87797a. Each row identifies the properties checked
for code still in this module. A commit may contain other changes.

| Fix | Checks |
| --- | --- |
| 4c152d6 | FuzzNotePersistence types printable text and verifies serialized UI callbacks and stored JSON |
| 544aa1f | FuzzAppStore varies appearance changes and save error messages. FuzzSaveRetry varies edits, deletion, failure and completion |
| 53c2983 | FuzzActivation checks nested Enable and nil services. TestRegistrySnapshotRemoval and FuzzPipeline check nil values |
| f333b9a, 8a2b60f | FuzzInstallation rejects invalid declarations. FuzzActivation mutates input pointers and public snapshots |
| 92b8754 | FuzzNestedEmit dispatches nil to a typed interface topic |
| a955b05 | FuzzActivation checks dependent liveness after root disposal and reactivation |
| fba048e | TestRegistrySnapshotRemoval exhausts four-scope removal masks. FuzzPipeline expires either side of a commit |
| 504d904 | FuzzShutdown varies setup position and cleanup failure. TestFirstCloseDuringDisable checks reentrancy |
| 9afc621 | FuzzInstallation varies batch length and failure kind, then reuses rejected IDs |
| e7af776 | FuzzPipeline checks stable order, rejection, panic, abandonment and repeated commit |
| 91b3303 | TestEveryPluginGrouping enumerates the 16 locked subsets of four plugins |
| ea664e1 | TestTaskCompletionPermutations covers all six orders and four panic choices. TestGuardCounts checks raw goroutines |
| f360977 | FuzzAppFolder, TestGuardCounts and TestNoteIndexPermutation cover folder validation, palette ownership and row identity |

Run seeds and finite enumerations with `GOWORK=off make check`. For mutation
testing of inputs, run e.g. `GOWORK=off go test ./kernel -run '^$' -fuzz '^FuzzActivation$' -fuzztime=30s`.
The generators bound trace sizes for repeatability. Existing example tests
still cover strict panic handling, menu order, declaration type conflicts,
worker cancellation and the UI. Historic app-only behavior such as chat
attachments and backend process handling is outside this checkout. No claim
of exhaustive bug discovery or whole-program verification follows from these
checks.
