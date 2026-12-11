package test

import (
	"encoding/json"
	"os"
	"testing"

	"vsc-node/lib/test_utils"
	ledgerDb "vsc-node/modules/db/vsc/ledger"
	stateEngine "vsc-node/modules/state-processing"

	"github.com/stretchr/testify/assert"
)

// TestActiveCallerRefusesPostingOnly is the regression test for the trap that
// sdk/auth.go exists to close.
//
// Since go-vsc-node f351a775 (2025-10-08) the node resolves `msg.caller` from
// required_posting_auths when there is no active auth, so a posting-only
// transaction reaches the contract with a valid-looking caller. A contract that
// authorizes on `msg.caller` alone therefore accepts the low-value key users
// hand to every dApp. sdk.RequireActiveCaller must refuse it.
//
// Both halves matter: the posting-only call must FAIL, and the active call must
// still SUCCEED — a check that rejects everything would pass a one-sided test.
func TestActiveCallerRefusesPostingOnly(t *testing.T) {
	testCode, err := os.ReadFile("../artifacts/main.wasm")
	assert.NoError(t, err)

	call := func(label string, requiredAuths, postingAuths []string) test_utils.ContractTestCallResult {
		ct := test_utils.NewContractTest()
		ct.Deposit("hive:someone", 5000, ledgerDb.AssetHive)
		ct.RegisterContract("vscmycontract", "hive:someowner", testCode)
		return ct.Call(stateEngine.TxVscCallContract{
			Self: stateEngine.TxSelf{
				TxId:                 "authprobe-" + label,
				BlockId:              "abcdef",
				Index:                0,
				OpIndex:              0,
				Timestamp:            "2025-09-03T00:00:00",
				RequiredAuths:        requiredAuths,
				RequiredPostingAuths: postingAuths,
			},
			ContractId: "vscmycontract",
			Action:     "authprobe",
			Payload:    json.RawMessage([]byte(`""`)),
			RcLimit:    100000,
		})
	}

	active := call("active", []string{"hive:someone"}, []string{})
	assert.True(t, active.Success,
		"an ACTIVE-authority call must be accepted, got: %s", active.Ret)
	assert.Equal(t, "hive:someone", active.Ret,
		"the active call should return the caller")

	posting := call("posting", []string{}, []string{"hive:someone"})
	assert.False(t, posting.Success,
		"a POSTING-only call must be refused, but it was accepted and returned: %s", posting.Ret)
	// Assert WHY it failed. Without this the test would still pass if the call
	// broke for an unrelated reason (bad payload, RC exhaustion, a missing
	// entrypoint) and the authority check had silently stopped working.
	assert.Contains(t, posting.ErrMsg, "active authority required",
		"the posting-only call failed, but not because of the authority check: %s", posting.ErrMsg)
}
