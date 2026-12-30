package model

// ReferralSetting controls one-level invitation registration rewards and
// first-recharge commission settlement.
type ReferralSetting struct {
	Enabled               bool `json:"enabled"`
	CommissionRate        int  `json:"commissionRate"`
	RegisterRewardCredits *int `json:"registerRewardCredits,omitempty"`
}
