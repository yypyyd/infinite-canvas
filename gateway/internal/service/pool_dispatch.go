package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/adobe"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/byteplus"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/chatgpt"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/grok"
	"github.com/yypyyd/infinite-canvas/gateway/internal/provider/muse"
	"github.com/yypyyd/infinite-canvas/gateway/internal/repo"

	"gorm.io/gorm"
)

type verifiedBytePlusRetryFailure struct {
	cause    error
	baseline float64
}

func (failure *verifiedBytePlusRetryFailure) Error() string { return failure.cause.Error() }

func (failure *verifiedBytePlusRetryFailure) Unwrap() []error {
	return []error{failure.cause, errBytePlusRetryVerified}
}

func verifiedBytePlusRetry(cause error, baseline float64) error {
	return &verifiedBytePlusRetryFailure{cause: cause, baseline: baseline}
}

func bytePlusRetryVerification(err error) (*verifiedBytePlusRetryFailure, bool) {
	var failure *verifiedBytePlusRetryFailure
	if !errors.As(err, &failure) {
		return nil, false
	}
	return failure, true
}

func finalizeBytePlusRetryVerification(err error, remaining *float64) error {
	verification, ok := bytePlusRetryVerification(err)
	if !ok {
		return err
	}
	if remaining == nil || math.Abs(*remaining-verification.baseline) > 1e-9 {
		return verification.cause
	}
	return err
}

// grokConcurrencyPerAccount is how many simultaneous generations one grok account
// may run (grok tolerates 10, unlike the 1-per-account default elsewhere).
const grokConcurrencyPerAccount = 10

// Adobe partner/points accounts use a bounded four-way simultaneous-generation
// limit. This is also the default for newly imported accounts when no override
// is stored, while keeping burst traffic below the provider's risk threshold.
const adobePointsConcurrencyPerAccount = 4

// Absorb short bursts above the account pool capacity instead of rejecting them
// immediately. The generation context owns the upper bound for the whole job.
// accountFailureCooldown is how long an account stays demoted after an upstream
// (auth/temporary/fatal) failure. Short on purpose: it only reorders the
// rotation, and a pool where every account is cooling behaves exactly as before.
const accountFailureCooldown = 45 * time.Second

// Unassigned Muse accounts lack an active VM workspace; demote them behind
// healthy accounts for 10 minutes instead of letting them bounce back to the
// head of rotation every 45s while still keeping them alive if Muse assigns a
// workspace later.
const museSessionUnassignedCooldown = 10 * time.Minute

const providerAccountQueueWait = 90 * time.Second

const providerAccountQueuePoll = 300 * time.Millisecond

// A real 10-way production burst on 2026-09-05 saw seven first-account beta
// failures and three requests whose second account hit the same verdict. Six
// distinct accounts keeps the retry bounded while making a repeated beta blip
// very unlikely to escape to the caller. Every failed task must independently
// pass the four-snapshot no-charge proof before it consumes another slot in
// this budget.
const maxBytePlusBetaAccountAttempts = 6

type bytePlusBetaRetryBudget struct {
	active              bool
	attempts            int
	lastErr             error
	nextAccountDeadline time.Time
}

// handle consumes one completed account result after the special retry chain
// has started (or starts it for the first verified beta failure). retry=true
// means the caller may select another, not-yet-attempted BytePlus account.
// A non-beta result ends the chain: accepted/ambiguous work keeps its native
// no-resubmit error, while a definite pre-acceptance failure receives the
// private exhausted marker solely to prevent cross-route fan-out.
func (budget *bytePlusBetaRetryBudget) handle(err error, now time.Time) (retry bool, terminal error) {
	verified := bytePlusBetaRetryVerified(err)
	if !budget.active && !verified {
		return false, err
	}
	if !verified {
		if byteplusNoResubmit(err) {
			return false, err
		}
		return false, errors.Join(err, errBytePlusRetryBudgetExhausted)
	}

	budget.active = true
	budget.attempts++
	budget.lastErr = err
	// Provider execution can itself take longer than the ordinary queue window.
	// Start a fresh bounded wait after each verified terminal result so a free
	// alternate is not rejected merely because the previous task ran slowly.
	budget.nextAccountDeadline = now.Add(providerAccountQueueWait)
	if budget.attempts >= maxBytePlusBetaAccountAttempts {
		return false, errors.Join(err, errBytePlusRetryBudgetExhausted)
	}
	return true, nil
}

// runPoolWithFailover drives a generation across a round-robin-ordered account
// list with per-error-class behavior, so a bad request never burns the whole
// pool while genuinely limited accounts still fail over:
//   - 额度耗尽 quota → mark the account and FAIL OVER to the next account
//     immediately (same-account retry can't help). Repeats until one succeeds or
//     the pool is exhausted.
//   - 认证失效 auth → refresh the token from its cookie and retry ONCE with the
//     fresh token; if it still auth-fails (or there's nothing to refresh, e.g.
//     chatgpt's JWT IS the credential), mark the account and fail over.
//   - 上游临时 temporary → record the failure (no disable/dead) and FAIL OVER to
//     the next unused account immediately. The failed credential is excluded
//     for the rest of the request. Identical temporary signatures stop after
//     three accounts; mixed failures may use up to six distinct accounts so a
//     few bad credentials cannot idle the rest of the pool.
//   - 参数错 / request-level (anything else) → return immediately, no retry, no
//     account penalty (the account isn't at fault).
//
// Returns the actual upstream error (never a synthetic "retry failed"). On
// success it stamps success_total/fails=0 on the winning account. classify maps
// a provider error to (isAuth, isQuota, isTemporary, isDead). refreshOnAuth
// (nil for providers whose token IS the credential) re-mints the account's token
// so an auth retry uses a FRESH token instead of replaying the stale one.
func (s *V1Service) runPoolWithFailover(ctx context.Context, eventID, pool string, active []model.TokenAccount, kind string,
	attempt func(token model.TokenAccount) ([]byte, error),
	classify func(error) (isAuth, isQuota, isTemporary, isDead bool),
	refreshOnAuth func(tokenID string) (model.TokenAccount, bool),
	tempFailover bool,
) ([]byte, error) {
	return s.runPoolWithFailoverPolicy(ctx, eventID, pool, active, kind, attempt, classify, refreshOnAuth, tempFailover, true)
}

