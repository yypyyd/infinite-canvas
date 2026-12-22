package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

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
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	type parseOutcome struct {
		detail model.DramaEpisodeDetail
		err    error
	}
	done := make(chan parseOutcome, 1)
	go func() {
		detail, err := service.ParseDramaEpisodeScript(r.Context(), user, episodeID, input.ReplaceUnlocked)
		done <- parseOutcome{detail: detail, err: err}
	}()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case res := <-done:
			if res.err != nil {
				FailError(w, res.err)
				return
			}
			OK(w, res.detail)
			return
		case <-ticker.C:
			writeAIKeepAlive(w)
		}
	}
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

func PreviewDramaBookImport(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(24 << 20); err != nil {
		// Also support plain JSON body for Google Sheet URL preview
		var input struct {
			ProjectID         string `json:"projectId"`
			SourceURL         string `json:"sourceUrl"`
			ChaptersPerVolume int    `json:"chaptersPerVolume"`
		}
		decodeOptionalDramaJSON(r, &input)
		withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
			return service.PreviewDramaBookImport(r.Context(), user, input.ProjectID, "", nil, input.SourceURL, input.ChaptersPerVolume)
		})
		return
	}
	projectID := r.FormValue("projectId")
	sourceURL := r.FormValue("sourceUrl")
	chaptersPerVol, _ := strconv.Atoi(r.FormValue("chaptersPerVolume"))
	var filename string
	var fileBytes []byte
	if file, header, err := r.FormFile("file"); err == nil {
		defer file.Close()
		filename = header.Filename
		data, readErr := io.ReadAll(io.LimitReader(file, (20<<20)+1))
		if readErr != nil {
			Fail(w, "读取上传文件失败")
			return
		}
		fileBytes = data
	}
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.PreviewDramaBookImport(r.Context(), user, projectID, filename, fileBytes, sourceURL, chaptersPerVol)
	})
}

func CommitDramaBookImport(w http.ResponseWriter, r *http.Request) {
	var input service.CommitDramaBookImportInput
	if !decodeCommerceJSON(w, r, &input) {
		return
	}
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.CommitDramaBookImport(user, input)
	})
}

func ListDramaVolumeChapters(w http.ResponseWriter, r *http.Request, volumeID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.ListDramaVolumeChapters(user, volumeID)
	})
}

func AdaptDramaVolume(w http.ResponseWriter, r *http.Request, volumeID string) {
	var input service.AdaptDramaVolumeInput
	decodeOptionalDramaJSON(r, &input)
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return service.StartDramaVolumeAdapt(user, volumeID, input)
	})
}

func GeneratePendingDramaAssets(w http.ResponseWriter, r *http.Request, projectID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		count, err := service.StartGeneratePendingDramaAssets(user, projectID)
		if err != nil {
			return nil, err
		}
		return map[string]int{"started": count}, nil
	})
}

func EnqueueDramaProjectQueue(w http.ResponseWriter, r *http.Request, projectID string) {
	var input struct {
		EpisodeIDs []string `json:"episodeIds"`
	}
	if !decodeCommerceJSON(w, r, &input) {
		return
	}
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		count, err := service.EnqueueDramaProjectEpisodes(user, projectID, input.EpisodeIDs)
		if err != nil {
			return nil, err
		}
		return map[string]int{"queued": count}, nil
	})
}

func PauseDramaProjectQueue(w http.ResponseWriter, r *http.Request, projectID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return map[string]bool{"ok": true}, service.PauseDramaProjectQueue(user, projectID)
	})
}

func ResumeDramaProjectQueue(w http.ResponseWriter, r *http.Request, projectID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return map[string]bool{"ok": true}, service.ResumeDramaProjectQueue(user, projectID)
	})
}

func ClearDramaProjectQueue(w http.ResponseWriter, r *http.Request, projectID string) {
	withCommerceUser(w, r, func(user model.AuthUser) (any, error) {
		return map[string]bool{"ok": true}, service.ClearDramaProjectQueue(user, projectID)
	})
}
