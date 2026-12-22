package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yypyyd/infinite-canvas/model"
	"github.com/yypyyd/infinite-canvas/repository"
)

type SaveDramaProjectInput struct {
	Title           string `json:"title"`
	Description     string `json:"description"`
	AspectRatio     string `json:"aspectRatio"`
	Resolution      string `json:"resolution"`
	StyleKey        string `json:"styleKey"`
	StylePrompt     string `json:"stylePrompt"`
	WorldSummary    string `json:"worldSummary"`
	VoiceMode       string `json:"voiceMode"`
	TextModel       string `json:"textModel"`
	ImageModel      string `json:"imageModel"`
	VideoModel      string `json:"videoModel"`
	AudioModel      string `json:"audioModel"`
	CoverStorageKey string `json:"coverStorageKey"`
}

type SaveDramaAssetInput struct {
	ID                 string               `json:"id"`
	Kind               model.DramaAssetKind `json:"kind"`
	Name               string               `json:"name"`
	Description        string               `json:"description"`
	LockPrompt         string               `json:"lockPrompt"`
	ImageStorageKey    string               `json:"imageStorageKey"`
	VoiceID            string               `json:"voiceId"`
	VoiceInstructions  string               `json:"voiceInstructions"`
	RefAudioStorageKey string               `json:"refAudioStorageKey"`
	Locked             *bool                `json:"locked"`
}

type SaveDramaEpisodeInput struct {
	Title         string   `json:"title"`
	EpisodeNo     *int     `json:"episodeNo"`
	Script        *string  `json:"script"`
	Summary       *string  `json:"summary"`
	BGMStorageKey *string  `json:"bgmStorageKey"`
	BGMVolume     *float64 `json:"bgmVolume"`
	Transition    *string  `json:"transition"`
}

type SaveDramaShotInput struct {
	Title              *string                    `json:"title"`
	SceneAssetID       *string                    `json:"sceneAssetId"`
	CharacterAssetIDs  *[]string                  `json:"characterAssetIds"`
	PropAssetIDs       *[]string                  `json:"propAssetIds"`
	SpeakerAssetID     *string                    `json:"speakerAssetId"`
	DialogueMode       *string                    `json:"dialogueMode"`
	ContinueFromPrev   *bool                      `json:"continueFromPrev"`
	DurationSec        *int                       `json:"durationSec"`
	CameraMove         *string                    `json:"cameraMove"`
	LightingNote       *string                    `json:"lightingNote"`
	KeyframePrompt     *string                    `json:"keyframePrompt"`
	VisualPrompt       *string                    `json:"visualPrompt"`
	Dialogue           *string                    `json:"dialogue"`
	AudioMode          *string                    `json:"audioMode"`
	VideoModel         *string                    `json:"videoModel"`
	KeyframeStorageKey *string                    `json:"keyframeStorageKey"`
	AudioStorageKey    *string                    `json:"audioStorageKey"`
	TrimStartSec       *float64                   `json:"trimStartSec"`
	TrimEndSec         *float64                   `json:"trimEndSec"`
	ClearTrim          bool                       `json:"clearTrim"`
	Subtitles          *[]model.DramaSubtitleLine `json:"subtitles"`
	Locked             *bool                      `json:"locked"`
}

func ListDramaProjects(user model.AuthUser) ([]model.DramaProject, error) {
	if _, _, err := EnsureOrganization(user); err != nil {
		return nil, err
	}
	return repository.ListDramaProjects(user.OrganizationID)
}

func GetDramaProjectDetail(user model.AuthUser, projectID string) (model.DramaProjectDetail, error) {
	if _, _, err := EnsureOrganization(user); err != nil {
		return model.DramaProjectDetail{}, err
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, strings.TrimSpace(projectID))
	if err != nil {
		return model.DramaProjectDetail{}, err
	}
	if !ok {
		return model.DramaProjectDetail{}, safeMessageError{message: "剧目不存在"}
	}
	assets, err := repository.ListDramaAssets(user.OrganizationID, project.ID)
	if err != nil {
		return model.DramaProjectDetail{}, err
	}
	volumes, err := repository.ListDramaVolumes(user.OrganizationID, project.ID)
	if err != nil {
		return model.DramaProjectDetail{}, err
	}
	episodes, err := repository.ListDramaEpisodes(user.OrganizationID, project.ID)
	if err != nil {
		return model.DramaProjectDetail{}, err
	}
	project.AssetCount = len(assets)
	project.EpisodeCount = len(episodes)
	return model.DramaProjectDetail{Project: project, Assets: assets, Volumes: volumes, Episodes: episodes}, nil
}

func CreateDramaProject(user model.AuthUser, input SaveDramaProjectInput) (model.DramaProjectDetail, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaProjectDetail{}, err
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		return model.DramaProjectDetail{}, safeMessageError{message: "请填写剧目名称"}
	}
	aspectRatio := normalizeDramaAspectRatio(input.AspectRatio)
	resolution := normalizeDramaResolution(input.Resolution)
	styleKey, stylePrompt := resolveDramaStylePrompt(input.StyleKey, input.StylePrompt)
	voiceMode := normalizeDramaVoiceMode(input.VoiceMode)
	timestamp := now()
	project := model.DramaProject{
		ID:              newID("drp"),
		OrganizationID:  user.OrganizationID,
		UserID:          user.ID,
		Title:           truncateAgentRunes(title, 80),
		Description:     truncateAgentRunes(strings.TrimSpace(input.Description), 1000),
		AspectRatio:     aspectRatio,
		Resolution:      resolution,
		StyleKey:        styleKey,
		StylePrompt:     truncateAgentRunes(stylePrompt, 2000),
		WorldSummary:    truncateAgentRunes(strings.TrimSpace(input.WorldSummary), 4000),
		VoiceMode:       voiceMode,
		TextModel:       strings.TrimSpace(input.TextModel),
		ImageModel:      strings.TrimSpace(input.ImageModel),
		VideoModel:      strings.TrimSpace(input.VideoModel),
		AudioModel:      strings.TrimSpace(input.AudioModel),
		CoverStorageKey: strings.TrimSpace(input.CoverStorageKey),
		CreatedAt:       timestamp,
		UpdatedAt:       timestamp,
	}
	if err := repository.SaveDramaProject(project); err != nil {
		return model.DramaProjectDetail{}, err
	}
	// Automatically create Episode 1 so the user lands directly on an actionable workspace.
	ep1 := model.DramaEpisode{
		ID:             newID("dre"),
		OrganizationID: user.OrganizationID,
		ProjectID:      project.ID,
		UserID:         user.ID,
		EpisodeNo:      1,
		Title:          "第 1 集",
		Status:         model.DramaEpisodeStatusDraft,
		PipelineStage:  model.DramaPipelineStageIdle,
		BGMVolume:      0.22,
		Transition:     "cut",
		CreatedAt:      timestamp,
		UpdatedAt:      timestamp,
	}
	if err := repository.SaveDramaEpisode(ep1, timestamp); err != nil {
		return model.DramaProjectDetail{}, err
	}
	project.EpisodeCount = 1
	return model.DramaProjectDetail{Project: project, Assets: []model.DramaAsset{}, Volumes: []model.DramaVolume{}, Episodes: []model.DramaEpisode{ep1}}, nil
}

func UpdateDramaProject(user model.AuthUser, projectID string, input SaveDramaProjectInput) (model.DramaProject, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaProject{}, err
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, strings.TrimSpace(projectID))
	if err != nil {
		return model.DramaProject{}, err
	}
	if !ok {
		return model.DramaProject{}, safeMessageError{message: "剧目不存在"}
	}
	if title := strings.TrimSpace(input.Title); title != "" {
		project.Title = truncateAgentRunes(title, 80)
	}
	project.Description = truncateAgentRunes(strings.TrimSpace(input.Description), 1000)
	if input.AspectRatio != "" {
		project.AspectRatio = normalizeDramaAspectRatio(input.AspectRatio)
	}
	if input.Resolution != "" {
		project.Resolution = normalizeDramaResolution(input.Resolution)
	}
	if input.StyleKey != "" || input.StylePrompt != "" {
		project.StyleKey, project.StylePrompt = resolveDramaStylePrompt(firstPricingNonEmpty(input.StyleKey, project.StyleKey), input.StylePrompt)
	}
	project.WorldSummary = truncateAgentRunes(strings.TrimSpace(input.WorldSummary), 4000)
	if input.VoiceMode != "" {
		project.VoiceMode = normalizeDramaVoiceMode(input.VoiceMode)
	}
	project.TextModel = strings.TrimSpace(input.TextModel)
	project.ImageModel = strings.TrimSpace(input.ImageModel)
	project.VideoModel = strings.TrimSpace(input.VideoModel)
	project.AudioModel = strings.TrimSpace(input.AudioModel)
	if input.CoverStorageKey != "" {
		project.CoverStorageKey = strings.TrimSpace(input.CoverStorageKey)
	}
	project.UpdatedAt = now()
	if err := repository.SaveDramaProject(project); err != nil {
		return model.DramaProject{}, err
	}
	return project, nil
}

func DeleteDramaProject(user model.AuthUser, projectID string) error {
	if err := RequireOrganizationWrite(user); err != nil {
		return err
	}
	return repository.DeleteDramaProject(user.OrganizationID, strings.TrimSpace(projectID), now())
}

func SaveDramaAsset(user model.AuthUser, projectID string, input SaveDramaAssetInput) (model.DramaAsset, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaAsset{}, err
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, strings.TrimSpace(projectID))
	if err != nil {
		return model.DramaAsset{}, err
	}
	if !ok {
		return model.DramaAsset{}, safeMessageError{message: "剧目不存在"}
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return model.DramaAsset{}, safeMessageError{message: "请填写设定名称"}
	}
	kind := input.Kind
	if kind != model.DramaAssetKindCharacter && kind != model.DramaAssetKindScene && kind != model.DramaAssetKindProp {
		kind = model.DramaAssetKindCharacter
	}
	timestamp := now()
	var asset model.DramaAsset
	if id := strings.TrimSpace(input.ID); id != "" {
		existing, found, err := repository.GetDramaAsset(user.OrganizationID, id)
		if err != nil {
			return model.DramaAsset{}, err
		}
		if !found || existing.ProjectID != project.ID {
			return model.DramaAsset{}, safeMessageError{message: "设定资产不存在"}
		}
		asset = existing
	} else {
		asset = model.DramaAsset{
			ID:             newID("dra"),
			OrganizationID: user.OrganizationID,
			ProjectID:      project.ID,
			Status:         "idle",
			CreatedAt:      timestamp,
		}
	}
	asset.Kind = kind
	asset.Name = truncateAgentRunes(name, 60)
	asset.Description = truncateAgentRunes(strings.TrimSpace(input.Description), 1000)
	asset.LockPrompt = truncateAgentRunes(strings.TrimSpace(input.LockPrompt), 2000)
	asset.ImageStorageKey = strings.TrimSpace(input.ImageStorageKey)
	asset.VoiceID = strings.TrimSpace(input.VoiceID)
	asset.VoiceInstructions = truncateAgentRunes(strings.TrimSpace(input.VoiceInstructions), 500)
	asset.RefAudioStorageKey = strings.TrimSpace(input.RefAudioStorageKey)
	if input.Locked != nil {
		asset.Locked = *input.Locked
	}
	if asset.ImageStorageKey != "" {
		asset.Status = "ready"
		asset.ErrorMessage = ""
	}
	asset.UpdatedAt = timestamp
	if err := repository.SaveDramaAsset(asset, timestamp); err != nil {
		return model.DramaAsset{}, err
	}
	return asset, nil
}

func DeleteDramaAsset(user model.AuthUser, assetID string) error {
	if err := RequireOrganizationWrite(user); err != nil {
		return err
	}
	return repository.DeleteDramaAsset(user.OrganizationID, strings.TrimSpace(assetID), now())
}

func CreateDramaEpisode(user model.AuthUser, projectID string, input SaveDramaEpisodeInput) (model.DramaEpisode, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaEpisode{}, err
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, strings.TrimSpace(projectID))
	if err != nil {
		return model.DramaEpisode{}, err
	}
	if !ok {
		return model.DramaEpisode{}, safeMessageError{message: "剧目不存在"}
	}
	existing, err := repository.ListDramaEpisodes(user.OrganizationID, project.ID)
	if err != nil {
		return model.DramaEpisode{}, err
	}
	nextNo := 1
	for _, ep := range existing {
		if ep.EpisodeNo >= nextNo {
			nextNo = ep.EpisodeNo + 1
		}
	}
	if input.EpisodeNo != nil && *input.EpisodeNo > 0 {
		nextNo = *input.EpisodeNo
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = fmt.Sprintf("第 %d 集", nextNo)
	}
	timestamp := now()
	ep := model.DramaEpisode{
		ID:             newID("dre"),
		OrganizationID: user.OrganizationID,
		ProjectID:      project.ID,
		UserID:         user.ID,
		EpisodeNo:      nextNo,
		Title:          truncateAgentRunes(title, 80),
		Status:         model.DramaEpisodeStatusDraft,
		PipelineStage:  model.DramaPipelineStageIdle,
		BGMVolume:      0.22,
		Transition:     "cut",
		CreatedAt:      timestamp,
		UpdatedAt:      timestamp,
	}
	if input.Script != nil {
		ep.Script = strings.TrimSpace(*input.Script)
	}
	if err := repository.SaveDramaEpisode(ep, timestamp); err != nil {
		return model.DramaEpisode{}, err
	}
	return ep, nil
}