// runPoolWithFailoverPolicy is the policy-bearing implementation. Temporary
// failures exclude that credential and continue to unused accounts. Adobe
// third-party images still pass retryTemporary=false so a later cross-provider
// fallback is not delayed; the flag is retained for call-site compatibility.
func (s *V1Service) runPoolWithFailoverPolicy(ctx context.Context, eventID, pool string, active []model.TokenAccount, kind string,
	attempt func(token model.TokenAccount) ([]byte, error),
	classify func(error) (isAuth, isQuota, isTemporary, isDead bool),
	refreshOnAuth func(tokenID string) (model.TokenAccount, bool),
	tempFailover bool,
	retryTemporary bool,
) ([]byte, error) {
	if plan, ok := dispatchPlanFromContext(ctx); ok {
		var routeErr error
		active, routeErr = s.routeAccounts(ctx, plan.Route, active)
		if routeErr != nil {
			return nil, routeErr
		}
		if len(active) == 0 {
			return nil, ErrNoProviderAccount
		}
	}
	policy := poolPolicy(ctx)
	_ = retryTemporary
	requestState := policy.accountRequest(ctx, pool)
	excludedAccounts := requestState.excluded
	refreshedAt := time.Now()
	var tempState tempFailoverState
	var durableErr error
	queueDeadline := time.Now().Add(providerAccountQueueWait)
	// A verified terminal BytePlus beta-instability verdict may walk a bounded
	// set of different accounts. The attempted set prevents cycling back to any
	// account already used by this request; the special budget also bypasses the
	// ordinary temporary-account budget and never crosses provider routes.
	var bytePlusBetaRetry bytePlusBetaRetryBudget
	attemptedAccounts := requestState.attempted
	for {
		var refreshErr error
		if time.Since(refreshedAt) >= time.Second {
			active, refreshErr = s.refreshPoolAccounts(ctx, pool, kind, active, excludedAccounts)
			s.demoteCoolingAccounts(pool, active)
			refreshedAt = time.Now()
		}
		if refreshErr != nil || len(active) == 0 {
			if bytePlusBetaRetry.active {
				return nil, errors.Join(bytePlusBetaRetry.lastErr, refreshErr)
			}
			if refreshErr != nil {
				return nil, refreshErr
			}
			if durableErr != nil {
				return nil, durableErr
			}
			return nil, ErrNoProviderAccount
		}
		counts, observed := s.conc.ActiveCounts(ctx, accountGateKeys(active))
		var lastErr error
		busy := 0
		staleTurn := false
		for _, token := range active {
			if excludedAccounts[token.ID] {
				continue
			}
			if bytePlusBetaRetry.active {
				if _, alreadyTried := attemptedAccounts[token.ID]; alreadyTried {
					continue
				}
			}
			slots := poolAccountConcurrency(pool, token)
			if observed && counts["conc:a:"+token.ID] >= int64(slots) {
				busy++
				continue
			}
			admitted, gateErr := s.acctAcquire(ctx, token.ID, eventID, slots)
			if gateErr != nil {
				if bytePlusBetaRetry.active {
					return nil, errors.Join(bytePlusBetaRetry.lastErr, gateErr)
				}
				return nil, gateErr
			}
			if !admitted {
				busy++
				continue
			}
			_, retry := attemptedAccounts[token.ID]
			attemptedAccounts[token.ID] = struct{}{}
			// release via defer so a panic or ctx cancel in tryAccount can't leak the job slot.
			data, failover, tempDead, err := func() ([]byte, bool, bool, error) {
				defer s.acctRelease(context.WithoutCancel(ctx), token.ID, eventID)
				return s.tryAccount(ctx, eventID, pool, token, kind, attempt, classify, refreshOnAuth, tempFailover, retry)
			}()
			if err == nil {
				return data, nil
			}
			if errors.Is(err, repo.ErrImageAccountOccupied) || errors.Is(err, repo.ErrImageTurnClaimed) {
				staleTurn = staleTurn || errors.Is(err, repo.ErrImageTurnClaimed)
				if !retry {
					delete(attemptedAccounts, token.ID)
				}
				busy++
				continue
			}
			lastErr = err
			durableErr = err
			isAuth, isQuota, _, isDead := classify(err)
			if excludeAfterAccountFailure(isAuth, isQuota, isDead, tempDead, err) {
				excludedAccounts[token.ID] = true
			}
			// Once the job's deadline is spent, another account can only fail on
			// the expired context and would mask the failure that consumed it.
			if ctx.Err() != nil {
				if bytePlusBetaRetry.active {
					// Preserve the verified-beta marker even when an alternate's final
					// bookkeeping races the generation deadline. Returning only the
					// alternate error here could incorrectly authorize route failover.
					return nil, errors.Join(bytePlusBetaRetry.lastErr, lastErr, ctx.Err())
				}
				return nil, lastErr
			}
			if bytePlusBetaRetry.active || (pool == "byteplus" && bytePlusBetaRetryVerified(err)) {
				retry, terminal := bytePlusBetaRetry.handle(err, time.Now())
				if terminal != nil {
					return nil, terminal
				}
				if retry {
					continue
				}
			}
			if tempDead {
				// Unused accounts are tried immediately. The same credential is
				// never retried in this request; identical signatures stop the
				// wave so a shared outage cannot walk the pool.
				if tempState.note(err) {
					return nil, lastErr
				}
			}
			if failover {
				continue
			}
			// temporary exhausted or request-level error → surface it, no fan-out.
			return nil, lastErr
		}

		if staleTurn && ctx.Err() == nil && time.Now().Before(queueDeadline) {
			plan, _ := dispatchPlanFromContext(ctx)
			active, refreshErr = s.routeAccounts(ctx, plan.Route, active)
			if refreshErr != nil {
				return nil, refreshErr
			}
			continue
		}
		if bytePlusBetaRetry.active && busy == 0 {
			return nil, bytePlusBetaRetry.lastErr
		}
		if lastErr != nil && busy == 0 && !bytePlusBetaRetry.active {
			return nil, lastErr
		}
		if busy == 0 {
			if durableErr != nil {
				return nil, durableErr
			}
			return nil, ErrProviderExecution
		}
		if policy.fastFailover && !bytePlusBetaRetry.active {
			return nil, ErrConcurrencyFull
		}
		accountQueueDeadline := queueDeadline
		if bytePlusBetaRetry.active {
			accountQueueDeadline = bytePlusBetaRetry.nextAccountDeadline
		}
		if time.Now().After(accountQueueDeadline) {
			if bytePlusBetaRetry.active {
				return nil, bytePlusBetaRetry.lastErr
			}
			return nil, ErrConcurrencyFull
		}

		if !waitAccountQueue(ctx, accountQueueDeadline) {
			if bytePlusBetaRetry.active {
				return nil, errors.Join(bytePlusBetaRetry.lastErr, ctx.Err())
			}
			return nil, ErrConcurrencyFull
		}
	}
}

