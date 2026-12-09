package sdk

import "strings"

// =========================================================================
// Caller authority
// =========================================================================
//
// `msg.caller` tells a contract WHO is calling. It does NOT tell it WITH WHICH
// KEY. Since go-vsc-node f351a775 (2025-10-08, "Intercontract call (#40)") the
// node resolves the caller as:
//
//	if len(RequiredAuths) > 0        -> caller = RequiredAuths[0]        (active)
//	else if len(RequiredPostingAuths) > 0 -> caller = RequiredPostingAuths[0]  (posting)
//
// so a transaction signed with only a POSTING key produces a perfectly valid
// `msg.caller`. A posting key is the low-value key users hand to every dApp and
// bot, so a contract that authorizes state changes on `msg.caller` alone lets
// anyone holding that key act as its owner.
//
// Before f351a775 a top-level user call arrived with an EMPTY `msg.caller`, so
// contracts of that era read `msg.required_auths` directly and were safe by
// accident. Contracts written after it are not. Every other VSC transaction
// type (transfer, withdraw, stake) still enforces active authority in the node;
// for contract calls that enforcement is the CONTRACT's job.
//
// Rule of thumb: read-only entrypoints may use Env.Caller; anything that writes
// state, moves value or changes ownership must go through ActiveCaller or
// CallerIsActive.

const activeAuthorityRequired = "active authority required: a posting-authority call cannot change contract state"

// callerIsActive reports whether the given caller signed with active authority.
// A contract caller ("contract:...") always passes: it has no Hive keys of its
// own, and the authority of the user who started the chain was already checked
// by the contract that is calling.
func callerIsActive(caller string, requiredAuths []Address) bool {
	if strings.HasPrefix(caller, "contract:") {
		return true
	}
	for _, a := range requiredAuths {
		if string(a) == caller {
			return true
		}
	}
	return false
}

// CallerIsActive reports whether this call carries the caller's ACTIVE
// authority, without aborting. Use it when you want to branch on the answer or
// abort with your own message; use ActiveCaller when you just want the caller
// or a hard stop.
//
// Returns false when there is no caller at all.
func CallerIsActive() bool {
	caller := GetEnvKey("msg.caller")
	if caller == nil {
		return false
	}
	return callerIsActive(*caller, GetEnv().Sender.RequiredAuths)
}

// CallerIsActive is the Env-bound form of the package-level CallerIsActive. Use
// it when you already hold an Env, to avoid a second host call.
func (e Env) CallerIsActive() bool {
	if e.Caller == "" {
		return false
	}
	return callerIsActive(string(e.Caller), e.Sender.RequiredAuths)
}

// ActiveCaller returns `msg.caller` when the call carries that caller's ACTIVE
// authority, and ABORTS when it carries only posting authority.
//
// It returns nil — without aborting — when the call has no caller at all, which
// is what a read-only simulation looks like. So a nil return means "nobody is
// claiming to be anyone", not "authority check passed".
//
//	caller := sdk.ActiveCaller()
//	if caller == nil {
//	    sdk.Abort("caller required")
//	}
func ActiveCaller() *string {
	caller := GetEnvKey("msg.caller")
	if caller == nil {
		return nil
	}
	if callerIsActive(*caller, GetEnv().Sender.RequiredAuths) {
		return caller
	}
	Abort(activeAuthorityRequired)
	return nil
}

// RequireActiveCaller is ActiveCaller with the nil case folded in: it returns
// the caller or aborts. This is the right default for a state-changing
// entrypoint.
func RequireActiveCaller() string {
	caller := ActiveCaller()
	if caller == nil {
		Abort("caller required")
		return ""
	}
	return *caller
}