func GetDramaEpisodeDetail(user model.AuthUser, episodeID string) (model.DramaEpisodeDetail, error) {
	if _, _, err := EnsureOrganization(user); err != nil {
		return model.DramaEpisodeDetail{}, err
	}
	ep, ok, err := repository.GetDramaEpisode(user.OrganizationID, strings.TrimSpace(episodeID))
	if err != nil {
		return model.DramaEpisodeDetail{}, err
	}
	if !ok {
		return model.DramaEpisodeDetail{}, safeMessageError{message: "分集不存在"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, ep.ProjectID)
	if err != nil || !ok {
		return model.DramaEpisodeDetail{}, safeMessageError{message: "剧目不存在"}
	}
	assets, err := repository.ListDramaAssets(user.OrganizationID, project.ID)
	if err != nil {
		return model.DramaEpisodeDetail{}, err
	}
	shots, err := repository.ListDramaShots(user.OrganizationID, ep.ID)
	if err != nil {
		return model.DramaEpisodeDetail{}, err
	}
	reconcileInFlightDramaState(user, project, ep, assets, shots)
	ep.ShotCount = len(shots)
	for _, s := range shots {
		if s.VideoStorageKey != "" {
			ep.ReadyShotCount++
		}
	}
	return model.DramaEpisodeDetail{Project: project, Episode: ep, Assets: assets, Shots: shots}, nil
}

func UpdateDramaEpisode(user model.AuthUser, episodeID string, input SaveDramaEpisodeInput) (model.DramaEpisode, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaEpisode{}, err
	}
	ep, ok, err := repository.GetDramaEpisode(user.OrganizationID, strings.TrimSpace(episodeID))
	if err != nil {
		return model.DramaEpisode{}, err
	}
	if !ok {
		return model.DramaEpisode{}, safeMessageError{message: "分集不存在"}
	}
	if title := strings.TrimSpace(input.Title); title != "" {
		ep.Title = truncateAgentRunes(title, 80)
	}
	if input.EpisodeNo != nil && *input.EpisodeNo > 0 {
		ep.EpisodeNo = *input.EpisodeNo
	}
	if input.Script != nil {
		ep.Script = *input.Script
	}
	if input.Summary != nil {
		ep.Summary = truncateAgentRunes(strings.TrimSpace(*input.Summary), 2000)
	}
	if input.BGMStorageKey != nil {
		ep.BGMStorageKey = strings.TrimSpace(*input.BGMStorageKey)
	}
	if input.BGMVolume != nil {
		ep.BGMVolume = min(max(*input.BGMVolume, 0), 1)
	}
	if input.Transition != nil {
		t := strings.ToLower(strings.TrimSpace(*input.Transition))
		if t != "fade" {
			t = "cut"
		}
		ep.Transition = t
	}
	ep.UpdatedAt = now()
	if err := repository.SaveDramaEpisode(ep, ep.UpdatedAt); err != nil {
		return model.DramaEpisode{}, err
	}
	return ep, nil
}

func DeleteDramaEpisode(user model.AuthUser, episodeID string) error {
	if err := RequireOrganizationWrite(user); err != nil {
		return err
	}
	return repository.DeleteDramaEpisode(user.OrganizationID, strings.TrimSpace(episodeID), now())
}

func CreateDramaShot(user model.AuthUser, episodeID string, input SaveDramaShotInput) (model.DramaShot, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaShot{}, err
	}
	ep, ok, err := repository.GetDramaEpisode(user.OrganizationID, strings.TrimSpace(episodeID))
	if err != nil {
		return model.DramaShot{}, err
	}
	if !ok {
		return model.DramaShot{}, safeMessageError{message: "分集不存在"}
	}
	existing, err := repository.ListDramaShots(user.OrganizationID, ep.ID)
	if err != nil {
		return model.DramaShot{}, err
	}
	nextOrder := len(existing) + 1
	timestamp := now()
	shot := model.DramaShot{
		ID:                newID("drs"),
		OrganizationID:    user.OrganizationID,
		ProjectID:         ep.ProjectID,
		EpisodeID:         ep.ID,
		SortOrder:         nextOrder,
		Title:             fmt.Sprintf("镜 %d", nextOrder),
		CharacterAssetIDs: []string{},
		PropAssetIDs:      []string{},
		DurationSec:       10,
		Subtitles:         []model.DramaSubtitleLine{},
		Status:            "pending",
		Takes:             []model.DramaShotTake{},
		CreatedAt:         timestamp,
		UpdatedAt:         timestamp,
	}
	applyDramaShotPatch(&shot, input)
	if err := repository.SaveDramaShot(shot, timestamp); err != nil {
		return model.DramaShot{}, err
	}
	return shot, nil
}

func UpdateDramaShot(user model.AuthUser, shotID string, input SaveDramaShotInput) (model.DramaShot, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaShot{}, err
	}
	shot, ok, err := repository.GetDramaShot(user.OrganizationID, strings.TrimSpace(shotID))
	if err != nil {
		return model.DramaShot{}, err
	}
	if !ok {
		return model.DramaShot{}, safeMessageError{message: "分镜不存在"}
	}
	applyDramaShotPatch(&shot, input)
	shot.UpdatedAt = now()
	if err := repository.SaveDramaShot(shot, shot.UpdatedAt); err != nil {
		return model.DramaShot{}, err
	}
	return shot, nil
}

func applyDramaShotPatch(shot *model.DramaShot, input SaveDramaShotInput) {
	if input.Title != nil {
		shot.Title = truncateAgentRunes(strings.TrimSpace(*input.Title), 80)
	}
	if input.SceneAssetID != nil {
		shot.SceneAssetID = strings.TrimSpace(*input.SceneAssetID)
	}
	if input.CharacterAssetIDs != nil {
		shot.CharacterAssetIDs = compactNonEmptyIDs(*input.CharacterAssetIDs)
	}
	if input.PropAssetIDs != nil {
		shot.PropAssetIDs = compactNonEmptyIDs(*input.PropAssetIDs)
	}
	if input.SpeakerAssetID != nil {
		shot.SpeakerAssetID = strings.TrimSpace(*input.SpeakerAssetID)
	}
	if input.DialogueMode != nil {
		dm := strings.ToLower(strings.TrimSpace(*input.DialogueMode))
		if dm != "voiceover" && dm != "onscreen" {
			dm = ""
		}
		shot.DialogueMode = dm
	}
	if input.ContinueFromPrev != nil {
		shot.ContinueFromPrev = *input.ContinueFromPrev
	}
	if input.DurationSec != nil && *input.DurationSec > 0 {
		shot.DurationSec = min(max(*input.DurationSec, 3), 30)
	}
	if input.CameraMove != nil {
		shot.CameraMove = truncateAgentRunes(strings.TrimSpace(*input.CameraMove), 120)
	}
	if input.LightingNote != nil {
		shot.LightingNote = truncateAgentRunes(strings.TrimSpace(*input.LightingNote), 240)
	}
	if input.KeyframePrompt != nil {
		shot.KeyframePrompt = truncateAgentRunes(strings.TrimSpace(*input.KeyframePrompt), 1500)
	}
	if input.VisualPrompt != nil {
		shot.VisualPrompt = truncateAgentRunes(strings.TrimSpace(*input.VisualPrompt), 4000)
	}
	if input.Dialogue != nil {
		shot.Dialogue = truncateAgentRunes(strings.TrimSpace(*input.Dialogue), 1000)
	}
	if input.AudioMode != nil {
		m := strings.ToLower(strings.TrimSpace(*input.AudioMode))
		if m != "native" && m != "tts" {
			m = ""
		}
		shot.AudioMode = m
	}
	if input.VideoModel != nil {
		shot.VideoModel = strings.TrimSpace(*input.VideoModel)
	}
	if input.KeyframeStorageKey != nil {
		shot.KeyframeStorageKey = strings.TrimSpace(*input.KeyframeStorageKey)
	}
	if input.AudioStorageKey != nil {
		shot.AudioStorageKey = strings.TrimSpace(*input.AudioStorageKey)
	}
	if input.ClearTrim {
		shot.TrimStartSec = nil
		shot.TrimEndSec = nil
	} else {
		if input.TrimStartSec != nil {
			v := max(0.0, *input.TrimStartSec)
			shot.TrimStartSec = &v
		}
		if input.TrimEndSec != nil {
			v := max(0.0, *input.TrimEndSec)
			shot.TrimEndSec = &v
		}
	}
	if input.Subtitles != nil {
		lines := make([]model.DramaSubtitleLine, 0, min(len(*input.Subtitles), 12))
		for _, line := range *input.Subtitles {
			text := strings.TrimSpace(line.Text)
			if text == "" {
				continue
			}
			lines = append(lines, model.DramaSubtitleLine{
				Text:     truncateAgentRunes(text, 80),
				StartSec: max(0, line.StartSec),
				EndSec:   max(line.StartSec+0.2, line.EndSec),
			})
			if len(lines) >= 12 {
				break
			}
		}
		shot.Subtitles = lines
	}
	if input.Locked != nil {
		shot.Locked = *input.Locked
	}
}

func DeleteDramaShot(user model.AuthUser, shotID string) error {
	if err := RequireOrganizationWrite(user); err != nil {
		return err
	}
	return repository.DeleteDramaShot(user.OrganizationID, strings.TrimSpace(shotID), now())
}

func ReorderDramaShots(user model.AuthUser, episodeID string, shotIDs []string) ([]model.DramaShot, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return nil, err
	}
	if err := repository.ReorderDramaShots(user.OrganizationID, strings.TrimSpace(episodeID), shotIDs, now()); err != nil {
		return nil, err
	}
	return repository.ListDramaShots(user.OrganizationID, strings.TrimSpace(episodeID))
}

func SelectDramaShotTake(user model.AuthUser, shotID, takeID string) (model.DramaShot, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaShot{}, err
	}
	shot, ok, err := repository.GetDramaShot(user.OrganizationID, strings.TrimSpace(shotID))
	if err != nil {
		return model.DramaShot{}, err
	}
	if !ok {
		return model.DramaShot{}, safeMessageError{message: "分镜不存在"}
	}
	var chosen *model.DramaShotTake
	for i := range shot.Takes {
		if shot.Takes[i].ID == strings.TrimSpace(takeID) && shot.Takes[i].Status == "success" && shot.Takes[i].StorageKey != "" {
			chosen = &shot.Takes[i]
			break
		}
	}
	if chosen == nil {
		return model.DramaShot{}, safeMessageError{message: "未找到可选的候选版本"}
	}
	switch chosen.Kind {
	case "keyframe":
		shot.KeyframeStorageKey = chosen.StorageKey
	case "audio":
		shot.AudioStorageKey = chosen.StorageKey
		shot.AudioDurationMS = chosen.DurationMS
	default:
		shot.SelectedTakeID = chosen.ID
		shot.VideoStorageKey = chosen.StorageKey
		shot.VideoDurationMS = chosen.DurationMS
		shot.Status = "ready"
		shot.ErrorMessage = ""
		if chosen.InspectVerdict != "" {
			shot.InspectVerdict = chosen.InspectVerdict
			shot.InspectSummary = chosen.InspectSummary
		}
	}
	shot.UpdatedAt = now()
	if err := repository.SaveDramaShot(shot, shot.UpdatedAt); err != nil {
		return model.DramaShot{}, err
	}
	return shot, nil
}

const (
	dramaImageAttemptTimeout     = 4 * time.Minute
	dramaVideoAttemptTimeout     = 15 * time.Minute
	dramaActiveReconcileInterval = 5 * time.Second
)

var (
	errDramaStepTimeout = errors.New("drama media attempt timeout")
	dramaActiveJobs     sync.Map // key ("asset:"+id | "kf:"+id | "vid:"+id) -> requestID
	dramaTaskReconciles sync.Map // generation task ID -> struct{}
	dramaParseInFlight  sync.Map // episodeID -> struct{}
)

func beginDramaActiveJob(key, requestID string) func() {
	dramaActiveJobs.Store(key, requestID)
	return func() {
		dramaActiveJobs.CompareAndDelete(key, requestID)
	}
}

func isDramaActiveJob(key string) bool {
	_, ok := dramaActiveJobs.Load(key)
	return ok
}

func triggerDramaTaskReconcileAsync(taskID string) {
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return
	}
	if _, loaded := dramaTaskReconciles.LoadOrStore(taskID, struct{}{}); loaded {
		return
	}
	go func() {
		defer dramaTaskReconciles.Delete(taskID)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		ReconcileRunningGenerationTaskNow(ctx, taskID)
	}()
}