// tryAccount runs one account's attempt with the pool's retry policy:
// 额度耗尽/认证失效 → mark + failover; 上游临时 → record failure + failover (capped
// via the tempDead return); 参数错 → fail fast. Returns (data, failover,
// tempDead, err) — failover=true means move on to the next account. The per-account
// concurrency gate is held by the caller.
func (s *V1Service) tryAccount(ctx context.Context, eventID, pool string, token model.TokenAccount, kind string,
	attempt func(token model.TokenAccount) ([]byte, error),
	classify func(error) (isAuth, isQuota, isTemporary, isDead bool),
	refreshOnAuth func(tokenID string) (model.TokenAccount, bool),
	tempFailover bool,
	retry bool,
) ([]byte, bool, bool, error) {
	routeID := dispatchRouteFromContext(ctx)
	imageTurn := token.ImageTurn
	fresh, validationErr := s.revalidateDispatchAccount(ctx, pool, token.ID, kind, retry)
	if validationErr != nil {
		return nil, errors.Is(validationErr, ErrNoProviderAccount) || routeFailoverSafe(validationErr), false, validationErr
	}
	token = fresh
	authRefreshed := false
	for {
		if authRefreshed {
			fresh, err := s.revalidateDispatchAccount(ctx, pool, token.ID, kind, true)
			if err != nil {
				return nil, errors.Is(err, ErrNoProviderAccount) || routeFailoverSafe(err), false, err
			}
			token = fresh
		}
		var dispatchID string
		var reservation *model.QuotaReservation
		if routeID != "" {
			var attemptRow *model.DispatchAttempt
			var startErr error
			bookCtx := context.WithoutCancel(ctx)
			if pool == "chatgpt" && kind == "image" {
				attemptRow, startErr = s.models.Dispatch().StartImageWithinLimit(bookCtx, eventID, routeID, token.ID, poolAccountConcurrency(pool, token), imageTurn)
			} else {
				attemptRow, startErr = s.models.Dispatch().Start(bookCtx, eventID, routeID, token.ID)
			}
			if startErr != nil {
				return nil, false, false, startErr
			}
			dispatchID = attemptRow.ID
		}
		recordBookkeepingError("set generation account", s.events.SetAccount(ctx, eventID, token.ID, token.AccountEmail))
		recordBookkeepingError("touch generation account", s.tokens.TouchLastUsed(ctx, token.ID))
		if dispatchID != "" {
			plan, _ := dispatchPlanFromContext(ctx)
			bucketKey := strings.TrimSpace(plan.Route.QuotaBucketKey)
			if binding, bindingErr := s.models.Routes().AccountRoute(ctx, token.ID, routeID); bindingErr == nil && strings.TrimSpace(binding.QuotaBucketKey) != "" {
				bucketKey = strings.TrimSpace(binding.QuotaBucketKey)
			}
			bucketKey = dispatchQuotaBucket(plan, bucketKey)
			// Free model tastes are independent of the shared Adobe credit bucket.
			if bucketKey != "" && plan.Cost > 0 && !token.AdobeFreeAccount() {
				unit := "credits"
				if policy, ok := model.DecodeQuotaCostPolicy(plan.Route.QuotaCosts); ok && strings.TrimSpace(policy.Unit) != "" {
					unit = strings.TrimSpace(policy.Unit)
				}
				var startErr error
				reservation, startErr = s.models.Quotas().ReserveWithUnit(context.WithoutCancel(ctx), eventID, dispatchID, token.ID, bucketKey, unit, plan.Cost)
				if startErr != nil {
					if !errors.Is(startErr, repo.ErrQuotaUnavailable) {
						recordBookkeepingError("finish failed quota reservation", s.models.Dispatch().Finish(context.WithoutCancel(ctx), dispatchID, "failed", "temporary", "", errors.New("quota reservation unavailable")))
						return nil, false, false, startErr
					}
					quotaErr := providerQuotaError(pool, startErr)
					recordBookkeepingError("finish rejected quota dispatch", s.models.Dispatch().Finish(context.WithoutCancel(ctx), dispatchID, "failed", "quota", "", publicGenerationError(quotaErr)))
					return nil, true, false, quotaErr
				}
			}
		}
		recordBookkeepingError("mark generation submission phase", s.events.SetPhase(context.WithoutCancel(ctx), eventID, "submitting"))
		token.QuotaReserved = reservation != nil && reservation.BalanceKnown
		data, err := attempt(token)
		var upstreamRemaining *float64
		plan, _ := dispatchPlanFromContext(ctx)
		if routeID != "" && shouldRefreshDispatchQuota(plan, pool, reservation, err) {
			probeCtx := ctx
			if bytePlusBetaRetryVerified(err) {
				probeCtx = context.WithValue(ctx, quotaVerificationKey{}, true)
			}
			upstreamRemaining = s.refreshDispatchQuota(probeCtx, pool, token, kind)
		}
		finalizedErr := finalizeBytePlusRetryVerification(err, upstreamRemaining)
		if finalizedErr != err {
			// The final quota refresh is newer than the closure's two confirmations.
			// A delayed debit or unavailable snapshot revokes retry permission while
			// preserving the provider's accepted terminal error and task ID.
			err = finalizedErr
		}
		state, failureClass := dispatchFailureClass(err)
		if reservation != nil {
			quotaCtx := context.WithoutCancel(ctx)
			if errors.Is(err, chatgpt.ErrTaskAccepted) || errors.Is(err, grok.ErrTaskAccepted) {
				// A terminal content rejection still consumed an accepted attempt.
				// Closing its dispatch must not refund the daily generation.
				recordBookkeepingError("settle accepted dispatch quota", s.models.Quotas().Settle(quotaCtx, reservation.ID, upstreamRemaining))
			} else if errors.Is(err, byteplus.ErrRetryableTaskFailed) && !bytePlusBetaRetryVerified(err) {
				// The task is definitely terminal, so close its dispatch; without a
				// no-charge proof, settle rather than refund the reservation.
				recordBookkeepingError("settle unverified beta dispatch quota", s.models.Quotas().Settle(quotaCtx, reservation.ID, upstreamRemaining))
			} else {
				switch state {
				case "succeeded", "accepted":
					recordBookkeepingError("settle dispatch quota", s.models.Quotas().Settle(quotaCtx, reservation.ID, upstreamRemaining))
				case "unknown":
					recordBookkeepingError("mark dispatch quota uncertain", s.models.Quotas().MarkUncertain(quotaCtx, reservation.ID))
				default:
					if failureClass == "quota" && !errors.Is(err, adobe.ErrTrialExhausted) {
						// An explicit provider quota verdict is authoritative. Releasing the
						// hold after a refreshed zero would add the request cost back and make
						// the exhausted bucket immediately schedulable again.
						if upstreamRemaining == nil {
							zero := 0.0
							upstreamRemaining = &zero
						}
						recordBookkeepingError("settle exhausted dispatch quota", s.models.Quotas().Settle(quotaCtx, reservation.ID, upstreamRemaining))
					} else {
						recordBookkeepingError("release dispatch quota", s.models.Quotas().Release(quotaCtx, reservation.ID))
					}
				}
			}
		}
		if dispatchID != "" {
			recordBookkeepingError("finish dispatch attempt", s.models.Dispatch().Finish(context.WithoutCancel(ctx), dispatchID, state, failureClass, dispatchUpstreamTaskID(err), publicGenerationError(err)))
			// Accepted create_task outcomes use failure_class=temporary so recovery can
			// keep the attempt pending without authorizing failover. That class must not
			// demote account_model_routes: otherwise RouteDetails counts every in-flight
			// ChatGPT/Grok/BytePlus acceptance as cooldown (mapping looked like healthy/bound
			// while overview available=0 / accounts cooling).
			if class, ok, record := routeBookkeepingAfterDispatch(state, failureClass, err); record {
				recordBookkeepingError("record account route result", s.models.Routes().RecordAccountRouteResult(context.WithoutCancel(ctx), token.ID, routeID, class, ok))
			}
		}
		if err == nil {
			patch := map[string]any{
				"last_used_at":  time.Now(),
				"success_total": gorm.Expr("success_total + 1"),
				"fails":         0,
			}
			var updateErr error
			quota, known := token.Meta["adobe_"+kind+"_quota"].(map[string]any)
			if pool == "adobe" && known && quota["trial"] == true {
				metaPatch := map[string]any{}
				updated := map[string]any{}
				for key, value := range quota {
					updated[key] = value
				}
				remaining, _ := anyFloat(quota["remaining"])
				total, _ := anyFloat(quota["total"])
				remaining--
				if remaining < 0 {
					remaining = 0
				}
				updated["remaining"] = remaining
				updated["used"] = total - remaining
				updated["exhausted"] = remaining == 0
				metaPatch["adobe_"+kind+"_quota"] = updated
				if remaining == 0 {
					patch[kind+"_limited"] = true
					metaPatch["adobe_"+kind+"_trial_exhausted"] = true
					if kind == "image" && token.VideoLimited || kind == "video" && token.ImageLimited {
						patch["status"] = "quota"
					}
				}
				updateErr = s.tokens.UpdateMergingMeta(context.WithoutCancel(ctx), pool, token.ID, metaPatch, patch)
			} else {
				_, updateErr = s.tokens.Update(context.WithoutCancel(ctx), pool, token.ID, patch)
			}
			recordBookkeepingError("record account success", updateErr)
			return data, false, false, nil
		}
		if failureClass == "entitlement" {
			// Entitlement is scoped to this account+route. The durable binding was
			// disabled above; the credential remains healthy for every other route.
			return nil, true, false, err
		}
		if errors.Is(err, grok.ErrTaskAccepted) && failureClass == "quota" {
			s.markTokenFailure(ctx, pool, token, kind, false, true)
		}
		if errors.Is(err, chatgpt.ErrTaskAccepted) || errors.Is(err, chatgpt.ErrTaskSubmissionUnknown) || errors.Is(err, grok.ErrTaskAccepted) || errors.Is(err, muse.ErrTaskSubmissionUnknown) {
			return nil, false, false, err
		}
		isAuth, isQuota, isTemp, isDead := classify(err)
		if isQuota {
			// Image and video free tastes are separate. Exhaustion only stops
			// this kind; it does not invalidate the login or the other allowance.
			if errors.Is(err, adobe.ErrTrialExhausted) {
				s.markAdobeFreeTrialExhausted(ctx, pool, token, kind)
				return nil, true, false, err
			}
			if shouldMarkAccountQuota(err) {
				s.markTokenFailure(ctx, pool, token, kind, false, true)
			}
			return nil, true, false, err
		}
		if isAuth {
			// Refresh from cookie and retry ONCE; otherwise the credential is dead.
			if refreshOnAuth != nil && !authRefreshed {
				if refreshed, ok := refreshOnAuth(token.ID); ok {
					token = refreshed
					authRefreshed = true
					continue
				}
			}
			s.markTokenFailure(ctx, pool, token, kind, true, false)
			s.coolDownAccountWithToken(pool, token)
			return nil, true, false, err
		}
		if errors.Is(err, muse.ErrNotActivated) || errors.Is(err, muse.ErrVMDisabled) || errors.Is(err, muse.ErrConfidentialVM) {
			if pool == "muse" && errors.Is(err, muse.ErrVMDisabled) {
				recordBookkeepingError("mark muse vm disabled", s.tokens.UpdateMergingMeta(context.WithoutCancel(ctx), pool, token.ID, map[string]any{
					"muse_vm_state":    "DISABLED",
					"muse_renew_error": "云端工作区已被上游停用 (VM DISABLED)",
					"muse_renew_note":  "上游 VM 已停用，已自动停用该账号",
				}, map[string]any{
					"last_used_at": time.Now(),
					"fail_total":   gorm.Expr("fail_total + 1"),
					"fails":        gorm.Expr("fails + 1"),
					"status":       "disabled",
					"dead":         true,
				}))
			} else {
				s.markTokenDead(ctx, pool, token, kind)
			}
			return nil, true, false, err
		}
		// Fatal / temporary-under-failover-policy upstream error.
		if isDead || (isTemp && tempFailover) {
			if tempFailover {
				// Ops policy (adobe): NEVER kill on these upstream errors — a
				// genuinely bad account and a transient Adobe blip (429/5xx/
				// overload) look the same, and killing wipes healthy accounts.
				// Record the failure and fail over to the next unused account (no
				// disable/dead). The caller excludes this credential and stops
				// after identical temporary signatures or the unique-account cap.
				s.markTokenUpstreamFailure(ctx, pool, token)
				if pool == "muse" && muse.IsSessionUnassigned(err) {
					s.coolDownAccountFor(pool, token.ID, museSessionUnassignedCooldown)
					s.rotateAccountProxy(pool, token)
				} else {
					s.coolDownAccountWithToken(pool, token)
				}
				return nil, true, true, err
			}
			s.markTokenDead(ctx, pool, token, kind)
			// Permanent account death must not consume the temporary-failure cap.
			return nil, true, false, err
		}
		if isTemp {
			// Temporary upstream error → record it against the upstream (not the
			// account) and fail over to the NEXT account, capped via the tempDead
			// return so a pool-wide blip can't fan one request across the whole pool.
			s.markTokenUpstreamFailure(ctx, pool, token)
			s.coolDownAccountWithToken(pool, token)
			return nil, true, true, err
		}
		return nil, false, false, err // 参数错 / request-level
	}
}

