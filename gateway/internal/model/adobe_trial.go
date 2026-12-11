package model

import (
	"fmt"
	"strconv"
)

// Adobe paid-points accounts use the existing 10,000-credit classification.
// Accounts with no probed cached_quota_total yet are not assumed free unless a
// free trial exhaustion marker is already present.
func (a TokenAccount) AdobeFreeAccount() bool {
	if a.Pool != "adobe" {
		return false
	}
	if a.Meta == nil {
		return false
	}
	if a.Meta["adobe_image_trial_exhausted"] == true || a.Meta["adobe_video_trial_exhausted"] == true {
		return true
	}
	raw, ok := a.Meta["cached_quota_total"]
	if !ok || raw == nil {
		return false
	}
	total, err := strconv.ParseFloat(fmt.Sprint(raw), 64)
	if err != nil {
		return false
	}
	return total < 10000
}

func (a TokenAccount) AdobeTrialExhausted() bool {
	return a.Pool == "adobe" && a.ImageLimited && a.VideoLimited
}