// runDramaMediaGeneration 复用与画布 Agent 完全一致的进程内 /api/v1 生成主路径、幂等键、扣费归档与终态订阅；
// 对视频和自定义协议任务主动每 5 秒触发一次带租约对账，避免苦等 60 秒维护轮询导致「视频生成好了还在转圈」；
// 同时增加单步超时保护：内置号池任务超时后自动向号池中止并退还算力（若刚好完成则直接接收成果）。
func runDramaMediaGeneration(ctx context.Context, user model.AuthUser, requestID string, spec agentMediaSpec) (string, []string, error) {
	if AgentAIRequester == nil {
		return "", nil, safeMessageError{message: "生成服务尚未初始化"}
	}
	stepTimeout := dramaImageAttemptTimeout
	if spec.Media.Type == "video" {
		stepTimeout = dramaVideoAttemptTimeout
	}
	stepCtx, cancelStep := context.WithTimeout(ctx, stepTimeout)
	defer cancelStep()

	_, responded, err := repository.GetGenerationTaskByRequest(user.OrganizationID, user.ID, requestID)
	if err != nil {
		return "", nil, err
	}
	var response <-chan []byte
	if !responded {
		body, contentType, err := spec.body(stepCtx, user.OrganizationID)
		if err != nil {
			return "", nil, err
		}
		response = requestAgentAI(stepCtx, user, spec.Path, contentType, requestID, body)
	}
	taskNotify, unsubscribeTask := subscribeGenerationTask(requestID)
	defer unsubscribeTask()
	ticker := time.NewTicker(agentGenerationPollInterval)
	defer ticker.Stop()
	message := ""
	var lastReconcile time.Time
	for {
		task, exists, err := repository.GetGenerationTaskByRequest(user.OrganizationID, user.ID, requestID)
		if err != nil {
			return "", nil, err
		}
		switch {
		case exists && task.Status == model.GenerationTaskStatusSuccess:
			if len(task.StorageKeys) == 0 {
				return task.ID, nil, safeMessageError{message: "生成结果未能保存到工作区"}
			}
			return task.ID, task.StorageKeys, nil
		case exists && task.Status == model.GenerationTaskStatusFailed:
			return task.ID, nil, safeMessageError{message: firstPricingNonEmpty(task.ErrorMessage, message, "生成失败")}
		case !exists && responded:
			return "", nil, safeMessageError{message: firstPricingNonEmpty(message, "生成请求失败")}
		case exists && task.Status == model.GenerationTaskStatusRunning &&
			(task.ProtocolSnapshot != nil || (task.Modality == "video" && task.UpstreamTaskID != "")) &&
			time.Since(lastReconcile) >= dramaActiveReconcileInterval:
			lastReconcile = time.Now()
			recCtx, cancelRec := context.WithTimeout(stepCtx, 3*time.Minute)
			reconciled := ReconcileRunningGenerationTaskNow(recCtx, task.ID)
			cancelRec()
			if reconciled {
				continue
			}
		}
		select {
		case <-ctx.Done():
			return "", nil, ctx.Err()
		case <-stepCtx.Done():
			// Step timed out (parent ctx still alive): try clean abandon on built-in pool task (or claim late result if just finished).
			if taskID, keys, recovered := settleTimedOutDramaTask(user.OrganizationID, user.ID, requestID, stepTimeout); recovered {
				return taskID, keys, nil
			}
			label := "图片"
			if spec.Media.Type == "video" {
				label = "视频"
			}
			return "", nil, fmt.Errorf("%w: %s生成超过 %d 分钟未返回", errDramaStepTimeout, label, int(stepTimeout/time.Minute))
		case body := <-response:
			message, responded, response = agentAIResponseError(body), true, nil
		case <-taskNotify:
		case <-ticker.C:
		}
	}
}

// settleTimedOutDramaTask 在单步超时时尝试清理内置号池僵尸任务并返还算力；若号池恰好已出图则直接归档返回，不浪费已扣算力。
func settleTimedOutDramaTask(organizationID, userID, requestID string, timeout time.Duration) (string, []string, bool) {
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	task, exists, err := repository.GetGenerationTaskByRequest(organizationID, userID, requestID)
	if err != nil || !exists {
		return "", nil, false
	}
	if task.Status == model.GenerationTaskStatusSuccess && len(task.StorageKeys) > 0 {
		return task.ID, task.StorageKeys, true
	}
	if task.Status != model.GenerationTaskStatusRunning || !IsBuiltinPoolTask(task) {
		return "", nil, false
	}
	backend := currentPoolTasks()
	if backend == nil {
		return "", nil, false
	}
	if task.Modality == "image" {
		abandoned, abandonErr := backend.AbandonImageTask(cleanupCtx, task.RequestID)
		if abandonErr == nil && stringField(abandoned, "status") == "completed" {
			deliverPoolImage(cleanupCtx, task, abandoned, poolImageFinalDeadline+time.Hour)
			if refreshed, ok, _ := repository.GetGenerationTaskByRequest(organizationID, userID, requestID); ok && refreshed.Status == model.GenerationTaskStatusSuccess && len(refreshed.StorageKeys) > 0 {
				return refreshed.ID, refreshed.StorageKeys, true
			}
		}
		if abandonErr == nil || isPoolTaskNotFound(abandonErr) {
			finishPoolTask(task, model.GenerationTaskStatusFailed, fmt.Sprintf("漫剧单步生图超过 %d 分钟未完成，已自动中止并返还算力", int(timeout/time.Minute)))
		}
		return "", nil, false
	}
	if task.Modality == "video" && task.UpstreamTaskID != "" {
		if _, abandonErr := backend.AbandonVideoJob(cleanupCtx, task.UpstreamTaskID); abandonErr == nil || isPoolTaskNotFound(abandonErr) {
			if settled, _ := reconcileRunningVideoTask(cleanupCtx, task); settled {
				if refreshed, ok, _ := repository.GetGenerationTaskByRequest(organizationID, userID, requestID); ok && refreshed.Status == model.GenerationTaskStatusSuccess && len(refreshed.StorageKeys) > 0 {
					return refreshed.ID, refreshed.StorageKeys, true
				}
			}
			finishPoolTask(task, model.GenerationTaskStatusFailed, fmt.Sprintf("漫剧单镜视频超过 %d 分钟未完成，已自动中止并返还算力", int(timeout/time.Minute)))
		}
	}
	return "", nil, false
}

func buildDramaImageSpec(settings model.PublicSetting, imageModel, prompt, aspectRatio string, refStorageKeys []string) (agentMediaSpec, error) {
	modelID := strings.TrimSpace(imageModel)
	if modelID == "" {
		return agentMediaSpec{}, safeMessageError{message: "请先在剧目设置或模型配置中选择图片模型"}
	}
	def, known := agentModelDefinition(settings.ModelChannel.Models, modelID)
	files := make([]agentMediaFile, 0, len(refStorageKeys))
	if len(refStorageKeys) > 0 && (!known || slices.Contains(def.Operations, "edit")) {
		limit := len(refStorageKeys)
		if known && def.MaxReferenceImages > 0 && limit > def.MaxReferenceImages {
			limit = def.MaxReferenceImages
		}
		for _, key := range refStorageKeys[:limit] {
			files = append(files, agentMediaFile{Field: "image", StorageKey: key, Limit: agentReferenceImageBytes})
		}
	}
	ratio := aspectRatio
	if known && len(def.AspectRatios) > 0 {
		ratio = agentSnapImageSize(ratio, def.AspectRatios)
	}
	size, err := agentImageRequestSize(ratio)
	if err != nil {
		size = ""
	}
	reqPrompt, path := prompt, "/images/generations"
	if len(files) > 0 {
		labels := make([]string, len(files))
		for i := range files {
			labels[i] = fmt.Sprintf("图片%d", i+1)
		}
		reqPrompt = "参考图片编号：" + strings.Join(labels, "、") + "。请按这些编号理解提示词中的图片引用。\n\n" + prompt
		path = "/images/edits"
	}
	if sys := strings.TrimSpace(settings.ModelChannel.SystemPrompt); sys != "" {
		reqPrompt = sys + "\n\n" + reqPrompt
	}
	fields := map[string]string{
		"model":           modelID,
		"prompt":          reqPrompt,
		"response_format": "b64_json",
		"output_format":   "png",
	}
	if size != "" {
		fields["size"] = size
	}
	return agentMediaSpec{
		Path:   path,
		Fields: fields,
		Count:  1,
		Files:  files,
		Media:  agentMediaPresentation{Type: "image", Model: modelID},
	}, nil
}

// StartManualDramaAssetImage 异步启动单张设定定妆图生成，立即返回 generating 状态，避免长耗时被代理超时中断。
func StartManualDramaAssetImage(user model.AuthUser, assetID string) (model.DramaAsset, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaAsset{}, err
	}
	asset, ok, err := repository.GetDramaAsset(user.OrganizationID, strings.TrimSpace(assetID))
	if err != nil || !ok {
		return model.DramaAsset{}, safeMessageError{message: "设定资产不存在"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, asset.ProjectID)
	if err != nil || !ok {
		return model.DramaAsset{}, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return model.DramaAsset{}, err
	}
	if strings.TrimSpace(models.ImageModel) == "" {
		return model.DramaAsset{}, safeMessageError{message: "请先在剧目设置或模型配置中选择图片模型"}
	}
	requestID := "drama-asset:" + asset.ID + ":" + newID("a")
	asset.Status = "generating"
	asset.ActiveRequestID = requestID
	asset.ErrorMessage = ""
	asset.UpdatedAt = now()
	if err := repository.SaveDramaAsset(asset, asset.UpdatedAt); err != nil {
		return model.DramaAsset{}, err
	}
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), dramaImageAttemptTimeout+time.Minute)
		defer cancel()
		_, _ = GenerateDramaAssetImage(bgCtx, user, asset.ID, requestID)
	}()
	return asset, nil
}

func GenerateDramaAssetImage(ctx context.Context, user model.AuthUser, assetID string, requestID string) (model.DramaAsset, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaAsset{}, err
	}
	asset, ok, err := repository.GetDramaAsset(user.OrganizationID, strings.TrimSpace(assetID))
	if err != nil {
		return model.DramaAsset{}, err
	}
	if !ok {
		return model.DramaAsset{}, safeMessageError{message: "设定资产不存在"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, asset.ProjectID)
	if err != nil || !ok {
		return model.DramaAsset{}, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return model.DramaAsset{}, err
	}
	if strings.TrimSpace(requestID) == "" {
		requestID = "drama-asset:" + asset.ID + ":" + newID("a")
	}
	defer beginDramaActiveJob("asset:"+asset.ID, requestID)()
	asset.Status = "generating"
	asset.ActiveRequestID = requestID
	asset.ErrorMessage = ""
	asset.UpdatedAt = now()
	_ = repository.SaveDramaAsset(asset, asset.UpdatedAt)

	ratio := project.AspectRatio
	if asset.Kind == model.DramaAssetKindCharacter {
		ratio = "3:4"
	} else if asset.Kind == model.DramaAssetKindProp {
		ratio = "1:1"
	}
	prompt := compileDramaAssetImagePrompt(project, asset)
	spec, err := buildDramaImageSpec(models.Settings, models.ImageModel, prompt, ratio, nil)
	if err != nil {
		asset.Status = "failed"
		asset.ActiveRequestID = ""
		asset.ErrorMessage = dramaErrMessage(err)
		asset.UpdatedAt = now()
		_ = repository.SaveDramaAsset(asset, asset.UpdatedAt)
		return asset, err
	}
	_, keys, err := runDramaMediaGeneration(ctx, user, requestID, spec)
	if latest, ok, _ := repository.GetDramaAsset(user.OrganizationID, asset.ID); ok {
		if latest.ActiveRequestID != "" && latest.ActiveRequestID != requestID {
			return latest, err
		}
		asset = latest
	}
	if err != nil {
		asset.Status = "failed"
		asset.ActiveRequestID = ""
		asset.ErrorMessage = dramaErrMessage(err)
		asset.UpdatedAt = now()
		_ = repository.SaveDramaAsset(asset, asset.UpdatedAt)
		return asset, err
	}
	return finalizeDramaAssetImage(asset, keys[0])
}

func finalizeDramaAssetImage(asset model.DramaAsset, storageKey string) (model.DramaAsset, error) {
	asset.ImageStorageKey = storageKey
	asset.Status = "ready"
	asset.ActiveRequestID = ""
	asset.ErrorMessage = ""
	asset.UpdatedAt = now()
	if err := repository.SaveDramaAsset(asset, asset.UpdatedAt); err != nil {
		return asset, err
	}
	return asset, nil
}

func generateDramaTTSAudio(ctx context.Context, user model.AuthUser, audioModel, voice, instructions, text, requestID string) (string, int, error) {
	if AgentAIRequester == nil {
		return "", 0, safeMessageError{message: "音频服务尚未初始化"}
	}
	modelID := strings.TrimSpace(audioModel)
	if modelID == "" {
		return "", 0, safeMessageError{message: "当前未配置可用的音频/配音模型，请先在「模型配置」中配置"}
	}
	cleanText := cleanDramaDialogueText(text)
	if cleanText == "" {
		return "", 0, safeMessageError{message: "配音台词为空"}
	}
	payload := map[string]any{
		"model":           modelID,
		"input":           cleanText,
		"voice":           firstPricingNonEmpty(strings.TrimSpace(voice), "alloy"),
		"response_format": "mp3",
		"speed":           1.0,
	}
	if strings.TrimSpace(instructions) != "" {
		payload["instructions"] = strings.TrimSpace(instructions)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", 0, err
	}
	select {
	case <-ctx.Done():
		return "", 0, ctx.Err()
	case resp := <-requestAgentAI(ctx, user, "/audio/speech", "application/json", requestID, body):
		if len(resp) == 0 {
			return "", 0, safeMessageError{message: "音频生成无响应，请重试"}
		}
		if errMsg := agentAudioErrorMessage(resp); errMsg != "" {
			return "", 0, safeMessageError{message: errMsg}
		}
		file, err := ArchiveGeneratedFile(ctx, user, "drama-audio-"+newID("da"), "audio", 0, "audio/mpeg", int64(len(resp)), bytes.NewReader(resp))
		if err != nil {
			return "", 0, err
		}
		durationMS := 0
		if src, srcErr := agentMediaReadableSource(user.OrganizationID, file.StorageKey); srcErr == nil {
			if info, probeErr := probeFFmpegMedia(ctx, src); probeErr == nil && info.duration > 0 {
				durationMS = int(math.Round(info.duration * 1000))
			}
		}
		return file.StorageKey, durationMS, nil
	}
}

