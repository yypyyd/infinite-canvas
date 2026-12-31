package service

import (
	"context"
	"testing"

	"github.com/yypyyd/infinite-canvas/model"
)

func TestReleaseArchivedPoolVideoOnlyForPoolEvents(t *testing.T) {
	previous := releasePoolVideoArtifact
	t.Cleanup(func() { releasePoolVideoArtifact = previous })
	var released []string
	releasePoolVideoArtifact = func(ctx context.Context, eventID string) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Errorf("release context should carry a deadline")
		}
		released = append(released, eventID)
		return nil
	}
	task := model.GenerationTask{ID: "task-video-release", ChannelID: BuiltinPoolChannelID, UpstreamTaskID: "evt-video-release"}
	releaseArchivedPoolVideo(task)
	if len(released) != 1 || released[0] != "evt-video-release" {
		t.Fatalf("expected pool video cache release, got %v", released)
	}
	released = nil
	task.ChannelID = "custom-channel"
	releaseArchivedPoolVideo(task)
	task.ChannelID, task.UpstreamTaskID = BuiltinPoolChannelID, "https://provider/video.mp4"
	releaseArchivedPoolVideo(task)
	if len(released) != 0 {
		t.Fatalf("non-pool or non-event video must not release cache: %v", released)
	}
}
