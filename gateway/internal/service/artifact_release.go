package service

import (
	"context"
	"strings"
	"time"

	"github.com/yypyyd/infinite-canvas/gateway/internal/model"
)

// builtinArtifactRetention is the fallback lifetime of pool-side copies that
// 幻图 archives into its own user file storage. Normal requests release the
// pool copy right after archiving succeeds; this window covers archive retries,
// late delivery (2h after refund) and process crashes so the same media is not
// kept twice for the pool's global 30-day artifact window.
const builtinArtifactRetention = 6 * time.Hour

func builtinArtifactDir() string {
	return "api-" + sanitizeOwnerName(model.BuiltinCredentialID)
}

// shortRetentionArtifact reports whether a stored object is a pool-side copy
// whose canonical bytes live in 幻图's own file storage.
func shortRetentionArtifact(key string) bool {
	dir := builtinArtifactDir()
	return key == dir || strings.HasPrefix(key, dir+"/") ||
		strings.HasPrefix(key, "cache/vid/") || strings.HasPrefix(key, "cache/img/")
}

// shouldStoreImageThumbnail skips pool-side thumbnails for the built-in caller:
// 幻图 archives every image into its own variant storage and releases the pool
// copy right after, so a pool thumbnail would only race the release and leave
// an orphan. Admin tests still get thumbnails for the pool gallery.
func shouldStoreImageThumbnail(principal *APIPrincipal) bool {
	return principal == nil || principal.Credential == nil || principal.Credential.ID != model.BuiltinCredentialID
}

// ReleaseImageArtifact drops the pool's copy of a completed built-in image
// after 幻图 archived the bytes. The event row stays for accounting/logs but no
// longer points at a missing object. Safe to call repeatedly.
func (s *V1Service) ReleaseImageArtifact(ctx context.Context, requestID string) error {
	requestID = strings.TrimSpace(requestID)
	if s == nil || s.events == nil || s.store == nil || !s.store.Configured() || requestID == "" {
		return nil
	}
	event, err := s.events.GetImageByRequestID(ctx, model.BuiltinCredentialID, requestID)
	if err != nil || event == nil || event.Status != "success" {
		return err
	}
	file := strings.TrimSpace(event.File)
	if !strings.HasPrefix(file, builtinArtifactDir()+"/") {
		return nil
	}
	if err := s.store.Delete(ctx, file); err != nil {
		return err
	}
	_ = s.store.Delete(ctx, ThumbKey(file))
	_, err = s.events.ClearFiles(ctx, []string{file})
	return err
}

// ReleaseVideoArtifact drops the pool's on-demand video cache copy after 幻图
// archived the clip. Other providers stream straight from the provider URL and
// have no pool-side copy to delete.
func (s *V1Service) ReleaseVideoArtifact(ctx context.Context, eventID string) error {
	eventID = strings.TrimSpace(eventID)
	if s == nil || s.store == nil || !s.store.Configured() || !strings.HasPrefix(eventID, "evt-") {
		return nil
	}
	return s.store.Delete(ctx, "cache/vid/"+eventID)
}