func GenerateDramaAssetVoiceSample(ctx context.Context, user model.AuthUser, assetID string) (model.DramaAsset, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaAsset{}, err
	}
	asset, ok, err := repository.GetDramaAsset(user.OrganizationID, strings.TrimSpace(assetID))
	if err != nil || !ok {
		return model.DramaAsset{}, safeMessageError{message: "设定资产不存在"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, asset.ProjectID)
	if err != nil || !ok {
		return model.DramaAsset{}, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return model.DramaAsset{}, err
	}
	sampleText := fmt.Sprintf("我是%s，接下来的每一步，都不会再有人能拦住我。", asset.Name)
	storageKey, _, err := generateDramaTTSAudio(ctx, user, models.AudioModel, firstPricingNonEmpty(asset.VoiceID, models.AudioVoice), asset.VoiceInstructions, sampleText, "drama-voice:"+asset.ID+":"+newID("v"))
	if err != nil {
		return asset, err
	}
	asset.RefAudioStorageKey = storageKey
	asset.UpdatedAt = now()
	if err := repository.SaveDramaAsset(asset, asset.UpdatedAt); err != nil {
		return asset, err
	}
	return asset, nil
}

// StartManualDramaShotKeyframe 异步启动单镜首帧图生成，立即返回 keyframe_running，避免代理超时截断。
func StartManualDramaShotKeyframe(user model.AuthUser, shotID string) (model.DramaShot, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaShot{}, err
	}
	shot, ok, err := repository.GetDramaShot(user.OrganizationID, strings.TrimSpace(shotID))
	if err != nil || !ok {
		return model.DramaShot{}, safeMessageError{message: "分镜不存在"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, shot.ProjectID)
	if err != nil || !ok {
		return model.DramaShot{}, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return model.DramaShot{}, err
	}
	if strings.TrimSpace(models.ImageModel) == "" {
		return model.DramaShot{}, safeMessageError{message: "请先在剧目设置或模型配置中选择图片模型"}
	}
	requestID := "drama-kf:" + shot.ID + ":" + newID("k")
	shot.Status = "keyframe_running"
	shot.ActiveRequestID = requestID
	shot.ErrorMessage = ""
	shot.UpdatedAt = now()
	if err := repository.SaveDramaShot(shot, shot.UpdatedAt); err != nil {
		return model.DramaShot{}, err
	}
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), dramaImageAttemptTimeout+time.Minute)
		defer cancel()
		_, _ = GenerateDramaShotKeyframe(bgCtx, user, shot.ID, "manual", requestID)
	}()
	return shot, nil
}

func GenerateDramaShotKeyframe(ctx context.Context, user model.AuthUser, shotID, source, requestID string) (model.DramaShot, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaShot{}, err
	}
	shot, ok, err := repository.GetDramaShot(user.OrganizationID, strings.TrimSpace(shotID))
	if err != nil || !ok {
		return model.DramaShot{}, safeMessageError{message: "分镜不存在"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, shot.ProjectID)
	if err != nil || !ok {
		return model.DramaShot{}, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return model.DramaShot{}, err
	}
	assetsMap, err := loadDramaAssetsMap(user.OrganizationID, project.ID)
	if err != nil {
		return model.DramaShot{}, err
	}
	if strings.TrimSpace(requestID) == "" {
		requestID = "drama-kf:" + shot.ID + ":" + newID("k")
	}
	defer beginDramaActiveJob("kf:"+shot.ID, requestID)()
	shot.Status = "keyframe_running"
	shot.ActiveRequestID = requestID
	shot.ErrorMessage = ""
	shot.UpdatedAt = now()
	_ = repository.SaveDramaShot(shot, shot.UpdatedAt)

	def, known := agentModelDefinition(models.Settings.ModelChannel.Models, models.ImageModel)
	maxRefs := 4
	if known && def.MaxReferenceImages > 0 {
		maxRefs = def.MaxReferenceImages
	}
	refs := collectDramaShotImageRefs(shot, assetsMap, false, maxRefs)
	refKeys := make([]string, len(refs))
	for i, r := range refs {
		refKeys[i] = r.StorageKey
	}
	prompt := compileDramaKeyframePrompt(project, shot, assetsMap, refs)
	spec, err := buildDramaImageSpec(models.Settings, models.ImageModel, prompt, project.AspectRatio, refKeys)
	if err != nil {
		shot.Status = "failed"
		shot.ActiveRequestID = ""
		shot.ErrorMessage = dramaErrMessage(err)
		shot.UpdatedAt = now()
		_ = repository.SaveDramaShot(shot, shot.UpdatedAt)
		return shot, err
	}
	taskID, keys, err := runDramaMediaGeneration(ctx, user, requestID, spec)
	if latest, ok, _ := repository.GetDramaShot(user.OrganizationID, shot.ID); ok {
		if latest.ActiveRequestID != "" && latest.ActiveRequestID != requestID {
			return latest, err
		}
		shot = latest
	}
	if err != nil {
		shot.Status = "failed"
		shot.ActiveRequestID = ""
		shot.ErrorMessage = dramaErrMessage(err)
		shot.UpdatedAt = now()
		_ = repository.SaveDramaShot(shot, shot.UpdatedAt)
		return shot, err
	}
	return finalizeDramaShotKeyframe(user.OrganizationID, shot, models.ImageModel, prompt, source, taskID, keys[0])
}

func finalizeDramaShotKeyframe(organizationID string, shot model.DramaShot, imageModel, prompt, source, taskID, storageKey string) (model.DramaShot, error) {
	timestamp := now()
	shot.KeyframeStorageKey = storageKey
	if shot.VideoStorageKey != "" {
		shot.Status = "ready"
	} else {
		shot.Status = "pending"
	}
	shot.ActiveRequestID = ""
	shot.ErrorMessage = ""
	shot.UpdatedAt = timestamp
	if taskID != "" {
		for _, existing := range shot.Takes {
			if existing.Kind == "keyframe" && existing.GenerationTaskID == taskID {
				_ = repository.SaveDramaShot(shot, timestamp)
				refreshed, _, _ := repository.GetDramaShot(organizationID, shot.ID)
				return refreshed, nil
			}
		}
	}
	take := model.DramaShotTake{
		ID:               newID("drt"),
		OrganizationID:   organizationID,
		ProjectID:        shot.ProjectID,
		EpisodeID:        shot.EpisodeID,
		ShotID:           shot.ID,
		Kind:             "keyframe",
		Model:            imageModel,
		CompiledPrompt:   prompt,
		StorageKey:       storageKey,
		GenerationTaskID: taskID,
		Status:           "success",
		Source:           firstPricingNonEmpty(source, "manual"),
		CreatedAt:        timestamp,
	}
	if err := repository.SaveDramaShotTake(take, &shot, timestamp); err != nil {
		return shot, err
	}
	refreshed, _, _ := repository.GetDramaShot(organizationID, shot.ID)
	return refreshed, nil
}

func GenerateDramaShotAudio(ctx context.Context, user model.AuthUser, shotID, source, requestID string) (model.DramaShot, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaShot{}, err
	}
	shot, ok, err := repository.GetDramaShot(user.OrganizationID, strings.TrimSpace(shotID))
	if err != nil || !ok {
		return model.DramaShot{}, safeMessageError{message: "分镜不存在"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, shot.ProjectID)
	if err != nil || !ok {
		return model.DramaShot{}, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return model.DramaShot{}, err
	}
	assetsMap, err := loadDramaAssetsMap(user.OrganizationID, project.ID)
	if err != nil {
		return model.DramaShot{}, err
	}
	voice := models.AudioVoice
	instructions := ""
	if sp, ok := assetsMap[shot.SpeakerAssetID]; ok {
		voice = firstPricingNonEmpty(sp.VoiceID, voice)
		instructions = sp.VoiceInstructions
	} else if len(shot.CharacterAssetIDs) > 0 {
		if sp, ok := assetsMap[shot.CharacterAssetIDs[0]]; ok {
			voice = firstPricingNonEmpty(sp.VoiceID, voice)
			instructions = sp.VoiceInstructions
		}
	}
	if strings.TrimSpace(requestID) == "" {
		requestID = "drama-tts:" + shot.ID + ":" + newID("t")
	}
	storageKey, durMS, err := generateDramaTTSAudio(ctx, user, models.AudioModel, voice, instructions, shot.Dialogue, requestID)
	if err != nil {
		return shot, err
	}
	timestamp := now()
	shot.AudioStorageKey = storageKey
	shot.AudioDurationMS = durMS
	if len(shot.Subtitles) == 0 && cleanDramaDialogueText(shot.Dialogue) != "" && durMS > 0 {
		shot.Subtitles = buildDramaShotSubtitles(shot.Dialogue, float64(durMS)/1000.0, nil)
	}
	shot.UpdatedAt = timestamp
	take := model.DramaShotTake{
		ID:             newID("drt"),
		OrganizationID: user.OrganizationID,
		ProjectID:      shot.ProjectID,
		EpisodeID:      shot.EpisodeID,
		ShotID:         shot.ID,
		Kind:           "audio",
		Model:          models.AudioModel,
		CompiledPrompt: cleanDramaDialogueText(shot.Dialogue),
		StorageKey:     storageKey,
		DurationMS:     durMS,
		Status:         "success",
		Source:         firstPricingNonEmpty(source, "manual"),
		CreatedAt:      timestamp,
	}
	if err := repository.SaveDramaShotTake(take, &shot, timestamp); err != nil {
		return shot, err
	}
	refreshed, _, _ := repository.GetDramaShot(user.OrganizationID, shot.ID)
	return refreshed, nil
}

// StartManualDramaShotVideo 异步启动单镜视频拍摄，立即返回 video_running 状态；
// 视频拍摄完全在服务端后台完成（不依赖浏览器连接），彻底杜绝 Cloudflare 100 秒代理超时断连导致视频孤儿化。
func StartManualDramaShotVideo(user model.AuthUser, shotID string) (model.DramaShot, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaShot{}, err
	}
	shot, ok, err := repository.GetDramaShot(user.OrganizationID, strings.TrimSpace(shotID))
	if err != nil || !ok {
		return model.DramaShot{}, safeMessageError{message: "分镜不存在"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, shot.ProjectID)
	if err != nil || !ok {
		return model.DramaShot{}, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return model.DramaShot{}, err
	}
	videoModel := firstPricingNonEmpty(strings.TrimSpace(shot.VideoModel), models.VideoModel)
	if videoModel == "" {
		return shot, safeMessageError{message: "请先在剧目设置或模型配置中选择视频模型"}
	}
	requestID := "drama-vid:" + shot.ID + ":" + newID("v")
	shot.Status = "video_running"
	shot.ActiveRequestID = requestID
	shot.ErrorMessage = ""
	shot.UpdatedAt = now()
	if err := repository.SaveDramaShot(shot, shot.UpdatedAt); err != nil {
		return model.DramaShot{}, err
	}
	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), dramaVideoAttemptTimeout+2*time.Minute)
		defer cancel()
		_, _ = GenerateDramaShotVideo(bgCtx, user, shot.ID, "manual", requestID, "")
	}()
	return shot, nil
}

