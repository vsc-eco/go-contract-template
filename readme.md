# VSC Golang Contracts Template



### Structure

```golang 
./contract-template
├── artifacts/  //Contains 
├── contract/
│   └── main.go //This is where your contract code will go
├── deploy.sh
├── mock_test.sh //Test your golang smart contract 
├── readme.md
├── runtime/
│   └── gc_leaking_exported.go
├── scripts/
│   └── sync-sdk.sh //Copy sdk/ into a downstream contract repo
├── sdk/ //SDK implementation. Do NOT modify
│   └── sdk.go
└── testing/
```

### The SDK lives here

This repo holds the **primary** copy of the Magi contract SDK. Every contract
repo (`magi_nft-contract`, `magi_token-contract`, ...) vendors a
**byte-identical** `sdk/` directory, so a host function added here reaches all
of them by copying, never by hand-editing a downstream copy:

```bash
scripts/sync-sdk.sh /path/to/magi_nft-contract           # copy + verify
scripts/sync-sdk.sh --check /path/to/magi_nft-contract   # verify only (CI)
```

That works because `sdk/` imports nothing from its own module: the custom-GC
`runtime` package is blank-imported by the contract's `main` package
(`contract/main.go`), not by the SDK.

The SDK mirrors the host functions the node exports from
`modules/wasm/sdk/sdk.go` (`SdkNamespaces`). A contract can only call what the
node it runs on actually provides, and what this repo's tests can exercise is
set by the `replace vsc-node` pin in `go.mod` — if a wrapper's host function is
missing there, the module fails to instantiate rather than returning an error.
`test/sdk_probe_test.go` runs the newer host functions end to end against that
pinned node.

### Authorizing a caller: `msg.caller` is not an authorization

`msg.caller` tells your contract **who** is calling. It does **not** tell it
**with which key**. Since go-vsc-node `f351a775` (2025-10-08) the node resolves
the caller as:

```go
if len(RequiredAuths) > 0              { caller = RequiredAuths[0] }        // active
else if len(RequiredPostingAuths) > 0  { caller = RequiredPostingAuths[0] }  // posting
```

so a transaction signed with only a **posting** key — the low-value key users
hand to every dApp and bot — arrives with a perfectly valid `msg.caller`. A
contract that authorizes state changes on `msg.caller` alone lets anyone holding
that key act as the user, or as the contract owner.

Every *other* VSC transaction type (transfer, withdraw, stake) still enforces
active authority inside the node. For contract calls that enforcement is **your
contract's job**. Use `sdk/auth.go`:

```go
//go:wasmexport transfer
func Transfer(payload *string) *string {
    caller := sdk.RequireActiveCaller()  // aborts on a posting-only call
    ...
}
```

| helper | behaviour |
| --- | --- |
| `sdk.RequireActiveCaller() string` | the caller, or abort. The right default for anything that writes state. |
| `sdk.ActiveCaller() *string` | same, but returns `nil` (no abort) when there is no caller at all, as in a read-only simulation. |
| `sdk.CallerIsActive() bool` | no abort — branch on it, or abort with your own message. |
| `env.CallerIsActive() bool` | same, bound to an `Env` you already hold, avoiding a second host call. |

A caller prefixed `contract:` always passes: it holds no Hive keys of its own,
and the authority of the user who began the chain was already checked by the
contract doing the calling.

Read-only entrypoints may use `Env.Caller` freely. `test/active_caller_test.go`
proves both directions against the pinned node — an active call succeeds, a
posting-only call aborts — and asserts *why* it failed, so it cannot pass by
accident.
### Measuring RC: the harness charges the old write price

A contract's RC is mostly storage, and the harness does **not** price storage the
way the chain does unless you tell it to. `ContractTest.IoWriteRcCost` defaults to
zero, which the harness reads as the pre-0.15.0 price of **19 RC per new stored
byte**. Consensus 0.15.0 cut that to **1 RC**, and mainnet is long past the line,
so a suite left on the default measures RC the chain no longer asks for — and
bumping the `replace vsc-node` pin on its own changes nothing, because the default
does not depend on the node's version.

Any test whose numbers you intend to publish, or to size an `rc_limit` from, wants
both of these:

```go
ct := test_utils.NewContractTest()
ct.IoWriteRcCost = params.WRITE_IO_GAS_RC_COST_V0_15 // 1 RC per new stored byte
ct.RcChargeCapped = true                             // charge <= min(payer RC, rc_limit)
```

Two things follow from how the price works. `ioGas` charges read and *rewritten*
bytes at the read price and only genuinely new bytes at the write price, so the cut
reaches values that grow — properties, URIs, stored config — and leaves counters
that are overwritten in place, such as balances and supply, exactly where they
were. And every call pays a 100 RC minimum, so a cheap action can fall below the
floor and stop varying at all.

One note if you copy this template into a contract you will deploy: the contract
repos floor `go.mod`'s `go` directive to 1.25.0, so deployed bytecode can be
reproduced from the commit alone, and raise it to the 1.25.7 the node dependency
wants only locally when running tests. This repo declares 1.25.7 because nothing
here is deployed. The directive does not reach the bytecode either way.

Two caps bound a call from above, neither of them `rc_limit`:

| cap | from | counts |
| --- | --- | --- |
| `params.MAX_TX_COMPUTE_RC` (3,000) | 0.19.0 | WebAssembly instructions only, host calls excluded |
| `params.MAX_SLOT_CALL_RC` (15,000) | 0.20.0 | a slot's user calls together, at real `RcUsed`, storage included |

The slot budget is the one that surprises people. The first call of a slot always
runs, however big, but a call that uses the whole budget leaves every later user
contract call in that block refused with `slot_call_budget_used` and charged
100 RC. The harness's `Call` path applies neither cap, so a suite that passes here
says nothing about either.