func dispatchUpstreamTaskID(err error) string {
	if id := chatgpt.AcceptedTaskID(err); id != "" {
		return id
	}
	if taskURL := grok.AcceptedTaskURL(err); taskURL != "" {
		return taskURL
	}
	if err == nil {
		return ""
	}
	return byteplus.AcceptedTaskID(err)
}

func providerQuotaError(pool string, cause error) error {
	switch pool {
	case "adobe":
		return fmt.Errorf("%w: %w", adobe.ErrQuotaExhausted, cause)
	case "byteplus":
		return fmt.Errorf("%w: %w", byteplus.ErrQuotaExhausted, cause)
	case "chatgpt":
		return fmt.Errorf("%w: %w", chatgpt.ErrQuotaExhausted, cause)

	case "grok":
		return fmt.Errorf("%w: %w", grok.ErrQuotaExhausted, cause)

	case "muse":
		return fmt.Errorf("%w: %w", muse.ErrQuotaExhausted, cause)

	default:
		return fmt.Errorf("%w: %v", ErrProviderQuota, cause)
	}
}

// refreshDispatchQuota reconciles unknown costs and explicit billing proofs.
// Known costs settle the existing local reservation without a second request.
func (s *V1Service) refreshDispatchQuota(parent context.Context, pool string, token model.TokenAccount, kind string) *float64 {
	plan, ok := dispatchPlanFromContext(parent)
	if !ok || strings.TrimSpace(plan.Route.QuotaBucketKey) == "" {
		return nil
	}
	if pool == "chatgpt" && kind != "image" || pool == "grok" && kind == "text" {
		return nil
	}
	probeTimeout := 30 * time.Second
	if pool == "chatgpt" {
		probeTimeout = 10 * time.Second
	}
	probeCtx, cancel := context.WithTimeout(context.WithoutCancel(parent), probeTimeout)
	defer cancel()
	reason := repo.QuotaProbeUsage
	if force, _ := parent.Value(quotaVerificationKey{}).(bool); force {
		reason = repo.QuotaProbeVerification
	}
	data, err := runQuotaRefresh(probeCtx, s.models.Quotas(), pool, token.ID, reason, nil, func(probeCtx context.Context) (map[string]any, error) {
		var data map[string]any
		var err error
		switch pool {
		case "adobe":
			if s.adobe != nil {
				data, err = s.adobe.FetchCreditsBalance(probeCtx, token.ID, token.Value)
			}
		case "byteplus":
			if s.byteplus != nil {
				data, err = s.byteplus.FetchCreditsBalance(probeCtx, token.Value)
			}
		case "chatgpt":
			if s.chatgpt != nil && kind == "image" {
				data, err = s.chatgpt.FetchImageQuota(probeCtx, token.Value)
			}

		case "grok":
			if s.grok != nil && kind != "text" {
				data, err = s.grok.FetchCreditsBalance(probeCtx, token.Value)
			}

		}
		return data, err
	})
	if err != nil || data == nil || boolValueWithDefault(data["unknown"], false) || boolValueWithDefault(data["auth_failed"], false) {
		return nil
	}
	remaining, hasRemaining := anyFloat(data["remaining"])
	if !hasRemaining {
		return nil
	}
	var total *float64
	if value, exists := anyFloat(data["total"]); exists {
		total = &value
	}
	metaPatch := map[string]any{"cached_quota_at": int(time.Now().Unix())}
	if total != nil {
		metaPatch["cached_quota_total"] = canonicalQuotaNumber(*total)
	}
	if used, exists := anyFloat(data["used"]); exists {
		metaPatch["cached_quota_used"] = canonicalQuotaNumber(used)
	}
	patch := map[string]any{}
	if pool == "chatgpt" {
		metaPatch["quota_probe_unknown"] = false
		metaPatch["quota_probe_error"] = nil
		if remaining <= 0 {
			patch["status"] = gorm.Expr("CASE WHEN status = 'active' THEN 'quota' ELSE status END")
		}
		if strings.TrimSpace(token.CachedQuotaResetAfter) == "" {
			patch["cached_quota_reset_after"] = gorm.Expr("COALESCE(NULLIF(cached_quota_reset_after, ''), ?)", time.Now().UTC().Truncate(24*time.Hour).Add(24*time.Hour).Format(time.RFC3339))
		}
	}
	if rawReset := strings.TrimSpace(stringValue(data["reset_after"])); rawReset != "" {
		patch["cached_quota_reset_after"] = rawReset
	} else if rawReset := strings.TrimSpace(stringValue(data["available_until"])); rawReset != "" {
		patch["cached_quota_reset_after"] = rawReset
	}
	tokenErr := s.tokens.UpdateMergingMeta(context.WithoutCancel(parent), pool, token.ID, metaPatch, patch)
	recordBookkeepingError("refresh quota account metadata", tokenErr)
	return &remaining
}