func GenerateDramaShotVideo(ctx context.Context, user model.AuthUser, shotID, source, requestID, overridePrompt string) (model.DramaShot, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaShot{}, err
	}
	shot, ok, err := repository.GetDramaShot(user.OrganizationID, strings.TrimSpace(shotID))
	if err != nil || !ok {
		return model.DramaShot{}, safeMessageError{message: "分镜不存在"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, shot.ProjectID)
	if err != nil || !ok {
		return model.DramaShot{}, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return model.DramaShot{}, err
	}
	videoModel := firstPricingNonEmpty(strings.TrimSpace(shot.VideoModel), models.VideoModel)
	if videoModel == "" {
		return shot, safeMessageError{message: "请先在剧目设置或模型配置中选择视频模型"}
	}
	assetsMap, err := loadDramaAssetsMap(user.OrganizationID, project.ID)
	if err != nil {
		return shot, err
	}
	if strings.TrimSpace(requestID) == "" {
		requestID = "drama-vid:" + shot.ID + ":" + newID("v")
	}
	defer beginDramaActiveJob("vid:"+shot.ID, requestID)()

	// If continueFromPrev is enabled and previous shot already has a video, extract its real tail frame as keyframe!
	if shot.ContinueFromPrev && shot.KeyframeStorageKey == "" {
		if epShots, listErr := repository.ListDramaShots(user.OrganizationID, shot.EpisodeID); listErr == nil {
			for i := range epShots {
				if epShots[i].ID == shot.ID && i > 0 && epShots[i-1].VideoStorageKey != "" {
					if extracted, extErr := ExtractCanvasVideoFrame(ctx, user, "drama-tail-"+shot.ID, epShots[i-1].VideoStorageKey, "last", nil); extErr == nil && extracted != nil && extracted.StorageKey != "" {
						shot.KeyframeStorageKey = extracted.StorageKey
					}
					break
				}
			}
		}
	}

	shot.Status = "video_running"
	shot.ActiveRequestID = requestID
	shot.ErrorMessage = ""
	shot.UpdatedAt = now()
	_ = repository.SaveDramaShot(shot, shot.UpdatedAt)

	def, known := agentModelDefinition(models.Settings.ModelChannel.Models, videoModel)
	maxImg := 4
	if known && def.MaxReferenceImages >= 0 {
		maxImg = def.MaxReferenceImages
	}
	imgRefs := collectDramaShotImageRefs(shot, assetsMap, true, maxImg)

	audioMode := firstPricingNonEmpty(shot.AudioMode, project.VoiceMode, "native")
	generateAudio := audioMode == "native" && (!known || def.SupportsAudioOutput)

	// Attach speaker reference audio for Seedance 2.0 native voice locking if supported!
	audioRefs := []dramaRefEntry{}
	if generateAudio && known && def.MaxReferenceAudios > 0 {
		speakerID := shot.SpeakerAssetID
		if speakerID == "" && len(shot.CharacterAssetIDs) > 0 {
			speakerID = shot.CharacterAssetIDs[0]
		}
		if sp, ok := assetsMap[speakerID]; ok && sp.RefAudioStorageKey != "" {
			audioRefs = append(audioRefs, dramaRefEntry{StorageKey: sp.RefAudioStorageKey, Role: "角色参考音色", Name: sp.Name})
		}
	}

	ratio := firstPricingNonEmpty(project.AspectRatio, "9:16")
	if len(def.AspectRatios) > 0 {
		ratio = agentSupportedValue(def.AspectRatios, agentVideoRatio(ratio))
	}
	resolution := firstPricingNonEmpty(project.Resolution, "720p")
	if len(def.ResolutionTiers) > 0 {
		resolution = agentSupportedValue(def.ResolutionTiers, agentVideoResolution(resolution))
	}
	seconds := dramaSnapDuration(def, shot.DurationSec)

	compiledPrompt := strings.TrimSpace(overridePrompt)
	if compiledPrompt == "" {
		compiledPrompt = compileDramaVideoPrompt(project, shot, videoModel, assetsMap, imgRefs, audioRefs, seconds, generateAudio)
	}

	files := make([]agentMediaFile, 0, len(imgRefs)+len(audioRefs))
	if def.ReferenceMode == "mixed" && len(imgRefs) > 0 && shot.KeyframeStorageKey != "" && imgRefs[0].StorageKey == shot.KeyframeStorageKey {
		// Kling 4.0 mixed mode: keyframe goes to keyframes, character/scene mothers go to input_reference
		files = append(files, agentMediaFile{Field: "keyframes", StorageKey: imgRefs[0].StorageKey, Limit: agentReferenceImageBytes})
		for _, r := range imgRefs[1:] {
			files = append(files, agentMediaFile{Field: "input_reference", StorageKey: r.StorageKey, Limit: agentReferenceImageBytes})
		}
	} else {
		for _, r := range imgRefs {
			files = append(files, agentMediaFile{Field: "input_reference", StorageKey: r.StorageKey, Limit: agentReferenceImageBytes})
		}
	}
	for _, r := range audioRefs {
		files = append(files, agentMediaFile{Field: "reference_audios", StorageKey: r.StorageKey, Limit: agentReferenceAudioBytes})
	}

	spec := agentMediaSpec{
		Path: "/videos",
		Fields: map[string]string{
			"model":          videoModel,
			"prompt":         compiledPrompt,
			"seconds":        strconv.Itoa(seconds),
			"resolution":     resolution,
			"size":           agentVideoOutputSize(resolution, ratio),
			"generate_audio": strconv.FormatBool(generateAudio),
		},
		Count: 1,
		Files: files,
		Media: agentMediaPresentation{Type: "video", Model: videoModel, Size: ratio, Resolution: resolution, Seconds: seconds},
	}

	taskID, keys, err := runDramaMediaGeneration(ctx, user, requestID, spec)
	if latest, ok, _ := repository.GetDramaShot(user.OrganizationID, shot.ID); ok {
		if latest.ActiveRequestID != "" && latest.ActiveRequestID != requestID {
			return latest, err
		}
		shot = latest
	}
	if err != nil {
		shot.Status = "failed"
		shot.ActiveRequestID = ""
		shot.ErrorMessage = dramaErrMessage(err)
		shot.UpdatedAt = now()
		_ = repository.SaveDramaShot(shot, shot.UpdatedAt)
		return shot, err
	}
	return finalizeDramaShotVideo(ctx, user.OrganizationID, shot, videoModel, compiledPrompt, source, taskID, keys[0], seconds)
}

func finalizeDramaShotVideo(ctx context.Context, organizationID string, shot model.DramaShot, videoModel, compiledPrompt, source, taskID, storageKey string, fallbackSec int) (model.DramaShot, error) {
	if fallbackSec <= 0 {
		fallbackSec = max(shot.DurationSec, 5)
	}
	durationMS := fallbackSec * 1000
	if src, srcErr := agentMediaReadableSource(organizationID, storageKey); srcErr == nil {
		probeCtx, cancelProbe := context.WithTimeout(ctx, 15*time.Second)
		if info, probeErr := probeFFmpegMedia(probeCtx, src); probeErr == nil && info.duration > 0 {
			durationMS = int(math.Round(info.duration * 1000))
		}
		cancelProbe()
	}
	timestamp := now()
	var existingTakeID string
	if taskID != "" {
		for _, existing := range shot.Takes {
			if existing.Kind == "video" && existing.GenerationTaskID == taskID {
				existingTakeID = existing.ID
				break
			}
		}
	}
	shot.VideoStorageKey = storageKey
	shot.VideoDurationMS = durationMS
	shot.TrimStartSec = nil
	shot.TrimEndSec = nil
	shot.Status = "ready"
	shot.ActiveRequestID = ""
	shot.ErrorMessage = ""
	if len(shot.Subtitles) == 0 && cleanDramaDialogueText(shot.Dialogue) != "" {
		shot.Subtitles = buildDramaShotSubtitles(shot.Dialogue, float64(durationMS)/1000.0, nil)
	}
	shot.UpdatedAt = timestamp
	if existingTakeID != "" {
		shot.SelectedTakeID = existingTakeID
		if err := repository.SaveDramaShot(shot, timestamp); err != nil {
			return shot, err
		}
		refreshed, _, _ := repository.GetDramaShot(organizationID, shot.ID)
		return refreshed, nil
	}
	take := model.DramaShotTake{
		ID:               newID("drt"),
		OrganizationID:   organizationID,
		ProjectID:        shot.ProjectID,
		EpisodeID:        shot.EpisodeID,
		ShotID:           shot.ID,
		Kind:             "video",
		Model:            videoModel,
		CompiledPrompt:   compiledPrompt,
		StorageKey:       storageKey,
		DurationMS:       durationMS,
		GenerationTaskID: taskID,
		Status:           "success",
		Source:           firstPricingNonEmpty(source, "manual"),
		CreatedAt:        timestamp,
	}
	shot.SelectedTakeID = take.ID
	if err := repository.SaveDramaShotTake(take, &shot, timestamp); err != nil {
		return shot, err
	}
	refreshed, _, _ := repository.GetDramaShot(organizationID, shot.ID)
	return refreshed, nil
}

// reconcileInFlightDramaState 在前端轮询或打开分集页时自动巡检处于 generating / keyframe_running / video_running
// 状态的设定与分镜：对正在运行的上游任务异步触发即时对账；对已完成归档或重启遗留的孤儿任务自动回填或释放，杜绝永久转圈。
func reconcileInFlightDramaState(user model.AuthUser, project model.DramaProject, ep model.DramaEpisode, assets []model.DramaAsset, shots []model.DramaShot) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for i := range assets {
		a := assets[i]
		if a.Status != "generating" {
			continue
		}
		active := isDramaActiveJob("asset:" + a.ID)
		task, found, err := repository.FindLatestDramaGenerationTask(user.OrganizationID, a.ActiveRequestID, "asset", a.ID)
		if err != nil {
			continue
		}
		if found && a.ActiveRequestID == "" && len(task.StorageKeys) > 0 && task.StorageKeys[0] == a.ImageStorageKey {
			found = false
		}
		switch {
		case found && task.Status == model.GenerationTaskStatusRunning:
			if task.ProtocolSnapshot != nil || IsBuiltinPoolTask(task) {
				triggerDramaTaskReconcileAsync(task.ID)
			}
		case found && task.Status == model.GenerationTaskStatusSuccess && len(task.StorageKeys) > 0 && !active:
			if updated, saveErr := finalizeDramaAssetImage(a, task.StorageKeys[0]); saveErr == nil {
				assets[i] = updated
			}
		case found && task.Status == model.GenerationTaskStatusFailed && !active && ep.Status != model.DramaEpisodeStatusRunning:
			a.Status = "failed"
			a.ActiveRequestID = ""
			a.ErrorMessage = firstPricingNonEmpty(task.ErrorMessage, "定妆图生成失败")
			a.UpdatedAt = now()
			if repository.SaveDramaAsset(a, a.UpdatedAt) == nil {
				assets[i] = a
			}
		case !found && !active && ep.Status != model.DramaEpisodeStatusRunning && dramaTimestampOlderThan(a.UpdatedAt, 2*time.Minute):
			if a.ImageStorageKey != "" {
				a.Status = "ready"
				a.ErrorMessage = ""
			} else {
				a.Status = "failed"
				a.ErrorMessage = "上次生成已中断，请重新点击生成"
			}
			a.ActiveRequestID = ""
			a.UpdatedAt = now()
			if repository.SaveDramaAsset(a, a.UpdatedAt) == nil {
				assets[i] = a
			}
		}
	}

	for i := range shots {
		s := shots[i]
		if s.Status == "failed" && s.VideoStorageKey == "" && !isDramaActiveJob("vid:"+s.ID) {
			if task, found, err := repository.FindLatestDramaGenerationTask(user.OrganizationID, s.ActiveRequestID, "vid", s.ID); err == nil && found && task.Status == model.GenerationTaskStatusSuccess && len(task.StorageKeys) > 0 && !dramaShotAlreadyAttachedTask(s, task) {
				if updated, saveErr := finalizeDramaShotVideo(ctx, user.OrganizationID, s, firstPricingNonEmpty(task.Model, s.VideoModel, project.VideoModel), "", "auto", task.ID, task.StorageKeys[0], s.DurationSec); saveErr == nil {
					shots[i] = updated
				}
			}
			continue
		}
		if s.Status != "keyframe_running" && s.Status != "video_running" {
			continue
		}
		kind := "vid"
		if s.Status == "keyframe_running" {
			kind = "kf"
		}
		active := isDramaActiveJob(kind + ":" + s.ID)
		task, found, err := repository.FindLatestDramaGenerationTask(user.OrganizationID, s.ActiveRequestID, kind, s.ID)
		if err != nil {
			continue
		}
		if found && s.ActiveRequestID == "" && dramaShotAlreadyAttachedTask(s, task) {
			found = false
		}
		switch {
		case found && task.Status == model.GenerationTaskStatusRunning:
			if task.ProtocolSnapshot != nil || (task.Modality == "video" && task.UpstreamTaskID != "") || IsBuiltinPoolTask(task) {
				triggerDramaTaskReconcileAsync(task.ID)
			}
		case found && task.Status == model.GenerationTaskStatusSuccess && len(task.StorageKeys) > 0 && !active:
			if kind == "kf" {
				if updated, saveErr := finalizeDramaShotKeyframe(user.OrganizationID, s, firstPricingNonEmpty(task.Model, project.ImageModel), "", "auto", task.ID, task.StorageKeys[0]); saveErr == nil {
					shots[i] = updated
				}
			} else {
				if updated, saveErr := finalizeDramaShotVideo(ctx, user.OrganizationID, s, firstPricingNonEmpty(task.Model, s.VideoModel, project.VideoModel), "", "auto", task.ID, task.StorageKeys[0], s.DurationSec); saveErr == nil {
					shots[i] = updated
				}
			}
		case found && task.Status == model.GenerationTaskStatusFailed && !active && ep.Status != model.DramaEpisodeStatusRunning:
			s.Status = "failed"
			s.ActiveRequestID = ""
			s.ErrorMessage = firstPricingNonEmpty(task.ErrorMessage, "生成失败")
			s.UpdatedAt = now()
			if repository.SaveDramaShot(s, s.UpdatedAt) == nil {
				shots[i] = s
			}
		case !found && !active && ep.Status != model.DramaEpisodeStatusRunning && dramaTimestampOlderThan(s.UpdatedAt, 2*time.Minute):
			if s.VideoStorageKey != "" {
				s.Status = "ready"
				s.ErrorMessage = ""
			} else {
				s.Status = "failed"
				s.ErrorMessage = "上次生成已中断，请重新点击生成"
			}
			s.ActiveRequestID = ""
			s.UpdatedAt = now()
			if repository.SaveDramaShot(s, s.UpdatedAt) == nil {
				shots[i] = s
			}
		}
	}
}

func dramaShotAlreadyAttachedTask(shot model.DramaShot, task model.GenerationTask) bool {
	for _, t := range shot.Takes {
		if t.GenerationTaskID != "" && t.GenerationTaskID == task.ID {
			return true
		}
	}
	if len(task.StorageKeys) > 0 {
		key := task.StorageKeys[0]
		if key != "" && (key == shot.VideoStorageKey || key == shot.KeyframeStorageKey) {
			return true
		}
	}
	return false
}

func dramaTimestampOlderThan(ts string, threshold time.Duration) bool {
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(ts))
	if err != nil {
		return false
	}
	return time.Since(parsed) >= threshold
}

