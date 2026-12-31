package service

import (
	"errors"
	"fmt"

	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/adobe"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/byteplus"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/chatgpt"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/grok"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/muse"
)

// Unique temporary failures one request may spend. A second wave of unused
// accounts is allowed; a pool-wide outage is stopped earlier by signature.
const maxTempFailoverAccounts = 6

// Identical temporary signatures in a row mean the pool, not the account.
const maxCorrelatedTempFailures = 3

type tempFailoverState struct {
	unique  int
	lastSig string
	sameSig int
}

func tempFailureSignature(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, adobe.ErrTemporaryUpstream):
		return "adobe.temporary"
	case errors.Is(err, byteplus.ErrTemporaryUpstream):
		return "byteplus.temporary"
	case errors.Is(err, chatgpt.ErrTemporaryUpstream):
		return "chatgpt.temporary"

	case errors.Is(err, grok.ErrTemporaryUpstream):
		return "grok.temporary"
	case errors.Is(err, muse.ErrTemporaryUpstream):
		var stage *muse.StageError
		if errors.As(err, &stage) && stage.Stage != "" {
			if stage.StatusCode > 0 {
				return fmt.Sprintf("muse.%s.%d", stage.Stage, stage.StatusCode)
			}
			return "muse." + stage.Stage
		}
		return "muse.temporary"

	default:
		return "temporary"
	}
}

func excludeAfterAccountFailure(isAuth, isQuota, isDead, tempDead bool, err error) bool {
	return isAuth || isQuota || tempDead || (isDead && !tempDead) || errors.Is(err, ErrNoProviderAccount)
}

// note records one unique account's temporary failure. stop=true means the
// request should surface the error instead of trying another account.
func (state *tempFailoverState) note(err error) (stop bool) {
	if state == nil {
		return true
	}
	sig := tempFailureSignature(err)
	if sig != "" && sig == state.lastSig {
		state.sameSig++
	} else {
		state.lastSig = sig
		state.sameSig = 1
	}
	state.unique++
	return state.sameSig >= maxCorrelatedTempFailures || state.unique >= maxTempFailoverAccounts
}