func shouldMarkAccountQuota(err error) bool {
	return !errors.Is(err, errAccountTaskQuota) && !errors.Is(err, adobe.ErrTrialExhausted)
}

func poolAccountConcurrency(pool string, item model.TokenAccount) int {
	// Serialize each free account so concurrent requests cannot pass the
	// last free slot before its successful completion updates the counter.
	if item.AdobeFreeAccount() {
		return 1
	}
	if item.Concurrency > 0 {
		return min(item.Concurrency, 20)
	}
	if pool == "grok" {
		return grokConcurrencyPerAccount
	}
	if pool == "adobe" {
		if total, ok := jsonMapInt(item.Meta, "cached_quota_total"); ok && total >= 10000 {
			return adobePointsConcurrencyPerAccount
		}
	}
	return 1
}

// markTokenFailure applies Python mark_bad semantics for a failed generation
// attempt against a pool token. It always bumps fail counters; the status side
// effects depend on the failure reason and the provider/pool.
//
//   - quota:  status="quota"; when no cached_quota_reset_after is present, set
//     quota_recover_at to next UTC midnight so the maintenance loop can revive it.
//   - auth on chatgpt: status="disabled" + dead=true (the access token IS the
//     credential; a 401 means it's dead).
//   - auth on adobe: NOT disabled/dead — the access token auto-refreshes from the
//     cookie, so rotate for this request and let the refresh loop mint a new one.
//   - other (non-auth/non-quota): NEITHER pool is auto-disabled — accounts stay
//     active/green and fails is tracked only for rotation ordering.
func (s *V1Service) markTokenFailure(ctx context.Context, pool string, token model.TokenAccount, kind string, isAuth, isQuota bool) {
	patch := map[string]any{
		"last_used_at": time.Now(),
		"fail_total":   gorm.Expr("fail_total + 1"),
		"fails":        gorm.Expr("fails + 1"),
	}
	switch {
	case isQuota:
		// Adobe and Muse enforce image and video quotas independently: a
		// video-quota wall must not block image requests (and vice-versa).
		// Flag only the failing kind, and only sink the account into the shared
		// "quota" status once BOTH kinds are limited.
		if pool == "adobe" || pool == "muse" {
			imageLimited := token.ImageLimited
			videoLimited := token.VideoLimited
			if kind == "video" {
				videoLimited = true
				patch["video_limited"] = true
			} else {
				imageLimited = true
				patch["image_limited"] = true
			}
			if imageLimited && videoLimited {
				patch["status"] = "quota"
			}
		} else {
			patch["status"] = "quota"
		}
		if strings.TrimSpace(token.CachedQuotaResetAfter) == "" {
			recoverAt := time.Unix((time.Now().Unix()/86400+1)*86400, 0).UTC()
			if pool == "muse" {
				// Muse uses a rolling 7-day window; pause this kind for 24h before
				// allowing RecoverQuota to probe whether rolling slots have freed.
				recoverAt = time.Now().UTC().Add(24 * time.Hour)
			}
			patch["quota_recover_at"] = &recoverAt
		}
	case isAuth:
		// Adobe auth failures are NOT disabling: the access token refreshes from
		// the cookie. ChatGPT/BytePlus/Runway credentials cannot be refreshed by
		// this request path, so a definitive auth failure disables the account.
		// grok is intentionally excluded: a grok sso can momentarily 401 while
		// still valid (upstream blip / proxy / anti-bot), so an auth failure just
		// fails over for this request without permanently killing the account.
		// muse accounts carrying __Host-hatch_one_tap are disabled inside
		// RenewMuseAccountOnAuth only on confirmed auth rejection, so a
		// transient One-Tap outage won't permanently kill a recoverable account.
		if pool == "chatgpt" || pool == "byteplus" || (pool == "muse" && (s.refresh == nil || !muse.HasOneTapCookie(token.Value))) {
			patch["status"] = "disabled"
			patch["dead"] = true
		}
	default:
		// Neither pool is auto-disabled on generic (non-auth / non-quota) failures
		// — the account usually still works, so it stays active (green). fails is
		// only tracked for rotation ordering. (A chatgpt *auth* failure still marks
		// the token dead in the isAuth case above; that is a genuinely dead token.)
	}
	_, updateErr := s.tokens.Update(context.WithoutCancel(ctx), pool, token.ID, patch)
	recordBookkeepingError("record account failure", updateErr)
}