// InspectDramaShot 抽取关键帧与音频发声区间，调用视觉模型质检并自动对时字幕与推荐裁切点。
func InspectDramaShot(ctx context.Context, user model.AuthUser, shotID string) (model.DramaShot, AgentToolInspection, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaShot{}, AgentToolInspection{}, err
	}
	shot, ok, err := repository.GetDramaShot(user.OrganizationID, strings.TrimSpace(shotID))
	if err != nil || !ok {
		return model.DramaShot{}, AgentToolInspection{}, safeMessageError{message: "分镜不存在"}
	}
	if shot.VideoStorageKey == "" {
		return shot, AgentToolInspection{}, safeMessageError{message: "该分镜尚未生成视频"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, shot.ProjectID)
	if err != nil || !ok {
		return shot, AgentToolInspection{}, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return shot, AgentToolInspection{}, err
	}
	shot.Status = "inspecting"
	shot.UpdatedAt = now()
	_ = repository.SaveDramaShot(shot, shot.UpdatedAt)

	// Extract frames & silencedetect speech segments
	source, duration, hasAudio, err := agentVideoSourceAndDuration(ctx, user.OrganizationID, shot.VideoStorageKey)
	if err != nil {
		shot.Status = "ready"
		shot.InspectStatus = "unavailable"
		shot.InspectSummary = "视频读取失败，已跳过自动质检"
		shot.UpdatedAt = now()
		_ = repository.SaveDramaShot(shot, shot.UpdatedAt)
		return shot, agentUnavailableInspection(shot.InspectSummary), nil
	}
	var speechSegments []string
	if hasAudio {
		speechSegments = agentVideoAudioSegments(ctx, source, duration)
	}
	speechRanges := parseDramaSpeechSegments(speechSegments, duration)
	if cleanDramaDialogueText(shot.Dialogue) != "" {
		audioMode := firstPricingNonEmpty(shot.AudioMode, project.VoiceMode, "native")
		if audioMode == "native" || shot.AudioStorageKey == "" {
			shot.Subtitles = buildDramaShotSubtitles(shot.Dialogue, duration, speechRanges)
		} else if shot.AudioDurationMS > 0 {
			shot.Subtitles = buildDramaShotSubtitles(shot.Dialogue, float64(shot.AudioDurationMS)/1000.0, nil)
		}
	}

	frames, _, audioNote, frameErr := agentVideoKeyFrames(ctx, user.OrganizationID, shot.VideoStorageKey)
	var inspection AgentToolInspection
	if frameErr != nil || models.VisionModel == "" {
		inspection = agentUnavailableInspection("已探测音频对时，当前未配置支持视觉看图的质检模型")
	} else {
		criteria := fmt.Sprintf("分镜标题：%s\n目标画面与动作：%s\n画风要求：%s", shot.Title, shot.VisualPrompt, project.StylePrompt)
		if strings.TrimSpace(shot.LightingNote) != "" {
			criteria += "\n时段光影锁定：" + strings.TrimSpace(shot.LightingNote)
		}
		if strings.TrimSpace(shot.DialogueMode) == "voiceover" || (shot.SpeakerAssetID != "" && !slices.Contains(shot.CharacterAssetIDs, shot.SpeakerAssetID)) {
			criteria += "\n画外音约束：本镜为画外音旁白，说话人不应违背剧情乱入画面。"
		}
		if cleanDramaDialogueText(shot.Dialogue) != "" {
			criteria += "\n台词/旁白：" + cleanDramaDialogueText(shot.Dialogue)
		}
		criteria += "\n额外硬伤排查：必须排查多格分屏/漫画拼图、非人动物被画成穿衣人形、错人乱入闪回、与锁定光影明显矛盾的昼夜跳变、以及张冠李戴的穿帮动作。"
		sourceDesc := fmt.Sprintf("按时间顺序提取的 %d 张视频关键帧（总时长约 %.1f 秒）", len(frames), duration)
		if audioNote != "" {
			sourceDesc += "；" + audioNote
		}
		dummyRun := model.AgentRun{ID: "drama-inspect-" + shot.ID, OrganizationID: user.OrganizationID, UserID: user.ID, Model: models.VisionModel}
		inspection = requestAgentVisualInspection(ctx, user, dummyRun, newID("ins"), criteria, sourceDesc, true, duration, frames)
		if inspection.Status == "unavailable" && models.VisionFallbackModel != "" && models.VisionFallbackModel != models.VisionModel {
			dummyRun.Model = models.VisionFallbackModel
			inspection = requestAgentVisualInspection(ctx, user, dummyRun, newID("ins"), criteria, sourceDesc, true, duration, frames)
		}
		if audioNote != "" && inspection.Status != "unavailable" {
			inspection.Summary = truncateAgentRunes(strings.TrimSpace(inspection.Summary)+"（"+audioNote+"）", 1000)
		}
	}

	shot.InspectStatus = inspection.Status
	shot.InspectVerdict = inspection.Verdict
	shot.InspectSummary = inspection.Summary
	if inspection.Status == "passed" && inspection.Verdict == "trim" && inspection.TrimStartSec != nil && inspection.TrimEndSec != nil {
		// Guard: never slice across detected active speech intervals!
		ts, te := *inspection.TrimStartSec, *inspection.TrimEndSec
		for _, r := range speechRanges {
			if ts > r.Start && ts < r.End {
				ts = max(0, r.Start-0.1)
			}
			if te > r.Start && te < r.End {
				te = min(duration, r.End+0.15)
			}
		}
		if te > ts+0.4 {
			shot.TrimStartSec = &ts
			shot.TrimEndSec = &te
		}
	}
	shot.Status = "ready"
	shot.VideoDurationMS = int(math.Round(duration * 1000))
	shot.UpdatedAt = now()
	_ = repository.SaveDramaShot(shot, shot.UpdatedAt)
	refreshed, _, _ := repository.GetDramaShot(user.OrganizationID, shot.ID)
	return refreshed, inspection, nil
}

// ComposeDramaEpisode 0 算力调用 FFmpeg 合成整集带分时字幕、响度均衡与 BGM 的成片 MP4。
func ComposeDramaEpisode(ctx context.Context, user model.AuthUser, episodeID string) (model.DramaEpisode, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaEpisode{}, err
	}
	ep, ok, err := repository.GetDramaEpisode(user.OrganizationID, strings.TrimSpace(episodeID))
	if err != nil || !ok {
		return model.DramaEpisode{}, safeMessageError{message: "分集不存在"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, ep.ProjectID)
	if err != nil || !ok {
		return model.DramaEpisode{}, safeMessageError{message: "剧目不存在"}
	}
	shots, err := repository.ListDramaShots(user.OrganizationID, ep.ID)
	if err != nil {
		return model.DramaEpisode{}, err
	}
	clips := make([]CanvasComposeClip, 0, len(shots))
	for _, shot := range shots {
		if shot.VideoStorageKey == "" {
			continue
		}
		audioMode := firstPricingNonEmpty(shot.AudioMode, project.VoiceMode, "native")
		clip := CanvasComposeClip{
			NodeID:       shot.ID,
			StorageKey:   shot.VideoStorageKey,
			Kind:         "video",
			TrimStartSec: shot.TrimStartSec,
			TrimEndSec:   shot.TrimEndSec,
		}
		if audioMode == "tts" && shot.AudioStorageKey != "" {
			clip.MuteOriginal = true
			clip.VoiceStorageKey = shot.AudioStorageKey
		}
		if len(shot.Subtitles) > 0 {
			subs := make([]CanvasComposeSubtitle, 0, len(shot.Subtitles))
			for _, s := range shot.Subtitles {
				if strings.TrimSpace(s.Text) != "" {
					subs = append(subs, CanvasComposeSubtitle{Text: s.Text, StartSec: s.StartSec, EndSec: s.EndSec})
				}
			}
			clip.Subtitles = subs
		} else if clean := cleanDramaDialogueText(shot.Dialogue); clean != "" {
			dur := float64(max(shot.VideoDurationMS, shot.DurationSec*1000)) / 1000.0
			autoSubs := buildDramaShotSubtitles(clean, dur, nil)
			subs := make([]CanvasComposeSubtitle, 0, len(autoSubs))
			for _, s := range autoSubs {
				subs = append(subs, CanvasComposeSubtitle{Text: s.Text, StartSec: s.StartSec, EndSec: s.EndSec})
			}
			clip.Subtitles = subs
		}
		clips = append(clips, clip)
	}
	if len(clips) == 0 {
		return ep, safeMessageError{message: "本集还没有已生成的视频分镜，请先生成分镜视频"}
	}
	if len(clips) > agentComposeMaxClips {
		clips = clips[:agentComposeMaxClips]
	}
	bgmVol := ep.BGMVolume
	if bgmVol <= 0 {
		bgmVol = 0.22
	}
	spec := CanvasComposeSpec{
		Title:         project.Title + " · " + ep.Title,
		Clips:         clips,
		AspectRatio:   firstPricingNonEmpty(project.AspectRatio, "9:16"),
		Resolution:    firstPricingNonEmpty(project.Resolution, "720p"),
		BGMStorageKey: ep.BGMStorageKey,
		BGMVolume:     &bgmVol,
		Transition:    firstPricingNonEmpty(ep.Transition, "cut"),
	}
	result, err := ComposeCanvasVideo(ctx, user, "drama-compose-"+ep.ID+"-"+newID("c"), spec)
	if err != nil {
		return ep, err
	}
	ep.ComposedStorageKey = result.StorageKey
	ep.ComposedDurationMS = result.DurationMS
	if ep.Status != model.DramaEpisodeStatusRunning {
		ep.Status = model.DramaEpisodeStatusCompleted
		ep.PipelineStage = model.DramaPipelineStageDone
		ep.PipelineMessage = "整集 MP4 已合成完成"
		ep.PipelineError = ""
	}
	ep.UpdatedAt = now()
	if err := repository.SaveDramaEpisode(ep, ep.UpdatedAt); err != nil {
		return ep, err
	}
	return ep, nil
}

