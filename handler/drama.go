package handler

import (
	"encoding/json"
	"net/http"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/service"
)

func decodeOptionalDramaJSON(r *http.Request, target any) {
	if r.Body == nil {
		return
	}
	_ = json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(target)
}

func DramaPresets(w http.ResponseWriter, r *http.Request) {
	OK(w, service.DramaStylePresets())
}

func DramaProjects(w http.ResponseWriter, r *http.Request) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.ListDramaProjects(user)
	})
}

func CreateDramaProject(w http.ResponseWriter, r *http.Request) {
	var input service.SaveDramaProjectInput
	if !decodeCommerceJSON(w, r, &input) {
		return
	}
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.CreateDramaProject(user, input)
	})
}

func DramaProjectDetail(w http.ResponseWriter, r *http.Request, id string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.GetDramaProjectDetail(user, id)
	})
}

func UpdateDramaProject(w http.ResponseWriter, r *http.Request, id string) {
	var input service.SaveDramaProjectInput
	if !decodeCommerceJSON(w, r, &input) {
		return
	}
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.UpdateDramaProject(user, id, input)
	})
}

func DeleteDramaProject(w http.ResponseWriter, r *http.Request, id string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return map[string]bool{"ok": true}, service.DeleteDramaProject(user, id)
	})
}

func SaveDramaAsset(w http.ResponseWriter, r *http.Request, projectID string) {
	var input service.SaveDramaAssetInput
	if !decodeCommerceJSON(w, r, &input) {
		return
	}
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.SaveDramaAsset(user, projectID, input)
	})
}

func DeleteDramaAsset(w http.ResponseWriter, r *http.Request, assetID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return map[string]bool{"ok": true}, service.DeleteDramaAsset(user, assetID)
	})
}

func GenerateDramaAssetImage(w http.ResponseWriter, r *http.Request, assetID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.StartManualDramaAssetImage(user, assetID)
	})
}

func GenerateDramaAssetVoice(w http.ResponseWriter, r *http.Request, assetID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.GenerateDramaAssetVoiceSample(r.Context(), user, assetID)
	})
}

func CreateDramaEpisode(w http.ResponseWriter, r *http.Request, projectID string) {
	var input service.SaveDramaEpisodeInput
	if !decodeCommerceJSON(w, r, &input) {
		return
	}
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.CreateDramaEpisode(user, projectID, input)
	})
}

func DramaEpisodeDetail(w http.ResponseWriter, r *http.Request, episodeID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.GetDramaEpisodeDetail(user, episodeID)
	})
}

func UpdateDramaEpisode(w http.ResponseWriter, r *http.Request, episodeID string) {
	var input service.SaveDramaEpisodeInput
	if !decodeCommerceJSON(w, r, &input) {
		return
	}
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.UpdateDramaEpisode(user, episodeID, input)
	})
}

func DeleteDramaEpisode(w http.ResponseWriter, r *http.Request, episodeID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return map[string]bool{"ok": true}, service.DeleteDramaEpisode(user, episodeID)
	})
}

func ParseDramaEpisodeScript(w http.ResponseWriter, r *http.Request, episodeID string) {
	var input struct {
		ReplaceUnlocked bool `json:"replaceUnlocked"`
	}
	decodeOptionalDramaJSON(r, &input)
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.ParseDramaEpisodeScript(r.Context(), user, episodeID, input.ReplaceUnlocked)
	})
}

func RunDramaEpisodePipeline(w http.ResponseWriter, r *http.Request, episodeID string) {
	var input service.RunDramaPipelineInput
	decodeOptionalDramaJSON(r, &input)
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.StartDramaEpisodePipeline(user, episodeID, input)
	})
}

func CancelDramaEpisodePipeline(w http.ResponseWriter, r *http.Request, episodeID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.CancelDramaEpisodePipeline(user, episodeID)
	})
}

func ComposeDramaEpisode(w http.ResponseWriter, r *http.Request, episodeID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.ComposeDramaEpisode(r.Context(), user, episodeID)
	})
}

func GenerateDramaPublishKit(w http.ResponseWriter, r *http.Request, episodeID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.GenerateDramaPublishKit(r.Context(), user, episodeID)
	})
}

func CreateDramaShot(w http.ResponseWriter, r *http.Request, episodeID string) {
	var input service.SaveDramaShotInput
	if !decodeCommerceJSON(w, r, &input) {
		return
	}
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.CreateDramaShot(user, episodeID, input)
	})
}

func UpdateDramaShot(w http.ResponseWriter, r *http.Request, shotID string) {
	var input service.SaveDramaShotInput
	if !decodeCommerceJSON(w, r, &input) {
		return
	}
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.UpdateDramaShot(user, shotID, input)
	})
}

func DeleteDramaShot(w http.ResponseWriter, r *http.Request, shotID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return map[string]bool{"ok": true}, service.DeleteDramaShot(user, shotID)
	})
}

func ReorderDramaShots(w http.ResponseWriter, r *http.Request, episodeID string) {
	var input struct {
		ShotIDs []string `json:"shotIds"`
	}
	if !decodeCommerceJSON(w, r, &input) {
		return
	}
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.ReorderDramaShots(user, episodeID, input.ShotIDs)
	})
}

func SelectDramaShotTake(w http.ResponseWriter, r *http.Request, shotID string) {
	var input struct {
		TakeID string `json:"takeId"`
	}
	if !decodeCommerceJSON(w, r, &input) {
		return
	}
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.SelectDramaShotTake(user, shotID, input.TakeID)
	})
}

func GenerateDramaShotKeyframe(w http.ResponseWriter, r *http.Request, shotID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.StartManualDramaShotKeyframe(user, shotID)
	})
}

func GenerateDramaShotVideo(w http.ResponseWriter, r *http.Request, shotID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.StartManualDramaShotVideo(user, shotID)
	})
}

func GenerateDramaShotAudio(w http.ResponseWriter, r *http.Request, shotID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.GenerateDramaShotAudio(r.Context(), user, shotID, "manual", "")
	})
}

func InspectDramaShot(w http.ResponseWriter, r *http.Request, shotID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		shot, inspection, err := service.InspectDramaShot(r.Context(), user, shotID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"shot": shot, "inspection": inspection}, nil
	})
}

func SendDramaShotToCanvas(w http.ResponseWriter, r *http.Request, shotID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.SendDramaShotToCanvas(user, shotID)
	})
}

func SyncDramaShotFromCanvas(w http.ResponseWriter, r *http.Request, shotID string) {
	var input struct {
		StorageKey string `json:"storageKey"`
	}
	decodeOptionalDramaJSON(r, &input)
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.SyncDramaShotFromCanvas(r.Context(), user, shotID, input.StorageKey)
	})
}