// markTokenUpstreamFailure records a failure caused by the provider itself
// (overload / 5xx / circuit open) WITHOUT touching the account's own health
// counters: during an upstream outage every account fails identically, so
// charging it to fails/fail_total makes a perfectly healthy pool look dead in
// the admin UI (and drowns real per-account problems in noise).
func (s *V1Service) markTokenUpstreamFailure(ctx context.Context, pool string, token model.TokenAccount) {
	_, updateErr := s.tokens.Update(context.WithoutCancel(ctx), pool, token.ID, map[string]any{
		"last_used_at":   time.Now(),
		"upstream_fails": gorm.Expr("upstream_fails + 1"),
	})
	recordBookkeepingError("record upstream failure", updateErr)
}

func (s *V1Service) markAdobeFreeTrialExhausted(ctx context.Context, pool string, token model.TokenAccount, kind string) {
	if kind != "image" && kind != "video" {
		return
	}
	otherCol := "video_limited"
	if kind == "video" {
		otherCol = "image_limited"
	}
	patch := map[string]any{
		"last_used_at":     time.Now(),
		"fail_total":       gorm.Expr("fail_total + 1"),
		"fails":            gorm.Expr("fails + 1"),
		"quota_recover_at": nil,
		kind + "_limited":  true,
		"status":           gorm.Expr("CASE WHEN " + otherCol + " THEN 'quota' ELSE status END"),
	}
	err := s.tokens.UpdateMergingMeta(context.WithoutCancel(ctx), pool, token.ID, map[string]any{"adobe_" + kind + "_trial_exhausted": true}, patch)
	recordBookkeepingError("mark adobe model trial exhausted", err)
}