// ParseDramaEpisodeScript 使用文本模型把剧本拆解为新角色/场景资产（复用已有老资产）+ 5~8 个 8~15s 镜组。
func ParseDramaEpisodeScript(ctx context.Context, user model.AuthUser, episodeID string, replaceUnlocked bool) (model.DramaEpisodeDetail, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return model.DramaEpisodeDetail{}, err
	}
	ep, ok, err := repository.GetDramaEpisode(user.OrganizationID, strings.TrimSpace(episodeID))
	if err != nil || !ok {
		return model.DramaEpisodeDetail{}, safeMessageError{message: "分集不存在"}
	}
	if strings.TrimSpace(ep.Script) == "" {
		return model.DramaEpisodeDetail{}, safeMessageError{message: "请先输入或粘贴本集剧本/故事文本"}
	}
	if _, loaded := dramaParseInFlight.LoadOrStore(ep.ID, struct{}{}); loaded {
		return model.DramaEpisodeDetail{}, safeMessageError{message: "本集正在拆镜中，请等待当前拆镜完成"}
	}
	defer dramaParseInFlight.Delete(ep.ID)
	project, ok, err := repository.GetDramaProject(user.OrganizationID, ep.ProjectID)
	if err != nil || !ok {
		return model.DramaEpisodeDetail{}, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return model.DramaEpisodeDetail{}, err
	}
	if models.TextModel == "" {
		return model.DramaEpisodeDetail{}, safeMessageError{message: "请先在剧目设置或模型配置中选择文本模型"}
	}
	assets, err := repository.ListDramaAssets(user.OrganizationID, project.ID)
	if err != nil {
		return model.DramaEpisodeDetail{}, err
	}
	episodes, err := repository.ListDramaEpisodes(user.OrganizationID, project.ID)
	if err != nil {
		return model.DramaEpisodeDetail{}, err
	}
	// Gather previous episodes' summaries for cross-episode continuity
	prevSummaries := []string{}
	for _, item := range episodes {
		if item.EpisodeNo < ep.EpisodeNo && strings.TrimSpace(item.Summary) != "" {
			prevSummaries = append(prevSummaries, fmt.Sprintf("第%d集(%s)：%s", item.EpisodeNo, item.Title, item.Summary))
		}
	}
	existingAssetLines := []string{}
	for _, a := range assets {
		existingAssetLines = append(existingAssetLines, fmt.Sprintf("- id=%s | kind=%s | name=%s | lock=%s", a.ID, a.Kind, a.Name, firstPricingNonEmpty(a.LockPrompt, a.Description)))
	}
	vidDef, _ := agentModelDefinition(models.Settings.ModelChannel.Models, models.VideoModel)
	minDur, maxDur := dramaModelDurationRange(vidDef)
	recLo := max(minDur, 6)
	recHi := min(maxDur, 10)
	if recLo > recHi {
		recLo, recHi = minDur, maxDur
	}

	durRule := fmt.Sprintf("2. 【爆款漫剧快节奏单镜规划（严禁 16–24 秒大乱炖长镜）】：一集拆成 **6–10 个紧凑分镜**，每镜时长控制在 **%d–%d 秒**（严格落在模型允许区间 %d–%d 秒内，单人连贯高潮动作最多 12 秒）。**硬铁律：一镜只演 1 个清晰动作/情绪节拍，一镜最多只安排 1 位说话人！**绝不把甲乙两人的来回对话或跨机位走位硬塞进同一镜（会导致反派替主角念台词、人物动作张冠李戴）；禁止出现超过 3 秒无信息推进的纯喘气/发呆空镜。", recLo, recHi, minDur, maxDur)

	sysPrompt := `你是爆款全 AI 动态漫剧总导演与分镜统筹师。你的首要任务是让**没读过原著的陌生观众每一秒都看得懂前因后果、人物不错位、台词不串声、光影不跳戏**。

严格遵守以下 8 条导演硬铁律：
1. 【跨集资产复用、纯视觉锁词与道具持续绑定】：
   - 已有设定集里存在的角色/场景/道具直接复用原名，绝不重复建档！只为本集核心人物与核心场景建档；
   - 人类角色 lockPrompt 只写肉眼可见的年龄、五官、发型、固定服饰材质配色；非人动物/坐骑/灵兽必须在 lockPrompt 开头写明「四足自然动物/野兽，绝不拟人化、不穿人类衣物」；场景 lockPrompt 只写建筑结构陈设，**禁止写死白天/黑夜/斜阳**；
   - **关键道具防消失**：如果主角在本场戏拿着标志性武器/道具（如钝铁短矛），每个他持械出镜的分镜都必须在 propNames 里绑定该道具，避免前 3 镜空手、最后一镜凭空掏出武器！
` + durRule + `
3. 【严格区分「出镜对白」与「画外音旁白」+ 杜绝画外音人物闯入闪回】：
   - 每镜必须填 dialogueMode："onscreen"（画面中角色开口说话）或 "voiceover"（画外音/内心独白/闪回解说，画面中人物不张嘴）。
   - **当镜头是闪回/空镜/野兽画面配主角画外音时，characterNames 只填真正在该画面里出现的人或动物，绝不要把仅负责旁白画外音的主角填进 characterNames！**（只把主角填在 speakerName，把 dialogueMode 设为 "voiceover"）。
   - **善用开场独白与转场旁白**：如果第 1 镜或闪回镜需要交代前因后果，务必在对应分镜的 dialogue 写上精炼旁白（dialogueMode="voiceover"），绝不拍没头没脑的无声哑剧！
4. 【静帧与动镜严格分离（彻底消灭多格漫画分屏）】：
   - keyframePrompt 只写**第 0 秒定格的那一帧单幅静态画面**（单一机位、单一景别、单一瞬间，60–110 字），**绝不能出现「先特写再上摇再后拉大远景」「随后」「接着切换」等时间顺序或运镜变化词**！
   - visualPrompt 才写从 t=0 首帧开始在这 6–10 秒内发生的连续动作与神情推进，不要在一镜里塞进 2 个以上空间机位。
5. 【同场时段与物理光影绝对锁定（lightingNote）】：
   - 同一场戏（同一时间同一地点）的所有相邻分镜，**lightingNote 必须保持完全一致的时段、天气与主光源色温**（例如全部写「黎明前冷青蓝阴天微光，湿泥地面反冷光，无直射暖阳」），严禁前 3 镜阴冷黑夜、第 5 镜突然变大晴天金黄斜阳！
6. 【严格收紧尾帧接力（continueFromPrev）边界】：
   - **仅当本镜与上一镜在同一场景 + 同一机位侧/轴线 + 紧接连续动作**时，才把 continueFromPrev 设为 true；
   - 只要**切换了说话人正反打机位、越过篱笆/门墙、大跨度切换景别、或切入闪回/换场景**，必须把 continueFromPrev 设为 **false**（靠共享场景母图 + 统一 lightingNote + 角色定妆图自然正反打剪辑，绝不硬拿前镜尾帧生拼）。
7. 【台词短促纯粹、一镜一人】：
   - dialogue 只写这一位说话人的纯台词/旁白，不带「陆莽：」「旁白：」前缀，不把两个人的对话拼在一起；字数严格匹配 durationSec（约每秒 3.2–4.2 字，例如 6s 镜 15–24 字、8s 镜 22–32 字）。
   - 视觉审核安全：打斗与野兽冲突用动作冲击力、尘雪飞溅、神情压迫表现，避免血淋淋、撕咬流血、裸露上身等易触发审核拒单的直白描写。
8. 只输出一个合法 JSON 对象，禁止 Markdown 代码块或额外解释文字。

JSON 结构：
{
  "summary": "100字以内本集剧情摘要，供下一集续写保持记忆",
  "newAssets": [
    {
      "kind": "character|scene|prop",
      "name": "名称",
      "description": "简短定位",
      "lockPrompt": "纯视觉外貌或空间结构锁词（场景不写死昼夜，动物注明四足不拟人）",
      "voiceId": "alloy|echo|fable|onyx|nova|shimmer",
      "voiceInstructions": "稳定声线特征（如：低沉略沙哑的年轻男声）"
    }
  ],
  "shots": [
    {
      "title": "镜1·简短场次标题",
      "sceneName": "场景名称（必须对应已有资产或 newAssets 中的 scene）",
      "characterNames": ["仅填本镜真正出镜的角色名，纯画外音主角不要填在这里"],
      "propNames": ["本镜出镜的关键道具名"],
      "speakerName": "本镜唯一说话人/旁白角色名（无台词可空）",
      "dialogueMode": "onscreen|voiceover",
      "continueFromPrev": false,
      "durationSec": 8,
      "lightingNote": "本场次锁定的统一时段、天气与主光源色温（同场所有分镜保持一致）",
      "cameraMove": "单一景别与克制运镜（如：固定中景起幅，随撞击轻微震动）",
      "keyframePrompt": "第0秒静态定格画面描述：单一机位与景别、人物站位姿态、道具握持、前景背景与光线，绝不含运镜过程与时间先后",
      "visualPrompt": "从首帧起的6-10秒连续动作推进、微表情与物理反馈 + 关键环境音效",
      "dialogue": "单人纯台词或旁白文本（无对白则空字符串）"
    }
  ]
}`

	userPromptParts := []string{
		fmt.Sprintf("剧目：%s\n画幅：%s\n画风：%s", project.Title, project.AspectRatio, project.StylePrompt),
	}
	if project.WorldSummary != "" {
		userPromptParts = append(userPromptParts, "世界观设定："+project.WorldSummary)
	}
	if len(prevSummaries) > 0 {
		userPromptParts = append(userPromptParts, "前情提要：\n"+strings.Join(prevSummaries, "\n"))
	}
	if len(existingAssetLines) > 0 {
		userPromptParts = append(userPromptParts, "剧目已有设定集（请直接复用，勿重复创建）：\n"+strings.Join(existingAssetLines, "\n"))
	}
	userPromptParts = append(userPromptParts, fmt.Sprintf("当前分集：第%d集《%s》\n剧本原文：\n%s", ep.EpisodeNo, ep.Title, ep.Script))

	content, err := callDramaTextLLM(ctx, user, models.TextModel, sysPrompt, strings.Join(userPromptParts, "\n\n"), "drama-parse:"+ep.ID+":"+newID("p"))
	if err != nil {
		return model.DramaEpisodeDetail{}, err
	}
	parsed, err := decodeDramaScriptPlan(content)
	if err != nil {
		return model.DramaEpisodeDetail{}, err
	}

	timestamp := now()
	// Re-read latest assets from DB after LLM call to prevent duplicate creation under concurrent edits.
	if freshAssets, listErr := repository.ListDramaAssets(user.OrganizationID, project.ID); listErr == nil {
		assets = freshAssets
	}
	// Build lookup map by normalized name, preferring assets that already have a generated anchor image.
	assetByName := map[string]model.DramaAsset{}
	for _, a := range assets {
		key := strings.ToLower(strings.TrimSpace(a.Name))
		if prev, exists := assetByName[key]; !exists || (prev.ImageStorageKey == "" && a.ImageStorageKey != "") {
			assetByName[key] = a
		}
	}
	for _, na := range parsed.NewAssets {
		name := strings.TrimSpace(na.Name)
		if name == "" {
			continue
		}
		if _, exists := assetByName[strings.ToLower(name)]; exists {
			continue
		}
		kind := model.DramaAssetKind(strings.ToLower(strings.TrimSpace(na.Kind)))
		if kind != model.DramaAssetKindCharacter && kind != model.DramaAssetKindScene && kind != model.DramaAssetKindProp {
			kind = model.DramaAssetKindCharacter
		}
		item := model.DramaAsset{
			ID:                newID("dra"),
			OrganizationID:    user.OrganizationID,
			ProjectID:         project.ID,
			Kind:              kind,
			Name:              truncateAgentRunes(name, 60),
			Description:       truncateAgentRunes(strings.TrimSpace(na.Description), 1000),
			LockPrompt:        truncateAgentRunes(strings.TrimSpace(na.LockPrompt), 2000),
			VoiceID:           strings.TrimSpace(na.VoiceID),
			VoiceInstructions: truncateAgentRunes(strings.TrimSpace(na.VoiceInstructions), 500),
			Status:            "idle",
			CreatedAt:         timestamp,
			UpdatedAt:         timestamp,
		}
		if err := repository.SaveDramaAsset(item, timestamp); err != nil {
			return model.DramaEpisodeDetail{}, err
		}
		assetByName[strings.ToLower(name)] = item
	}

	if replaceUnlocked {
		if err := repository.DeleteUnlockedDramaShots(user.OrganizationID, ep.ID, timestamp); err != nil {
			return model.DramaEpisodeDetail{}, err
		}
	}
	existingShots, err := repository.ListDramaShots(user.OrganizationID, ep.ID)
	if err != nil {
		return model.DramaEpisodeDetail{}, err
	}
	startOrder := len(existingShots)
	for i, s := range parsed.Shots {
		sceneID := ""
		if a, ok := assetByName[strings.ToLower(strings.TrimSpace(s.SceneName))]; ok {
			sceneID = a.ID
		}
		charIDs := []string{}
		for _, cname := range s.CharacterNames {
			if a, ok := assetByName[strings.ToLower(strings.TrimSpace(cname))]; ok && !slices.Contains(charIDs, a.ID) {
				charIDs = append(charIDs, a.ID)
			}
		}
		propIDs := []string{}
		for _, pname := range s.PropNames {
			if a, ok := assetByName[strings.ToLower(strings.TrimSpace(pname))]; ok && !slices.Contains(propIDs, a.ID) {
				propIDs = append(propIDs, a.ID)
			}
		}
		speakerID := ""
		if a, ok := assetByName[strings.ToLower(strings.TrimSpace(s.SpeakerName))]; ok {
			speakerID = a.ID
		} else if len(charIDs) > 0 && strings.TrimSpace(s.Dialogue) != "" {
			speakerID = charIDs[0]
		}
		dialogueMode := strings.ToLower(strings.TrimSpace(s.DialogueMode))
		if dialogueMode != "voiceover" && dialogueMode != "onscreen" {
			if speakerID != "" && !slices.Contains(charIDs, speakerID) {
				dialogueMode = "voiceover"
			} else {
				dialogueMode = "onscreen"
			}
		}
		dur := dramaSnapDuration(vidDef, s.DurationSec)
		continuePrev := s.ContinueFromPrev && (startOrder+i > 0)
		if continuePrev && i > 0 {
			// Guardrail: never force tail-frame continuity across different scenes!
			prevScene := ""
			if prevA, ok := assetByName[strings.ToLower(strings.TrimSpace(parsed.Shots[i-1].SceneName))]; ok {
				prevScene = prevA.ID
			}
			if sceneID != "" && prevScene != "" && sceneID != prevScene {
				continuePrev = false
			}
		}
		title := strings.TrimSpace(s.Title)
		if title == "" {
			title = fmt.Sprintf("镜 %d", startOrder+i+1)
		}
		dialogue := cleanDramaDialogueText(s.Dialogue)
		shot := model.DramaShot{
			ID:                newID("drs"),
			OrganizationID:    user.OrganizationID,
			ProjectID:         project.ID,
			EpisodeID:         ep.ID,
			SortOrder:         startOrder + i + 1,
			Title:             truncateAgentRunes(title, 80),
			SceneAssetID:      sceneID,
			CharacterAssetIDs: charIDs,
			PropAssetIDs:      propIDs,
			SpeakerAssetID:    speakerID,
			DialogueMode:      dialogueMode,
			ContinueFromPrev:  continuePrev,
			DurationSec:       dur,
			CameraMove:        truncateAgentRunes(strings.TrimSpace(s.CameraMove), 120),
			LightingNote:      truncateAgentRunes(strings.TrimSpace(s.LightingNote), 240),
			KeyframePrompt:    truncateAgentRunes(strings.TrimSpace(s.KeyframePrompt), 1500),
			VisualPrompt:      truncateAgentRunes(strings.TrimSpace(s.VisualPrompt), 4000),
			Dialogue:          truncateAgentRunes(dialogue, 1000),
			Subtitles:         buildDramaShotSubtitles(dialogue, float64(dur), nil),
			Status:            "pending",
			CreatedAt:         timestamp,
			UpdatedAt:         timestamp,
		}
		if err := repository.SaveDramaShot(shot, timestamp); err != nil {
			return model.DramaEpisodeDetail{}, err
		}
	}

	if strings.TrimSpace(parsed.Summary) != "" {
		ep.Summary = truncateAgentRunes(strings.TrimSpace(parsed.Summary), 2000)
		ep.UpdatedAt = timestamp
		_ = repository.SaveDramaEpisode(ep, timestamp)
	}
	return GetDramaEpisodeDetail(user, ep.ID)
}

