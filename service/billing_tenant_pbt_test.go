package service

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yypyyd/infinite-canvas/gateway"
	"github.com/yypyyd/infinite-canvas/model"
	"pgregory.net/rapid"
)

func TestPropertyCalculateRuleCreditsNeverOverflowsOrDropsToZero(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		mode := rapid.SampledFrom([]string{"fixed", "ratio", ""}).Draw(t, "mode")
		ruleCredits := rapid.IntRange(1, 10000).Draw(t, "ruleCredits")
		modelRatio := rapid.Float64Range(0.1, 100.0).Draw(t, "modelRatio")
		groupRatio := rapid.Float64Range(0.1, 5.0).Draw(t, "groupRatio")
		quantity := rapid.OneOf(
			rapid.IntRange(1, 1000),
			rapid.Just(math.MaxInt32),
			rapid.Just(math.MaxInt),
		).Draw(t, "quantity")

		rule := model.PricingRule{
			BillingMode: mode,
			Credits:     ruleCredits,
			ModelRatio:  modelRatio,
		}
		got := calculateRuleCredits(rule, quantity, groupRatio)
		if got <= 0 {
			t.Fatalf("calculateRuleCredits overflowed or returned <=0: mode=%s credits=%d qty=%d ratio=%v got=%d",
				mode, ruleCredits, quantity, groupRatio, got)
		}
		if got > maxSafeRuleCredits {
			t.Fatalf("calculateRuleCredits exceeded cap: got=%d cap=%d", got, maxSafeRuleCredits)
		}
	})
}

func TestPropertyVideoShotIDAndWorkDirPathContainment(t *testing.T) {
	workDir := t.TempDir()
	rapid.Check(t, func(t *rapid.T) {
		shotID := rapid.OneOf(
			rapid.String(),
			rapid.StringMatching(`[a-zA-Z0-9_-]{1,64}`),
			rapid.SampledFrom([]string{
				"../escape", "../../app/data/user-files/victim.mp4",
				"/etc/passwd", `..\..\windows`, "shot/sub", "shot..id", "",
			}),
		).Draw(t, "shotID")
		ext := rapid.SampledFrom([]string{".mp4", ".png", ".jpg", ""}).Draw(t, "ext")

		if !validVideoShotID(shotID) {
			return
		}
		dest, err := safeWorkDirFilePath(workDir, "shot-"+shotID+ext)
		if err != nil {
			t.Fatalf("valid shot id %q failed safeWorkDirFilePath: %v", shotID, err)
		}
		rel, err := filepath.Rel(workDir, dest)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			t.Fatalf("shot id %q escaped workDir: dest=%q rel=%q", shotID, dest, rel)
		}
	})
}

func TestPropertyAgentRunIDBudgetAttributionBijective(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		raw := rapid.OneOf(
			rapid.String(),
			rapid.StringMatching(`agent-run-[a-zA-Z0-9_-]{1,40}`),
			rapid.SampledFrom([]string{
				"agent-run-big:sub",
				"agent-run-big-completion-1",
				"agent-run-",
				"agent-run-a/b",
			}),
		).Draw(t, "runID")
		callID := rapid.StringMatching(`call-[a-z0-9]{4,12}`).Draw(t, "callID")

		if !validAgentRunID(raw) {
			return
		}
		for _, reqID := range []string{
			"agent:" + raw + ":" + callID,
			"agent-inspect:" + raw + ":" + callID,
			raw + "-completion-step1",
		} {
			if got := agentGenerationRunID(reqID); got != raw {
				t.Fatalf("budget attribution mismatch for runID=%q reqID=%q: got %q", raw, reqID, got)
			}
		}
	})
}

func TestPropertyModelAliasSuppressesRawNameAndRespectsEmptyMappings(t *testing.T) {
	origModels := builtinPoolModels
	defer func() { builtinPoolModels = origModels }()

	rapid.Check(t, func(t *rapid.T) {
		target := rapid.SampledFrom([]string{"gpt-image-2", "kling-4", "muse-image"}).Draw(t, "target")
		aliasName := rapid.StringMatching(`[a-z][a-z0-9-]{2,12}`).Filter(func(s string) bool {
			return s != target && s != "gpt-image-2" && s != "kling-4" && s != "muse-image"
		}).Draw(t, "alias")

		builtinPoolModels = func() []gateway.PoolModel {
			return []gateway.PoolModel{
				{
					ID: target, Modality: "image", Operations: []string{"generation"},
					Routes: []gateway.PoolRoute{{ID: "route-1", Provider: "adobe"}},
				},
			}
		}
		aliases := []model.PoolModelAlias{{Name: aliasName, Target: target, Enabled: true}}

		// Legacy unified pool channel must hide raw target once aliased.
		legacyCh, ok := builtinPoolChannel(aliases)
		if !ok {
			t.Fatalf("expected legacy pool channel")
		}
		hasAlias, hasRaw := false, false
		for _, cm := range legacyCh.Models {
			if cm.Model == aliasName && cm.UpstreamModel == target {
				hasAlias = true
			}
			if cm.Model == target {
				hasRaw = true
			}
		}
		if !hasAlias || hasRaw {
			t.Fatalf("legacy channel alias invariant broken: hasAlias=%v hasRaw=%v models=%+v", hasAlias, hasRaw, legacyCh.Models)
		}

		// Explicit empty ModelMappings ([] != nil) must NOT inherit global PoolModelAliases.
		enabled := true
		private := model.PrivateSetting{
			PoolModelAliases: aliases,
			BuiltinProviders: []model.BuiltinProviderSource{
				{Provider: "adobe", Enabled: &enabled, ModelMappings: []model.PoolModelAlias{}},
			},
		}
		channels := builtinProviderChannels(private)
		if len(channels) != 1 {
			t.Fatalf("expected 1 adobe channel, got %d", len(channels))
		}
		for _, cm := range channels[0].Models {
			if cm.Model == aliasName {
				t.Fatalf("cleared ModelMappings=[] unexpectedly inherited global alias %q", aliasName)
			}
		}
	})
}

func FuzzSafeWorkDirFilePath(f *testing.F) {
	workDir := f.TempDir()
	for _, seed := range []string{"", ".", "..", "../a.mp4", `..\a.mp4`, "/tmp/a.mp4", "shot-ok.mp4"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, name string) {
		dest, err := safeWorkDirFilePath(workDir, name)
		if err != nil {
			return
		}
		rel, err := filepath.Rel(workDir, dest)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			t.Fatalf("escaped workDir: name=%q dest=%q rel=%q", name, dest, rel)
		}
	})
}