// markTokenDead disables an account and marks it dead on a fatal upstream error
// (a non-overload temporary Adobe failure that ops policy treats as account death).
func (s *V1Service) markTokenDead(ctx context.Context, pool string, token model.TokenAccount, kind string) {
	_, updateErr := s.tokens.Update(context.WithoutCancel(ctx), pool, token.ID, map[string]any{
		"last_used_at": time.Now(),
		"fail_total":   gorm.Expr("fail_total + 1"),
		"fails":        gorm.Expr("fails + 1"),
		"status":       "disabled",
		"dead":         true,
	})
	recordBookkeepingError("mark account dead", updateErr)
}

// nextCursor returns the pool's current round-robin position and advances it by
// one. Concurrent callers get different cursor values; changing candidate
// groups can still overlap, so the atomic account gate enforces capacity.
//
// The counter lives in Redis so the rotation survives restarts: with a
// per-process counter every deploy reset it to 0 and the scheduler kept
// re-picking the head of the account list, leaving most of a large pool idle.
// The in-memory fallback (Redis down/unset) starts at a random offset for the
// same reason.
func (s *V1Service) nextCursor(pool string) uint64 {
	if n, ok := s.conc.NextCursor(context.Background(), pool); ok {
		return n
	}
	v, _ := s.tokenCursors.LoadOrStore(pool, randomCursor())
	return atomic.AddUint64(v.(*uint64), 1) - 1
}