type dramaScriptPlan struct {
	Summary   string `json:"summary"`
	NewAssets []struct {
		Kind              string `json:"kind"`
		Name              string `json:"name"`
		Description       string `json:"description"`
		LockPrompt        string `json:"lockPrompt"`
		VoiceID           string `json:"voiceId"`
		VoiceInstructions string `json:"voiceInstructions"`
	} `json:"newAssets"`
	Shots []struct {
		Title            string   `json:"title"`
		SceneName        string   `json:"sceneName"`
		CharacterNames   []string `json:"characterNames"`
		PropNames        []string `json:"propNames"`
		SpeakerName      string   `json:"speakerName"`
		DialogueMode     string   `json:"dialogueMode"`
		ContinueFromPrev bool     `json:"continueFromPrev"`
		DurationSec      int      `json:"durationSec"`
		LightingNote     string   `json:"lightingNote"`
		CameraMove       string   `json:"cameraMove"`
		KeyframePrompt   string   `json:"keyframePrompt"`
		VisualPrompt     string   `json:"visualPrompt"`
		Dialogue         string   `json:"dialogue"`
	} `json:"shots"`
}

func decodeDramaScriptPlan(raw string) (dramaScriptPlan, error) {
	start, end := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		return dramaScriptPlan{}, safeMessageError{message: "剧本拆解返回格式异常，请重试"}
	}
	var plan dramaScriptPlan
	if err := json.Unmarshal([]byte(raw[start:end+1]), &plan); err != nil {
		return dramaScriptPlan{}, safeMessageError{message: "剧本拆解 JSON 解析失败，请重试"}
	}
	if len(plan.Shots) == 0 {
		return dramaScriptPlan{}, safeMessageError{message: "模型未拆解出有效分镜，请补充剧本内容后重试"}
	}
	if len(plan.Shots) > 20 {
		plan.Shots = plan.Shots[:20]
	}
	return plan, nil
}

type DramaPublishKit struct {
	HookTitle         string   `json:"hookTitle"`
	DouyinTitle       string   `json:"douyinTitle"`
	XiaohongshuTitle  string   `json:"xiaohongshuTitle"`
	VideoChannelTitle string   `json:"videoChannelTitle"`
	Summary           string   `json:"summary"`
	Tags              []string `json:"tags"`
	CoverShotID       string   `json:"coverShotId"`
	CoverShotOrder    int      `json:"coverShotOrder"`
	CoverHeadline     string   `json:"coverHeadline"`
	CoverSubline      string   `json:"coverSubline"`
}

// GenerateDramaPublishKit 根据本集剧本与分镜生成各平台发布标题、导语、话题标签及推荐封面镜组。
func GenerateDramaPublishKit(ctx context.Context, user model.AuthUser, episodeID string) (DramaPublishKit, error) {
	if err := RequireOrganizationWrite(user); err != nil {
		return DramaPublishKit{}, err
	}
	ep, ok, err := repository.GetDramaEpisode(user.OrganizationID, strings.TrimSpace(episodeID))
	if err != nil || !ok {
		return DramaPublishKit{}, safeMessageError{message: "分集不存在"}
	}
	project, ok, err := repository.GetDramaProject(user.OrganizationID, ep.ProjectID)
	if err != nil || !ok {
		return DramaPublishKit{}, safeMessageError{message: "剧目不存在"}
	}
	models, err := resolveDramaModels(user, project)
	if err != nil {
		return DramaPublishKit{}, err
	}
	if models.TextModel == "" {
		return DramaPublishKit{}, safeMessageError{message: "请先在剧目设置或模型配置中选择文本模型"}
	}
	shots, err := repository.ListDramaShots(user.OrganizationID, ep.ID)
	if err != nil {
		return DramaPublishKit{}, err
	}

	shotLines := make([]string, 0, len(shots))
	for _, s := range shots {
		readyMark := "未出图"
		if s.VideoStorageKey != "" {
			readyMark = "已有视频"
		} else if s.KeyframeStorageKey != "" {
			readyMark = "已有首帧"
		}
		line := fmt.Sprintf("- 镜%d（%s，%s）：画面=%s", s.SortOrder, s.Title, readyMark, truncateAgentRunes(strings.TrimSpace(s.VisualPrompt), 120))
		if d := strings.TrimSpace(s.Dialogue); d != "" {
			line += " | 台词=" + truncateAgentRunes(d, 80)
		}
		shotLines = append(shotLines, line)
	}

	sysPrompt := `你是资深短视频与漫剧爆款运营主编。请根据给定剧集信息与分镜列表，输出一套可直接发布的高点击封面文案与多平台推广文案 JSON。

要求：
1. 标题与导语必须紧扣本集真实冲突与爽点，留出悬念不剧透最终结局，杜绝空洞套话。
2. 抖音标题偏强钩子、高情绪反差（25字以内）；视频号标题偏沉稳抓人的剧情代入（25字以内）；小红书标题偏吸睛种草与情绪共鸣（20字以内）。
3. coverShotOrder 必须从给定分镜序号中选择 1 个最具视觉张力或情绪爆发的镜头（优先选择标有「已有视频」或「已有首帧」的镜头）。
4. coverHeadline 是印在封面的醒目主标题（4–10字，短促有力），coverSubline 是封面副标/集数提示（6–14字）。
5. tags 输出 6–8 个精准中文话题标签，不要带 # 号，不要重复。
6. 只输出一个合法 JSON 对象，禁止 Markdown 代码块或任何额外解释文字。

JSON 结构：
{
  "hookTitle": "18字以内高点击通用主标题",
  "douyinTitle": "抖音发布标题",
  "xiaohongshuTitle": "小红书发布标题",
  "videoChannelTitle": "视频号发布标题",
  "summary": "60–110字剧情发布简介，结尾留钩子引导追更",
  "tags": ["AI漫剧", "动态短剧"],
  "coverShotOrder": 1,
  "coverHeadline": "4–10字封面主大字",
  "coverSubline": "第1集 · 副标短句"
}`

	userParts := []string{
		fmt.Sprintf("剧目：《%s》\n画幅：%s\n画风：%s\n分集：第%d集《%s》", project.Title, project.AspectRatio, truncateAgentRunes(project.StylePrompt, 80), ep.EpisodeNo, ep.Title),
	}
	if strings.TrimSpace(ep.Summary) != "" {
		userParts = append(userParts, "剧情摘要："+truncateAgentRunes(strings.TrimSpace(ep.Summary), 300))
	}
	if strings.TrimSpace(ep.Script) != "" {
		userParts = append(userParts, "剧本节选：\n"+truncateAgentRunes(strings.TrimSpace(ep.Script), 1400))
	}
	if len(shotLines) > 0 {
		userParts = append(userParts, "分镜列表：\n"+strings.Join(shotLines, "\n"))
	}

	raw, err := callDramaTextLLM(ctx, user, models.TextModel, sysPrompt, strings.Join(userParts, "\n\n"), "drama-pub:"+ep.ID+":"+newID("p"))
	if err != nil {
		return DramaPublishKit{}, err
	}
	start, end := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		return DramaPublishKit{}, safeMessageError{message: "发布文案返回格式异常，请重试"}
	}
	var kit DramaPublishKit
	if err := json.Unmarshal([]byte(raw[start:end+1]), &kit); err != nil {
		return DramaPublishKit{}, safeMessageError{message: "发布文案 JSON 解析失败，请重试"}
	}

	defaultTitle := firstPricingNonEmpty(strings.TrimSpace(ep.Title), strings.TrimSpace(project.Title), "AI 漫剧")
	kit.HookTitle = truncateAgentRunes(firstPricingNonEmpty(strings.TrimSpace(kit.HookTitle), defaultTitle), 60)
	kit.DouyinTitle = truncateAgentRunes(firstPricingNonEmpty(strings.TrimSpace(kit.DouyinTitle), kit.HookTitle), 80)
	kit.XiaohongshuTitle = truncateAgentRunes(firstPricingNonEmpty(strings.TrimSpace(kit.XiaohongshuTitle), kit.HookTitle), 80)
	kit.VideoChannelTitle = truncateAgentRunes(firstPricingNonEmpty(strings.TrimSpace(kit.VideoChannelTitle), kit.HookTitle), 80)
	kit.Summary = truncateAgentRunes(firstPricingNonEmpty(strings.TrimSpace(kit.Summary), strings.TrimSpace(ep.Summary)), 400)
	kit.CoverHeadline = truncateAgentRunes(firstPricingNonEmpty(strings.TrimSpace(kit.CoverHeadline), defaultTitle), 30)
	kit.CoverSubline = truncateAgentRunes(firstPricingNonEmpty(strings.TrimSpace(kit.CoverSubline), fmt.Sprintf("第%d集 · %s", ep.EpisodeNo, project.Title)), 40)

	cleanTags := make([]string, 0, len(kit.Tags))
	seenTags := map[string]bool{}
	for _, t := range kit.Tags {
		clean := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(t), "#＃"))
		if clean == "" || seenTags[clean] {
			continue
		}
		seenTags[clean] = true
		cleanTags = append(cleanTags, truncateAgentRunes(clean, 24))
		if len(cleanTags) >= 10 {
			break
		}
	}
	if len(cleanTags) == 0 {
		cleanTags = []string{"AI漫剧", "动态短剧", "国漫"}
	}
	kit.Tags = cleanTags

	// Resolve cover shot ID from recommended sortOrder, preferring shots with ready media
	var picked *model.DramaShot
	for i := range shots {
		if shots[i].SortOrder == kit.CoverShotOrder && (shots[i].VideoStorageKey != "" || shots[i].KeyframeStorageKey != "") {
			picked = &shots[i]
			break
		}
	}
	if picked == nil {
		for i := range shots {
			if shots[i].VideoStorageKey != "" {
				picked = &shots[i]
				break
			}
		}
	}
	if picked == nil {
		for i := range shots {
			if shots[i].KeyframeStorageKey != "" {
				picked = &shots[i]
				break
			}
		}
	}
	if picked == nil && len(shots) > 0 {
		picked = &shots[0]
	}
	if picked != nil {
		kit.CoverShotID = picked.ID
		kit.CoverShotOrder = picked.SortOrder
	}
	return kit, nil
}

func callDramaTextLLM(ctx context.Context, user model.AuthUser, textModel, systemPrompt, userPrompt, requestID string) (string, error) {
	if AgentAIRequester == nil {
		return "", safeMessageError{message: "文本服务尚未初始化"}
	}
	cfg := UserTextModelSettings(user.ID)
	messages := []map[string]any{
		{"role": "system", "content": systemPrompt},
		{"role": "user", "content": userPrompt},
	}
	payload := map[string]any{
		"model":      textModel,
		"messages":   messages,
		"max_tokens": cfg.MaxOutputTokens,
	}
	if cfg.ReasoningEffort != "" {
		payload["reasoning_effort"] = cfg.ReasoningEffort
	}
	if cfg.Temperature != nil {
		payload["temperature"] = *cfg.Temperature
	}
	tryOnce := func(req map[string]any, reqID string) (string, string, error) {
		body, err := json.Marshal(req)
		if err != nil {
			return "", "", err
		}
		select {
		case <-ctx.Done():
			return "", "", ctx.Err()
		case resp := <-requestAgentAI(ctx, user, "/chat/completions", "application/json", reqID, body):
			if errMsg := agentAIResponseError(resp); errMsg != "" {
				return "", errMsg, nil
			}
			msg, err := parseAgentCompletionJSON(resp)
			if err != nil {
				return "", "", err
			}
			return strings.TrimSpace(msg.Content), "", nil
		}
	}
	content, errMsg, err := tryOnce(payload, requestID)
	if err == nil && errMsg == "" && content != "" {
		return content, nil
	}
	// Fallback without optional parameters if upstream rejected reasoning_effort / max_tokens
	minimal := map[string]any{"model": textModel, "messages": messages}
	content2, errMsg2, err2 := tryOnce(minimal, requestID+":fb")
	if err2 == nil && errMsg2 == "" && content2 != "" {
		return content2, nil
	}
	if errMsg2 != "" {
		return "", safeMessageError{message: errMsg2}
	}
	if errMsg != "" {
		return "", safeMessageError{message: errMsg}
	}
	if err2 != nil {
		return "", safeMessageError{message: "文本模型调用失败，请检查模型配置后重试"}
	}
	return "", safeMessageError{message: "文本模型返回空内容，请重试"}
}

func loadDramaAssetsMap(organizationID, projectID string) (map[string]model.DramaAsset, error) {
	items, err := repository.ListDramaAssets(organizationID, projectID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]model.DramaAsset, len(items))
	for _, item := range items {
		out[item.ID] = item
	}
	return out, nil
}

func normalizeDramaAspectRatio(v string) string {
	switch strings.TrimSpace(v) {
	case "16:9", "9:16", "4:3", "3:4", "1:1":
		return strings.TrimSpace(v)
	default:
		return "9:16"
	}
}

func normalizeDramaResolution(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "480p", "720p", "1080p":
		return strings.ToLower(strings.TrimSpace(v))
	default:
		return "720p"
	}
}

func normalizeDramaVoiceMode(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), "tts") {
		return "tts"
	}
	return "native"
}

func compactNonEmptyIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func dramaErrMessage(err error) string {
	if err == nil {
		return ""
	}
	var safe safeMessageError
	if errors.As(err, &safe) {
		return safe.message
	}
	if errors.Is(err, context.Canceled) {
		return "任务已取消"
	}
	if errors.Is(err, errDramaStepTimeout) {
		return strings.TrimPrefix(err.Error(), errDramaStepTimeout.Error()+": ")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "任务执行超时"
	}
	return truncateAgentRunes(err.Error(), 300)
}