func randomCursor() *uint64 {
	start := rand.Uint64()
	return &start
}

// routeBookkeepingAfterDispatch decides whether a finished dispatch should update
// the durable account-route binding. state=accepted means create_task already
// succeeded; recovery records the terminal outcome and must not be preceded by a
// temporary-failure cooldown write.
func routeBookkeepingAfterDispatch(state, failureClass string, err error) (class string, success bool, record bool) {
	if state == "accepted" {
		return "", false, false
	}
	return failureClass, err == nil, true
}

// coolDownAccount demotes an account in its pool's rotation for a short window
// after an upstream failure (see acctCooldowns).
func (s *V1Service) coolDownAccount(pool, accountID string) {
	s.coolDownAccountFor(pool, accountID, accountFailureCooldown)
}

func (s *V1Service) coolDownAccountFor(pool, accountID string, duration time.Duration) {
	if accountID == "" {
		return
	}
	s.acctCooldowns.Store(pool+":"+accountID, time.Now().Add(duration))
}

func (s *V1Service) coolDownAccountWithToken(pool string, token model.TokenAccount) {
	s.coolDownAccount(pool, token.ID)
	// Adobe correlates IMS + generate-async as one browser session. Temporary
	// "system under load" responses are often WAF/fingerprint masks; rotating
	// the residential exit after them makes the same token roam IPs and
	// reinforces the reject. Keep the sticky lease for adobe temp cool-downs.
	if pool == "adobe" {
		return
	}
	s.rotateAccountProxy(pool, token)
}

func (s *V1Service) rotateAccountProxy(pool string, token model.TokenAccount) {
	switch pool {
	case "chatgpt":
		if s.chatgpt != nil {
			s.chatgpt.RotateProxySession(token.Value)
		}
	case "grok":
		if s.grok != nil {
			s.grok.RotateProxySession(token.Value)
		}
	case "adobe":
		if s.adobe != nil {
			s.adobe.RotateProxySession(token.ID)
		}
	case "byteplus":
		if s.byteplus != nil {
			s.byteplus.RotateProxySession(token.Value)
		}
	case "muse":
		if s.muse != nil {
			s.muse.RotateProxySession(token.Value)
		}
	}
}

func (s *V1Service) accountCooling(pool, accountID string) bool {
	key := pool + ":" + accountID
	v, ok := s.acctCooldowns.Load(key)
	if !ok {
		return false
	}
	until, _ := v.(time.Time)
	if time.Now().Before(until) {
		return true
	}
	s.acctCooldowns.Delete(key)
	return false
}

func (s *V1Service) rotateRoundRobin(pool string, items []model.TokenAccount) {
	if len(items) <= 1 {
		return
	}
	// Accounts that just failed upstream are demoted behind the healthy ones (but
	// never removed — they're still tried if everything else is busy/cooling).
	// Weight = priority: higher-weight accounts come first, so the scheduler tries
	// them before lower-weight ones (and only falls through when they're at their
	// concurrency cap). Within the SAME cooling state and weight all accounts are
	// equal, so they're rotated by the pool cursor for even distribution.
	cooling := make(map[string]bool, len(items))
	for _, item := range items {
		cooling[item.ID] = s.accountCooling(pool, item.ID)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if cooling[items[i].ID] != cooling[items[j].ID] {
			return !cooling[items[i].ID]
		}
		if items[i].Weight != items[j].Weight {
			return items[i].Weight > items[j].Weight
		}
		return items[i].ID < items[j].ID
	})
	start := s.nextCursor(pool)
	for i := 0; i < len(items); {
		j := i + 1
		for j < len(items) && items[j].Weight == items[i].Weight && cooling[items[j].ID] == cooling[items[i].ID] {
			j++
		}
		if g := j - i; g > 1 {
			off := int(start % uint64(g))
			if off != 0 {
				grp := items[i:j]
				rot := make([]model.TokenAccount, 0, g)
				rot = append(rot, grp[off:]...)
				rot = append(rot, grp[:off]...)
				copy(grp, rot)
			}
		}
		i = j
	}
}
