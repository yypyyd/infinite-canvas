package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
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
	PaceStyle       string `json:"paceStyle"`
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
	DialogueStartSec   *float64                   `json:"dialogueStartSec"`
	EndState           *string                    `json:"endState"`
	ShotSize           *string                    `json:"shotSize"`
	CameraAngle        *string                    `json:"cameraAngle"`
	Staging            *string                    `json:"staging"`
	Performance        *string                    `json:"performance"`
	SoundDesign        *string                    `json:"soundDesign"`
	BeatTag            *string                    `json:"beatTag"`
	ManualSubtitles    *bool                      `json:"manualSubtitles"`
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
	TrimAuto           *bool                      `json:"trimAuto"`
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
	for i := range volumes {
		describeDramaAdapt(&volumes[i])
	}
	for i := range episodes {
		refreshDramaDelivery(&episodes[i])
	}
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
		PaceStyle:       normalizeDramaPaceStyle(input.PaceStyle),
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
	if input.PaceStyle != "" {
		project.PaceStyle = normalizeDramaPaceStyle(input.PaceStyle)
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
	summarizeDramaShots(project, &ep, shots)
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
		DurationSec:       4,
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
	before := dramaInspectionBasis(model.DramaProject{}, *shot, nil)
	oldDialogue, oldAudio, oldStart := shot.Dialogue, shot.AudioStorageKey, shot.DialogueStartSec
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
	if input.DialogueStartSec != nil {
		shot.DialogueStartSec = max(0, min(*input.DialogueStartSec, 30))
	}
	if input.EndState != nil {
		shot.EndState = truncateAgentRunes(strings.TrimSpace(*input.EndState), 400)
	}
	if input.ShotSize != nil {
		shot.ShotSize = truncateAgentRunes(strings.TrimSpace(*input.ShotSize), 40)
	}
	if input.CameraAngle != nil {
		shot.CameraAngle = truncateAgentRunes(strings.TrimSpace(*input.CameraAngle), 60)
	}
	if input.Staging != nil {
		shot.Staging = truncateAgentRunes(strings.TrimSpace(*input.Staging), 600)
	}
	if input.Performance != nil {
		shot.Performance = truncateAgentRunes(strings.TrimSpace(*input.Performance), 600)
	}
	if input.SoundDesign != nil {
		shot.SoundDesign = truncateAgentRunes(strings.TrimSpace(*input.SoundDesign), 300)
	}
	if input.BeatTag != nil {
		shot.BeatTag = truncateAgentRunes(strings.TrimSpace(*input.BeatTag), 40)
	}
	if input.DurationSec != nil && *input.DurationSec > 0 {
		shot.DurationSec = min(max(*input.DurationSec, 2), 30)
		if shot.VideoStorageKey != "" {
			start, end := dramaClipBounds(*shot, float64(shot.VideoDurationMS)/1000)
			plannedEnd := min(end, start+float64(shot.DurationSec))
			if plannedEnd > start+0.25 {
				shot.TrimEndSec = &plannedEnd
			}
			shot.TrimAuto = false
		}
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
		shot.TailFrameSourceKey = ""
	}
	if input.AudioStorageKey != nil {
		shot.AudioStorageKey = strings.TrimSpace(*input.AudioStorageKey)
	}
	if input.ClearTrim {
		shot.TrimStartSec = nil
		shot.TrimEndSec = nil
		shot.TrimAuto = false
	} else {
		if input.TrimStartSec != nil {
			v := max(0.0, *input.TrimStartSec)
			shot.TrimStartSec = &v
			shot.TrimAuto = false
		}
		if input.TrimEndSec != nil {
			v := max(0.0, *input.TrimEndSec)
			shot.TrimEndSec = &v
			shot.TrimAuto = false
		}
	}
	if input.TrimAuto != nil {
		shot.TrimAuto = *input.TrimAuto
		if shot.TrimAuto {
			shot.TrimStartSec = nil
			planned := float64(dramaPlannedShotDuration(shot.DurationSec, shot.Dialogue, shot.DialogueStartSec, "standard"))
			if rawDur := float64(shot.VideoDurationMS) / 1000; rawDur > 0 {
				planned = min(planned, rawDur)
			}
			shot.TrimEndSec = &planned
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
		if !slices.Equal(shot.Subtitles, lines) {
			shot.ManualSubtitles = true
		}
		shot.Subtitles = lines
	}
	if input.ManualSubtitles != nil {
		shot.ManualSubtitles = *input.ManualSubtitles
	}
	if oldDialogue != shot.Dialogue && shot.AudioStorageKey == oldAudio {
		shot.AudioStorageKey, shot.AudioDurationMS = "", 0
	}
	if before != dramaInspectionBasis(model.DramaProject{}, *shot, nil) {
		clearDramaInspection(shot, oldDialogue != shot.Dialogue || oldAudio != shot.AudioStorageKey || oldStart != shot.DialogueStartSec)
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
		clearDramaInspection(&shot, true)
	default:
		shot.SelectedTakeID = chosen.ID
		shot.VideoStorageKey = chosen.StorageKey
		shot.VideoDurationMS = chosen.DurationMS
		shot.Status = "ready"
		shot.ErrorMessage = ""
		shot.TrimStartSec, shot.TrimEndSec = nil, nil
		clearDramaInspection(&shot, true)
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

func generateDramaTTSAudio(ctx context.Context, user model.AuthUser, audioModel, voice, instructions, text, requestID string, speed float64) (string, int, error) {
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
	if speed < 0.85 || speed > 1.2 {
		speed = 1.0
	}
	payload := map[string]any{
		"model":           modelID,
		"input":           cleanText,
		"voice":           firstPricingNonEmpty(strings.TrimSpace(voice), "alloy"),
		"response_format": "mp3",
		"speed":           speed,
	}
	if ins := dramaStripSpeedTag(instructions); ins != "" {
		payload["instructions"] = ins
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
	prof := dramaInferVoiceProfile(asset)
	if prof.Human {
		switch prof.Age {
		case "elder":
			sampleText = "老朽走过的桥，比你走过的路还多，话得听老人言。"
		case "child":
			sampleText = "哼！你们可别看扁了我，我最厉害啦！"
		default:
			if prof.Gender == "female" {
				sampleText = "慢着，这件事可没你想的那么简单，给我听清楚了。"
			} else {
				sampleText = "别小瞧人，这一关，我闯定了！"
			}
		}
	}
	voiceID, speed, ins, _ := dramaVoiceChoice(asset, models.AudioVoice)
	storageKey, _, err := generateDramaTTSAudio(ctx, user, models.AudioModel, firstPricingNonEmpty(voiceID, models.AudioVoice), ins, sampleText, "drama-voice:"+asset.ID+":"+newID("v"), speed)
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

func GenerateDramaShotKeyframe(ctx context.Context, user model.AuthUser, shotID, source, requestID string, repairNotes ...string) (model.DramaShot, error) {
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
	if known && def.MaxReferenceImages >= 0 {
		maxRefs = def.MaxReferenceImages
	}
	refs := selectDramaKeyframeImageRefs(shot, assetsMap, maxRefs)
	refKeys := make([]string, len(refs))
	for i, r := range refs {
		refKeys[i] = r.StorageKey
	}
	prompt := compileDramaKeyframePrompt(project, shot, assetsMap, refs, repairNotes...)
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
	shot.TailFrameSourceKey = ""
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
	ensureDramaVoiceCastInMap(user.OrganizationID, project.ID, models.AudioVoice, assetsMap)
	voice := models.AudioVoice
	instructions := ""
	speed := 1.0
	speakerID := shot.SpeakerAssetID
	if speakerID == "" && shot.DialogueMode != "voiceover" && len(shot.CharacterAssetIDs) > 0 {
		speakerID = shot.CharacterAssetIDs[0]
	}
	if sp, ok := assetsMap[speakerID]; ok {
		chosenVoice, chosenSpeed, chosenIns, _ := dramaVoiceChoice(sp, models.AudioVoice)
		voice = firstPricingNonEmpty(chosenVoice, voice)
		speed = chosenSpeed
		instructions = firstPricingNonEmpty(dramaStripSpeedTag(sp.VoiceInstructions), chosenIns)
	}
	if strings.TrimSpace(requestID) == "" {
		requestID = "drama-tts:" + shot.ID + ":" + newID("t")
	}
	storageKey, durMS, err := generateDramaTTSAudio(ctx, user, models.AudioModel, voice, instructions, shot.Dialogue, requestID, speed)
	if err != nil {
		return shot, err
	}
	timestamp := now()
	shot.AudioStorageKey = storageKey
	shot.AudioDurationMS = durMS
	if !shot.ManualSubtitles {
		shot.TrimAuto = true // 新生成配音后自动护台词裁切重新生效，由语音核对按新音频长度保护出点
	}
	clearDramaInspection(&shot, true)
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
		if _, err := GenerateDramaShotVideo(bgCtx, user, shot.ID, "manual", requestID, ""); err != nil {
			if latest, ok, _ := repository.GetDramaShot(user.OrganizationID, shot.ID); ok && latest.ActiveRequestID == requestID {
				latest.Status, latest.ActiveRequestID, latest.ErrorMessage, latest.UpdatedAt = "failed", "", dramaErrMessage(err), now()
				_ = repository.SaveDramaShot(latest, latest.UpdatedAt)
			}
		}
	}()
	return shot, nil
}

func setDramaTailFrame(ctx context.Context, user model.AuthUser, shot *model.DramaShot, prev model.DramaShot) error {
	if shot.SceneAssetID != prev.SceneAssetID {
		return safeMessageError{message: "跨场景无法使用尾帧接力"}
	}
	var at *float64
	if prev.TrimEndSec != nil {
		t := max(0, *prev.TrimEndSec-0.08)
		at = &t
	}
	img, err := ExtractCanvasVideoFrame(ctx, user, "drama-tail-"+shot.ID, prev.VideoStorageKey, "last", at)
	if err != nil || img == nil || img.StorageKey == "" {
		return safeMessageError{message: "无法提取前镜的有效尾帧"}
	}
	shot.KeyframeStorageKey = img.StorageKey
	shot.TailFrameSourceKey = prev.VideoStorageKey
	shot.UpdatedAt = now()
	return repository.SaveDramaShot(*shot, shot.UpdatedAt)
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

	if shot.ContinueFromPrev {
		shots, listErr := repository.ListDramaShots(user.OrganizationID, shot.EpisodeID)
		if listErr != nil {
			return shot, listErr
		}
		i := slices.IndexFunc(shots, func(s model.DramaShot) bool { return s.ID == shot.ID })
		if i <= 0 || shots[i-1].VideoStorageKey == "" {
			return shot, safeMessageError{message: "接力镜头缺少前镜视频"}
		}
		prev := shots[i-1]
		// 跨场景不强行尾帧接力；尾帧来自前镜当前真实成片：前镜未质检通过不阻断接缝，前镜换版自动重抽，手传首帧不覆盖。
		if shot.SceneAssetID == "" || prev.SceneAssetID == "" || shot.SceneAssetID == prev.SceneAssetID {
			needTail := shot.KeyframeStorageKey == "" ||
				(shot.TailFrameSourceKey != "" && shot.TailFrameSourceKey != prev.VideoStorageKey)
			if needTail {
				if err := setDramaTailFrame(ctx, user, &shot, prev); err != nil {
					return shot, err
				}
			}
		}
	}

	def, known := agentModelDefinition(models.Settings.ModelChannel.Models, videoModel)
	if known && def.ReferenceMode != "none" && shot.KeyframeStorageKey == "" {
		return shot, safeMessageError{message: "请先生成首帧画面再拍视频（首尾帧接力镜需前镜已出片）"}
	}

	shot.Status = "video_running"
	shot.ActiveRequestID = requestID
	shot.ErrorMessage = ""
	shot.UpdatedAt = now()
	_ = repository.SaveDramaShot(shot, shot.UpdatedAt)

	maxImg := 4
	if known && def.MaxReferenceImages >= 0 {
		maxImg = def.MaxReferenceImages
	}
	maxMedia := 0
	if known && def.MaxReferenceMedia > 0 {
		maxMedia = def.MaxReferenceMedia
	}

	audioMode := firstPricingNonEmpty(shot.AudioMode, project.VoiceMode, "native")
	generateAudio := (audioMode == "native" || shot.Dialogue == "") && (!known || def.SupportsAudioOutput)
	if familyKlingForceAudio(videoModel, known, def) {
		generateAudio = true // Adobe Kling 上游强制 generateAudio=true，编译器按 promptShot.AudioMode 禁多余台词
	}

	resolution := firstPricingNonEmpty(project.Resolution, "720p")
	if len(def.ResolutionTiers) > 0 {
		resolution = agentSupportedValue(def.ResolutionTiers, agentVideoResolution(resolution))
	}
	seconds := dramaModelSecondsForShot(def, known, max(shot.DurationSec, 2), shot.Dialogue, shot.DialogueStartSec)

	// 只有目标渠道本身支持独立 keyframes（与 handler 的 ValidateVideoReferenceInputs 完全同一准入函数）才分离首帧。
	keyframeSeparate := def.ReferenceMode == "mixed" && videoModelBaseName(videoModel) == "kling-4.0" && shot.KeyframeStorageKey != "" && maxImg > 0
	if keyframeSeparate {
		selReq := NormalizePricingRequest(PricingRequest{
			Model: videoModel, Modality: "video", Operation: "generation", DurationSeconds: seconds,
			Resolution: resolution, ResolutionTier: resolution, ReferenceImages: maxImg, GenerateAudio: generateAudio,
		})
		sel, selErr := SelectModelChannel(selReq)
		if selErr != nil || ValidateVideoReferenceInputs(sel, "", 1) != nil {
			keyframeSeparate = false
		}
	}
	keyframeFiles, imgRefs := planDramaVideoReferences(shot, assetsMap, def.ReferenceMode, keyframeSeparate, maxImg, maxMedia)

	// 仅在原生发声台词时才挂说话人音色小样（仅限支持 @音频N 的 Seedance），且遵守媒体总预算。
	audioRefs := []dramaRefEntry{}
	speakNative := generateAudio && audioMode == "native" && cleanDramaDialogueText(shot.Dialogue) != ""
	if speakNative && dramaVideoModelFamily(videoModel) == "seedance" && def.ReferenceMode != "frame" && known && def.MaxReferenceAudios > 0 {
		mediaOK := maxMedia == 0 || len(keyframeFiles)+len(imgRefs)+1 <= maxMedia
		if mediaOK {
			speakerID := shot.SpeakerAssetID
			if speakerID == "" && shot.DialogueMode != "voiceover" && len(shot.CharacterAssetIDs) > 0 {
				speakerID = shot.CharacterAssetIDs[0]
			}
			if sp, ok := assetsMap[speakerID]; ok && sp.RefAudioStorageKey != "" {
				audioRefs = append(audioRefs, dramaRefEntry{StorageKey: sp.RefAudioStorageKey, Role: "角色参考音色", Name: sp.Name})
			}
		}
	}

	ratio := firstPricingNonEmpty(project.AspectRatio, "9:16")
	if len(def.AspectRatios) > 0 {
		ratio = agentSupportedValue(def.AspectRatios, agentVideoRatio(ratio))
	}

	compiledPrompt := compileDramaVideoPromptWithOptions(project, shot, videoModel, assetsMap, imgRefs, audioRefs, seconds, generateAudio, dramaVideoPromptOptions{
		KeyframeSeparate: keyframeSeparate,
		RepairNote:       strings.TrimSpace(overridePrompt),
	})

	files := make([]agentMediaFile, 0, len(keyframeFiles)+len(imgRefs)+len(audioRefs))
	for _, k := range keyframeFiles {
		files = append(files, agentMediaFile{Field: "keyframes", StorageKey: k, Limit: agentReferenceImageBytes})
	}
	for _, r := range imgRefs {
		files = append(files, agentMediaFile{Field: "input_reference", StorageKey: r.StorageKey, Limit: agentReferenceImageBytes})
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
	// 新拍素材默认按导演规划的成片秒数自动出点（TrimAuto），语音对时会在不截断台词前提下微调出点。
	shot.TrimStartSec = nil
	rawDur := float64(durationMS) / 1000.0
	planned := float64(shot.DurationSec)
	if planned <= 0 {
		planned = float64(fallbackSec)
	}
	autoEnd := min(planned, rawDur)
	if autoEnd >= 0.4 && rawDur > 0 {
		shot.TrimEndSec = &autoEnd
		shot.TrimAuto = true
	} else {
		shot.TrimEndSec = nil
		shot.TrimAuto = false
	}
	shot.Status = "ready"
	shot.ActiveRequestID = ""
	shot.ErrorMessage = ""
	clearDramaInspection(&shot, true)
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
	summarizeDramaShots(project, &ep, shots)
	if ep.Status == model.DramaEpisodeStatusRunning || len(shots) == 0 || ep.PassedShotCount != len(shots) {
		return ep, safeMessageError{message: "请先完成全部镜头的拍摄与质检，未通过时可在工作台导出草稿"}
	}
	if len(shots) > agentComposeMaxClips {
		return ep, safeMessageError{message: "分镜数量超过服务端合成上限，请使用工作台导出"}
	}
	clips := make([]CanvasComposeClip, 0, len(shots))
	for _, shot := range shots {
		clip := CanvasComposeClip{
			NodeID: shot.ID, StorageKey: shot.VideoStorageKey, Kind: "video",
			TrimStartSec: shot.TrimStartSec, TrimEndSec: shot.TrimEndSec,
		}
		start, end := dramaClipBounds(shot, float64(shot.VideoDurationMS)/1000)
		if firstPricingNonEmpty(shot.AudioMode, project.VoiceMode) == "tts" && shot.AudioStorageKey != "" {
			clip.MuteOriginal = shot.DialogueMode != "voiceover"
			clip.VoiceStorageKey = shot.AudioStorageKey
			clip.VoiceDelaySec = max(0, shot.DialogueStartSec-start)
			clip.VoiceOffsetSec = max(0, start-shot.DialogueStartSec)
		}
		for _, line := range shot.Subtitles {
			if line.EndSec > start && line.StartSec < end {
				clip.Subtitles = append(clip.Subtitles, CanvasComposeSubtitle{
					Text: line.Text, StartSec: max(0, line.StartSec-start), EndSec: min(end, line.EndSec) - start,
				})
			}
		}
		clips = append(clips, clip)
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

// ParseDramaEpisodeScript 先拆镜并独立核对剧情与前后镜衔接，通过后再写入。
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
	prevEnding := ""
	prevEpID := ""
	for _, item := range episodes {
		if item.EpisodeNo+1 == ep.EpisodeNo {
			runes := []rune(item.Script)
			prevEnding = string(runes[max(0, len(runes)-280):])
			prevEpID = item.ID
			if strings.TrimSpace(item.HookNote) != "" {
				prevEnding += "\n上集结尾钩子：" + truncateAgentRunes(item.HookNote, 100)
			}
		}
		if item.EpisodeNo < ep.EpisodeNo && strings.TrimSpace(item.Summary) != "" {
			prevSummaries = append(prevSummaries, fmt.Sprintf("第%d集(%s)：%s", item.EpisodeNo, item.Title, item.Summary))
		}
	}
	if prevEpID != "" {
		if prevShots, listErr := repository.ListDramaShots(user.OrganizationID, prevEpID); listErr == nil && len(prevShots) > 0 {
			ends := []string{}
			for i := max(0, len(prevShots)-3); i < len(prevShots); i++ {
				if es := strings.TrimSpace(prevShots[i].EndState); es != "" {
					ends = append(ends, es)
				}
			}
			if len(ends) > 0 {
				prevEnding += "\n上集末尾几镜实际收尾状态（本集开场必须从此人物位置、姿态与持物状态自然承接）：" + strings.Join(ends, " → ")
			}
		}
	}
	existingAssetLines := []string{}
	needVisualRepairNames := []string{}
	for _, a := range assets {
		lock := dramaAssetVisualAnchor(a, 110)
		if lock == "" {
			lock = "（暂无纯视觉外貌锁词）"
		}
		if a.Kind == model.DramaAssetKindCharacter && dramaCharacterNeedsVisualLock(a) {
			needVisualRepairNames = append(needVisualRepairNames, a.Name)
		}
		voiceNote := "无需人声"
		if a.Kind == model.DramaAssetKindCharacter {
			voiceNote = firstPricingNonEmpty(a.VoiceInstructions, a.VoiceID, "未配置声线")
		}
		existingAssetLines = append(existingAssetLines, fmt.Sprintf("- kind=%s | name=%s | lock=%s | voice=%s", a.Kind, a.Name, lock, truncateAgentRunes(voiceNote, 40)))
	}
	vidDef, vidKnown := agentModelDefinition(models.Settings.ModelChannel.Models, models.VideoModel)

	paceStyle := normalizeDramaPaceStyle(project.PaceStyle)
	paceSpec := dramaPaceSpecFor(paceStyle)
	durOptions := ""
	if len(vidDef.Durations) > 0 {
		parts := make([]string, 0, len(vidDef.Durations))
		for _, d := range vidDef.Durations {
			parts = append(parts, fmt.Sprintf("%ds", d))
		}
		durOptions = "（上游原片生成档位为 " + strings.Join(parts, "、") + "，但无需受其限制——系统会自动选档位拍摄并在后期裁到 durationSec）"
	}
	durRule := fmt.Sprintf("2. 【成片剪辑时长规划（durationSec 是成片秒数，严禁按模型最低档位拖长节奏）】：本集拆成 %s 紧凑分镜（当前节奏档位：%s，全集成片目标总时长约 %s），每镜成片剪辑时长 durationSec 主要在 **%s 秒**区间（整数），具体分配：%s。%s **关键铁律：严禁因为上游模型最低生成 5 秒就把反应特写也写成 5 秒！**一镜只演 1 个清晰主动作/情绪节拍，一镜最多只安排 1 位开口说话人！遇到六种叙事边界优先切镜：①说话人转换 ②情绪爆点/反转揭示 ③关键动作完成 ④换场景/时间跳跃 ⑤人物进出画面 ⑥关键道具或证据强调。**正反打对话可以直接交锋，严禁机械地「每两镜对话插一个空镜」打断交锋节奏；只需保证不连续 3 镜同景别即可。**", paceSpec.ShotCountRange, paceStyle, paceSpec.TotalSecRange, paceSpec.DurRange, paceSpec.DurFocus, durOptions)

	sysPrompt := `你是爆款全 AI 动态漫剧总导演与分镜统筹师。你的首要任务是让**没读过原著的陌生观众每一秒都看得懂前因后果、人物不错位、台词不串声、光影不跳戏**。

严格遵守以下 8 条导演硬铁律：
1. 【跨集资产复用、纯视觉锁词与道具持续绑定】：
   - 已有设定集里存在的角色/场景/道具直接复用原名，绝不重复建档！只为本集核心人物与核心场景建档；
   - 人类角色 lockPrompt 只写肉眼可见的年龄、五官、发型、固定服饰材质配色；非人动物/坐骑/灵兽必须在 lockPrompt 开头写明「四足自然动物/野兽，绝不拟人化、不穿人类衣物」；场景 lockPrompt 只写建筑结构陈设，**禁止写死白天/黑夜/斜阳**；
   - **关键道具防消失**：如果主角在本场戏拿着标志性武器/道具（如钝铁短矛），每个他持械出镜的分镜都必须在 propNames 里绑定该道具，避免前 3 镜空手、最后一镜凭空掏出武器！
   - **严禁跨场串人**：某角色只能在他于剧本原文【场景】段落里实际出场（具名描写动作或带台词发声）的场次画面中出现！严禁把第 2 场才登场的角色提前画进第 1 场的 visualPrompt、keyframePrompt 或 characterNames（哪怕他在全剧设定集里存在），旁白口头提到某角色名字也不等于本人入画！
` + durRule + `
3. 【严格区分「出镜对白」与「画外音旁白」+ 杜绝画外音人物闯入画面】：
   - 每镜必须填 dialogueMode："onscreen"（画面中角色开口说话）或 "voiceover"（画外音/内心独白/闪回解说，画面中人物不张嘴）。
   - 人物自己在画面内的心声使用 voiceover，此时必须保留该人物在 characterNames 内出镜，表演不对口型。
   - **当镜头是闪回/空镜/他人特写配主角画外音时，characterNames 只填真正在该画面里出现的人或动物，绝不要把仅负责旁白画外音的主角填进 characterNames！**（只把主角填在 speakerName，把 dialogueMode 设为 "voiceover"）。
   - **善用开场独白与转场旁白**：如果第 1 镜或闪回镜需要交代前因后果，在对应分镜写精炼旁白（dialogueMode="voiceover"），绝不拍没头没脑的哑剧。
4. 【景别跨档、轴线朝向与镜头工艺字段（全部必填）】：
   - shotSize 必填，只能是：大特写 / 特写 / 近景 / 中近景 / 中景 / 全景 / 远景。相邻两镜拍同一主体时景别至少跨一档（如中景→近景或特写），严禁连续两个几乎一样的近景怼脸；开场关系用中景/全景，冲突升级用近景，反转与情绪爆点用特写/大特写。
   - cameraAngle 只写静态机位（如：平视、低机位微仰、高机位俯视、侧面、过肩），不要写推拉摇移；运镜单独写 cameraMove（全镜只用一种克制运镜，如：固定、缓推、轻微横移，10字以内）。
   - staging 写 20–45 字精确空间站位：**胸口身体朝向与头转向分开写**，视线落点、画面左右位置与关键手持物（如“沈知夏位于画面左侧三分线，胸口朝右，头转向右前方门口，右手按在门框上”）。同场对话严守屏幕方向（A在左看右、B在右看左），严禁越轴乱跳。
   - performance 写 15–35 字可见的微表情与肌肉状态（眼神聚焦处、眉心、下颌、嘴角、指节力度），禁写“他很伤心/内心复杂”这类抽象心理词。
   - soundDesign 写 10–25 字具体环境底噪与动作音效（如“暴雨拍窗、剑刃出鞘嗡鸣”），**严禁写任何背景音乐/配乐**。
   - beatTag 写 4–8 字叙事节拍标签（如：开场钩子、冲突升级、反转揭示、情绪爆点、动作打击、反应特写、悬念收尾）。
5. 【首帧五步与动镜严格分离（彻底消灭多格漫画与姿态崩坏）】：
   - keyframePrompt 只写**第 0 秒定格的那一帧单幅静态画面**（40–75 字）：切线内的身体范围、四肢关节姿态、胸口与头朝向、视线落点、手持物位置与静态神情；**严禁出现「先…随后…接着…然后」、运镜过程、秒数、「反打/轴线」调度黑话、最终结果（EndState 交给 endState 字段），画外音人物绝不写进 keyframePrompt**。
   - visualPrompt 写从这 2–8 秒成片时间内发生的**单一连续动作因果链 + 物理环境反馈**（45–85 字，衣摆尘土/雨雪/烛火等自然响应），按因果先后流畅衔接，**严禁写「0-2秒」时间码或「切到/切换镜头/反打」字样**。
   - 避免一镜内复杂多人精细道具交接或重度近身遮挡缠斗：改成“递出/挥拳特写 → 接住/受击反应”两镜拆开拍，成功率更高、更炸。
6. 【同场时段与物理光影绝对锁定（lightingNote）】：
   - 同一场戏（同一时间同一地点）的所有相邻分镜，**lightingNote 必须保持完全一致的时段、天气与主光源色温**（例如全部写「黎明前冷青蓝阴天微光，湿泥地面反冷光，无直射暖阳」），严禁前 3 镜阴冷黑夜、第 5 镜突然变大晴天金黄斜阳！
7. 【严格收紧尾帧接力（continueFromPrev）边界】：
   - **仅当本镜与上一镜在同一场景 + 同一机位侧/轴线 + 紧接连续动作**时，才把 continueFromPrev 设为 true；
   - 每镜写明 endState（12–28字，最后可见的人物位置、朝向、姿态与持物状态），变换机位也要延续服装、道具与损伤，跨动作需补特写或过渡。
   - 只要**切换了说话人正反打机位、大跨度切换景别、或切入闪回/换场景**，必须把 continueFromPrev 设为 **false**（靠共享场景母图 + 统一 lightingNote + 角色定妆图自然正反打，绝不硬拿前镜尾帧生拼）。
8. 【逐字原台词、口型与固定声线】：
   - **dialogue 必须逐字填写剧本原台词（一字不改、保留原标点）**，只写一位说话人的纯台词，**严禁改写润色、删减、替换称呼、把两句合成一镜或把动作描写复述成台词**。单句过长时只能按原句标点/分句边界逐字切分到相邻同说话人镜头（拼接后必须等于剧本原句）；视觉节奏靠动作反应镜头与景别调节，不靠删改台词（全片叙事密度参考：__DIALOGUE_BUDGET__ / __TOTAL_SEC_RANGE__）。
   - dialogueStartSec 一般写 0.3–0.8（起势后立刻开口，绝不让观众干等 2–3 秒）；**durationSec 必须大于等于 dialogueStartSec + 台词汉字数/4.5**（保证台词从容说完不截尾，8 字以内台词配 3 秒镜即可）。
   - **结尾最后一镜必须是强悬念钩子**（致命危机逼近、秘密揭晓一半、震惊反转特写），beatTag 写“悬念收尾”，endState 写清钩子定格姿态。
   - 若已有说话人缺声线，在 newAssets 补同名角色 voiceInstructions：**只写固定本嗓音色（年龄感、音域高低、嗓音厚薄/沙哑、常态语速），严禁写“愤怒咆哮/悲伤颤抖/冷酷嘲讽”等单场情绪词**。
   - 视觉审核安全：打斗与野兽冲突用动作冲击力、尘雪飞溅、神情压迫表现，避免血淋淋、撕咬流血、裸露上身等易触发审核拒单的直白描写。
9. 【剧本原台词逐字保全 + 黄金 3 秒主角在场（铁律）】：
   - 剧本里写明的每一句台词/旁白（包括开场报幕、唱名、招式宣言、动机句、短促喝骂）都必须**逐字原样**放进对应说话人的 dialogue 字段，**严禁漏句、严禁改写、严禁改换说话人、严禁把 A 的台词写进 visualPrompt 给 B 念，也严禁把旁白塞进 visualPrompt 而不放进 dialogue**！
   - 如果某句台词来自未列为主角资产的角色（如台下执事唱名「外门秋试……」），必须单独开一镜（该角色名填 speakerName；若不便让其出镜可设 dialogueMode="voiceover"，characterNames 只填镜头内正在对峙的主角）承载，绝不能让这一句凭空消失！
   - **第 1 镜画面里必须有本集主角本人**（主角填进 characterNames）正在承受冲突、做出标志性动作或说出第一句动机钩子，**严禁第 1 镜只拍配角舞剑/美景空镜、让主角躲在画外念旁白**（黄金 3 秒不能交给配角的脸）！
   - **前史/回忆同样逐字保真**：「进山三年、昔年野猪来历、叔父恩情」等前史旁白/回忆台词同样逐字保留剧本原句并标注真实说话人与 dialogueMode，**按剧本场次先后顺序排列**；切入闪回画面时更新 sceneName/lightingNote 且 continueFromPrev 必须为 false，严禁为压缩时长改写删减前史原话。
   - **打戏起势-碰撞-受力拆镜**：一场武打交锋必须拆成「起势蓄力 → 交锋碰撞（单次清晰攻防）→ 受力/破绽/反应」多个 2.5–5 秒短镜；严禁把「说狠话+欺近+三剑全空+两处受伤+退后站定」塞进同一个 7–10 秒镜头！
   - **画面递进不改词**：同一信息可在画面动作与对手反应中层层递进，但 dialogue 必须忠实剧本原句、按剧本原顺序出现，不换说法重复编剧。
10. 只输出一个合法 JSON 对象，禁止 Markdown 代码块或额外解释文字。

JSON 结构：
{
  "summary": "100字以内本集剧情摘要，供下一集续写保持记忆",
  "newAssets": [
    {
      "kind": "character|scene|prop",
      "name": "名称",
      "description": "简短定位",
      "lockPrompt": "纯视觉外貌/形态/空间结构锁词（角色两两脸型眉眼神态可区分；道具首句写全长与钝头未开刃等关键形态；场景写空间纵深陈设且不写死昼夜；动物注明单体外形与四足不拟人）",
      "voiceId": "男角色从 alloy|echo|onyx|fable 选；女角色从 nova|coral|sage|shimmer 选（女声严禁用男声池）",
      "voiceInstructions": "固定本嗓音色特征（如：28岁男声，中低音域微哑，日常语速偏快，不含情绪词）"
    }
  ],
  "shots": [
    {
      "title": "镜1·简短场次标题",
      "sceneName": "场景名称（必须对应已有资产或 newAssets 中的 scene）",
      "characterNames": ["按主次排序。只填本镜真正出镜的角色名，纯画外音主角不要填在这里"],
      "propNames": ["本镜出镜的关键道具名"],
      "speakerName": "本镜唯一说话人/旁白角色名（无台词可空）",
      "dialogueMode": "onscreen|voiceover",
      "dialogueStartSec": 0.4,
      "endState": "12–28字，本镜最后可见的人物位置、朝向、姿态与持物状态",
      "continueFromPrev": false,
      "durationSec": 4,
      "shotSize": "特写",
      "cameraAngle": "平视微仰",
      "staging": "人物在画面左侧，胸口朝右，头转向门口，右手握剑柄",
      "performance": "眉心紧锁，瞳孔微缩，指节因用力而发白",
      "soundDesign": "门外暴雨声，木门轴吱呀声",
      "beatTag": "开场钩子",
      "lightingNote": "12–28字，本场次锁定的统一时段、天气与主光源色温（同场保持一致）",
      "cameraMove": "缓推",
      "keyframePrompt": "40–75字，第0秒静态定格画面：站位姿态、胸口与头朝向、道具握持与光线，绝不含运镜过程与先后词",
      "visualPrompt": "45–85字，从首帧起的单一连续动作因果推进、微表情与物理反馈（无秒数无切镜词）",
      "dialogue": "单人纯台词或旁白文本（4–22字短句优先，无对白则空字符串）"
    }
  ]
}`
	sysPrompt = strings.NewReplacer("__DIALOGUE_BUDGET__", paceSpec.DialogueBudget, "__TOTAL_SEC_RANGE__", paceSpec.TotalSecRange).Replace(sysPrompt) + "\n\n" + dramaGenreDirectorBlock(project, ep.Script) + "\n"

	userPromptParts := []string{
		fmt.Sprintf("剧目：%s\n画幅：%s\n画风：%s\n节奏档位：%s", project.Title, project.AspectRatio, firstPricingNonEmpty(project.StylePrompt, "高精度国漫番剧质感"), paceStyle),
	}
	if project.WorldSummary != "" {
		userPromptParts = append(userPromptParts, "世界观设定："+truncateAgentRunes(project.WorldSummary, 600))
	}
	if len(prevSummaries) > 0 {
		userPromptParts = append(userPromptParts, "前情提要：\n"+strings.Join(prevSummaries, "\n"))
	}
	if prevEnding != "" {
		userPromptParts = append(userPromptParts, "上集已演完的结尾（从结果承接，不重演）："+prevEnding)
	}
	userPromptParts = append(userPromptParts, "本集关键情节与动机："+ep.HookNote+"\n"+ep.Summary)
	if len(existingAssetLines) > 0 {
		userPromptParts = append(userPromptParts, "剧目已有设定集（请直接复用，勿重复创建）：\n"+strings.Join(existingAssetLines, "\n"))
	}
	if len(needVisualRepairNames) > 0 {
		userPromptParts = append(userPromptParts, "【外观锁词补全任务】以下已有角色缺少纯视觉外貌描述："+strings.Join(needVisualRepairNames, "、")+"，请务必在 newAssets 中返回这些同名角色（name 与已有完全一致）的纯视觉 lockPrompt（写五官脸型、发型发色、固定服装材质配色，两人之间外貌必须明显可区分），系统只用它补全外观锁词、不会重复建档。")
	}
	if replaceUnlocked {
		if preShots, listErr := repository.ListDramaShots(user.OrganizationID, ep.ID); listErr == nil {
			assetNameByID := map[string]string{}
			for _, a := range assets {
				assetNameByID[a.ID] = a.Name
			}
			lockedLines := []string{}
			for idx, s := range preShots {
				if !s.Locked {
					continue
				}
				lockedLines = append(lockedLines, fmt.Sprintf("- 原序%d：场景=%s，说话人=%s，台词=%s（已锁定，会原位保留）", idx+1, assetNameByID[s.SceneAssetID], assetNameByID[s.SpeakerAssetID], truncateAgentRunes(s.Dialogue, 50)))
			}
			if len(lockedLines) > 0 {
				userPromptParts = append(userPromptParts, "【已锁定镜头约束】以下镜头已拍摄锁定：\n"+strings.Join(lockedLines, "\n")+"\n你仍按完整剧本逐字输出完整分镜（不要跳过上述台词），系统会自动把锁定镜原位合并回去并穿插新镜。")
			}
		}
	}
	userPromptParts = append(userPromptParts, fmt.Sprintf("当前分集：第%d集《%s》\n剧本原文：\n%s", ep.EpisodeNo, ep.Title, ep.Script))

	userPrompt := strings.Join(userPromptParts, "\n\n")
	// LLM 拆镜总预算封顶 330s（首拆 240s）；脱离浏览器请求生命周期，避免前端超时或断连取消服务端 LLM 导致零落库。
	llmCtx, cancelLLM := context.WithTimeout(context.WithoutCancel(ctx), 330*time.Second)
	defer cancelLLM()
	llmDeadline := time.Now().Add(330 * time.Second)
	initCtx, cancelInit := context.WithTimeout(llmCtx, 240*time.Second)
	content, err := callDramaTextLLM(initCtx, user, models.TextModel, sysPrompt, userPrompt, "drama-parse:"+ep.ID+":"+newID("p"))
	if err != nil {
		cancelInit()
		if errors.Is(err, context.DeadlineExceeded) || initCtx.Err() != nil {
			return model.DramaEpisodeDetail{}, safeMessageError{message: "拆镜模型响应超时（首拆超过 240 秒未完成）。剧本与已有分镜未受影响，可稍后重试或切换响应更快的文本模型。"}
		}
		return model.DramaEpisodeDetail{}, err
	}
	parsed, err := decodeDramaScriptPlan(content)
	if err != nil {
		// Retry once on malformed JSON before aborting the breakdown.
		retryPrompt := userPrompt + "\n\n注意：上次返回未能解析为有效分镜 JSON，请严格只输出一个合法 JSON 对象，确保 shots 非空且不超过 28 镜。"
		retryContent, retryErr := callDramaTextLLM(initCtx, user, models.TextModel, sysPrompt, retryPrompt, "drama-parse:"+ep.ID+":"+newID("p"))
		if retryErr != nil {
			cancelInit()
			if initCtx.Err() != nil {
				return model.DramaEpisodeDetail{}, safeMessageError{message: "拆镜模型响应超时（首拆超过 240 秒未完成）。剧本与已有分镜未受影响，可稍后重试或切换响应更快的文本模型。"}
			}
			return model.DramaEpisodeDetail{}, err
		}
		parsed, err = decodeDramaScriptPlan(retryContent)
		if err != nil {
			cancelInit()
			return model.DramaEpisodeDetail{}, err
		}
	}
	cancelInit()

	normalizePlanDurations := func(p *dramaScriptPlan) {
		normalizeDramaPlanDurations(p, paceStyle)
	}
	knownCharSet := map[string]bool{}
	addKnownChar := func(name string) {
		if c := dramaAssetCanonicalName(name); c != "" {
			knownCharSet[c] = true
		}
		if a := dramaAssetShortAlias(name); a != "" {
			knownCharSet[a] = true
		}
	}
	for _, a := range assets {
		if a.Kind == model.DramaAssetKindCharacter {
			addKnownChar(a.Name)
		}
	}
	for _, na := range parsed.NewAssets {
		if strings.EqualFold(strings.TrimSpace(na.Kind), "character") {
			addKnownChar(na.Name)
		}
	}
	isKnownChar := func(name string) bool {
		return knownCharSet[dramaAssetCanonicalName(name)] || knownCharSet[dramaAssetShortAlias(name)]
	}
	avoidOnscreenSet := map[string]bool{}
	for _, a := range assets {
		if a.Kind == model.DramaAssetKindCharacter && dramaAssetAvoidsOnscreenText(a.LockPrompt, a.Description) {
			avoidOnscreenSet[dramaAssetCanonicalName(a.Name)] = true
		}
	}
	for _, na := range parsed.NewAssets {
		if strings.EqualFold(strings.TrimSpace(na.Kind), "character") && dramaAssetAvoidsOnscreenText(na.LockPrompt, na.Description) {
			avoidOnscreenSet[dramaAssetCanonicalName(na.Name)] = true
		}
	}
	allowOnscreen := func(name string) bool { return !avoidOnscreenSet[dramaAssetCanonicalName(name)] }
	nativeVoiceProtect := strings.EqualFold(strings.TrimSpace(project.VoiceMode), "native")
	// 确定性逐字剧本对齐 + 时长修复闭环：LLM 只负责画面调度，原台词文本与顺序由确定性算法锁死
	runDet := func(p *dramaScriptPlan) {
		autoRepairDramaPlan(p, paceStyle, nativeVoiceProtect)
		normalizePlanDurations(p)
		fillMissingDramaScriptLines(p, ep.Script, isKnownChar, paceStyle, allowOnscreen)
		autoRepairDramaPlan(p, paceStyle, nativeVoiceProtect)
		normalizePlanDurations(p)
		fillMissingDramaScriptLines(p, ep.Script, isKnownChar, paceStyle, allowOnscreen)
		normalizePlanDurations(p)
		dramaStripCrossSceneLeakedCharacters(p, ep.Script, dramaScriptSpokenLines(ep.Script))
		for i := range p.Shots {
			if i == 0 || !dramaContinueShotTailCompatible(&p.Shots[i-1], &p.Shots[i]) {
				p.Shots[i].ContinueFromPrev = false
			}
		}
	}
	runDet(&parsed)

	reviewBrief := strings.Join(userPromptParts, "\n")
	directorIssues := append(dramaMissingScriptNotes(ep.Script, &parsed, 5), dramaPlanDirectorNotes(&parsed, ep.Script, project, 5)...)
	issueHint := strings.Join(directorIssues, "；")
	if len([]rune(issueHint)) > 1100 {
		issueHint = string([]rune(issueHint)[:1100])
	}
	if rem := time.Until(llmDeadline); rem >= 45*time.Second {
		revCtx, cancelRev := context.WithTimeout(llmCtx, rem)
		reviewed, reviewErr := runDramaPlanReview(revCtx, user, models.TextModel, ep.ID, reviewBrief, parsed, issueHint)
		cancelRev()
		if reviewErr != nil {
			logWorkerError("drama_review", "review_failed_keep_plan", reviewErr, "episode_id", ep.ID)
		} else {
			runDet(&reviewed)
			// LLM 复审只允许在仍能保住全部逐字台词与说话人归属时生效
			if errAfter := validateDramaPlanWithScript(reviewed, ep.Script, isKnownChar); errAfter == nil {
				parsed = reviewed
			}
		}
	} else {
		logWorkerError("drama_review", "review_skipped_budget_low", safeMessageError{message: "拆镜剩余预算不足45秒，保留确定性对齐后的首拆"}, "episode_id", ep.ID)
	}
	normalizePlanDurations(&parsed)
	if err := validateDramaPlanWithScript(parsed, ep.Script, isKnownChar); err != nil {
		if rem := time.Until(llmDeadline); rem >= 30*time.Second {
			revCtx, cancelRev := context.WithTimeout(llmCtx, rem)
			repaired, fixErr := runDramaPlanReview(revCtx, user, models.TextModel, ep.ID, reviewBrief, parsed, dramaErrMessage(err))
			cancelRev()
			if fixErr == nil {
				runDet(&repaired)
				if validateDramaPlanWithScript(repaired, ep.Script, isKnownChar) == nil {
					parsed = repaired
					err = nil
				}
			}
		}
		if err != nil {
			return model.DramaEpisodeDetail{}, err
		}
	}
	current, exists, err := repository.GetDramaEpisode(user.OrganizationID, ep.ID)
	if err != nil || !exists || current.Script != ep.Script || current.PipelineRunID != ep.PipelineRunID {
		return model.DramaEpisodeDetail{}, safeMessageError{message: "剧本或流水线已变化，请重新拆镜"}
	}
	ep = current

	timestamp := now()
	// Re-read latest assets from DB after LLM call to prevent duplicate creation under concurrent edits.
	if freshAssets, listErr := repository.ListDramaAssets(user.OrganizationID, project.ID); listErr == nil {
		assets = freshAssets
	}
	// Build lookup map by normalized name + parenthetical short alias, preferring assets with a generated anchor image.
	assetByName := map[string]model.DramaAsset{}
	assetByAlias := map[string]model.DramaAsset{}
	registerAsset := func(a model.DramaAsset) {
		key := dramaAssetCanonicalName(a.Name)
		if key != "" {
			if prev, exists := assetByName[key]; !exists || prev.ID == a.ID || (prev.ImageStorageKey == "" && a.ImageStorageKey != "") {
				assetByName[key] = a
			}
		}
		if alias := dramaAssetShortAlias(a.Name); alias != "" && alias != key {
			if prev, exists := assetByAlias[alias]; !exists || prev.ID == a.ID || (prev.ImageStorageKey == "" && a.ImageStorageKey != "") {
				assetByAlias[alias] = a
			}
		}
	}
	lookupAsset := func(raw string) (model.DramaAsset, bool) {
		if key := dramaAssetCanonicalName(raw); key != "" {
			if a, ok := assetByName[key]; ok {
				return a, true
			}
			if a, ok := assetByAlias[key]; ok {
				return a, true
			}
		}
		if alias := dramaAssetShortAlias(raw); alias != "" {
			if a, ok := assetByName[alias]; ok {
				return a, true
			}
			if a, ok := assetByAlias[alias]; ok {
				return a, true
			}
		}
		// 场景名去「·黎明」等时段后缀再精确匹配一次
		placeKey := dramaAssetCanonicalName(dramaScenePlacePart(raw))
		if placeKey != "" {
			if a, ok := assetByName[placeKey]; ok && a.Kind == model.DramaAssetKindScene {
				return a, true
			}
			if a, ok := assetByAlias[placeKey]; ok && a.Kind == model.DramaAssetKindScene {
				return a, true
			}
		}
		// 仅场景允许唯一候选模糊包含（角色绝不子串模糊匹配，防把「孙文远」配给「孙」类短名串人）
		p := dramaHanOnlyString(dramaScenePlacePart(raw))
		if len([]rune(p)) >= 2 {
			found := model.DramaAsset{}
			count := 0
			seen := map[string]bool{}
			for _, a := range assetByName {
				if a.Kind != model.DramaAssetKindScene || seen[a.ID] {
					continue
				}
				ap := dramaHanOnlyString(dramaScenePlacePart(a.Name))
				if ap != "" && (strings.Contains(ap, p) || strings.Contains(p, ap)) {
					seen[a.ID] = true
					found = a
					count++
				}
			}
			if count == 1 {
				return found, true
			}
		}
		return model.DramaAsset{}, false
	}
	for _, a := range assets {
		registerAsset(a)
	}
	for _, na := range parsed.NewAssets {
		name := strings.TrimSpace(na.Name)
		if name == "" {
			continue
		}
		kind := model.DramaAssetKind(strings.ToLower(strings.TrimSpace(na.Kind)))
		if kind != model.DramaAssetKindCharacter && kind != model.DramaAssetKindScene && kind != model.DramaAssetKindProp {
			kind = model.DramaAssetKindCharacter
		}
		cleanLock := dramaCleanVisualLock(na.LockPrompt, kind, na.Description)
		if kind == model.DramaAssetKindScene && cleanLock == "" {
			cleanLock = dramaCleanVisualLock(na.Description, kind, "")
		}
		naVoice, naIns := "", ""
		if kind == model.DramaAssetKindCharacter {
			naVoice = strings.TrimSpace(na.VoiceID)
			naIns = truncateAgentRunes(strings.TrimSpace(na.VoiceInstructions), 500)
		}
		if existing, exists := lookupAsset(name); exists {
			changed := false
			if existing.Kind == model.DramaAssetKindCharacter && !existing.Locked {
				if existing.VoiceInstructions == "" && naIns != "" {
					existing.VoiceInstructions = naIns
					existing.VoiceID = firstPricingNonEmpty(existing.VoiceID, naVoice)
					changed = true
				}
				if dramaCharacterNeedsVisualLock(existing) && cleanLock != "" && !dramaCharacterNeedsVisualLock(model.DramaAsset{Kind: model.DramaAssetKindCharacter, LockPrompt: cleanLock}) {
					existing.LockPrompt = cleanLock
					changed = true
				}
			}
			if changed {
				existing.UpdatedAt = timestamp
				if err := repository.SaveDramaAsset(existing, timestamp); err != nil {
					return model.DramaEpisodeDetail{}, err
				}
				registerAsset(existing)
			}
			continue
		}
		// 纯视觉锁词为空时保持空字符串（诚实标记“暂无视觉锁词”，下集自动触发外观补全），绝不把文学小传写进 LockPrompt
		lockToSave := cleanLock
		item := model.DramaAsset{
			ID:                newID("dra"),
			OrganizationID:    user.OrganizationID,
			ProjectID:         project.ID,
			Kind:              kind,
			Name:              truncateAgentRunes(name, 60),
			Description:       truncateAgentRunes(strings.TrimSpace(na.Description), 1000),
			LockPrompt:        truncateAgentRunes(lockToSave, 2000),
			VoiceID:           naVoice,
			VoiceInstructions: naIns,
			Status:            "idle",
			CreatedAt:         timestamp,
			UpdatedAt:         timestamp,
		}
		if err := repository.SaveDramaAsset(item, timestamp); err != nil {
			return model.DramaEpisodeDetail{}, err
		}
		registerAsset(item)
	}
	// 定妆母图尚未生成且仍只有文学小传的角色：从本集画面提示词挖掘外观分句 + 小批量文本模型兜底提炼纯外观锁词，
	// 保证角色母图 prompt 带具体五官/发型发色/服装材质配色，而不是让生图模型凭空猜一套衣服锁死全剧
	ensureDramaVisualLocksForUnanchoredCharacters(ctx, user, models.TextModel, project, ep.Script, parsed.Shots, registerAsset)

	if allAssets, listErr := repository.ListDramaAssets(user.OrganizationID, project.ID); listErr == nil {
		cast := applyDramaVoiceCastToSlice(allAssets, models.AudioVoice)
		staleVoiceSpeakers := []string{}
		for i := range cast {
			if cast[i] != allAssets[i] {
				if !cast[i].Locked && (cast[i].VoiceID != allAssets[i].VoiceID || dramaVoiceInstructionsSpeedChanged(allAssets[i].VoiceInstructions, cast[i].VoiceInstructions)) {
					staleVoiceSpeakers = append(staleVoiceSpeakers, cast[i].ID)
				}
				cast[i].UpdatedAt = now()
				_ = repository.SaveDramaAsset(cast[i], cast[i].UpdatedAt)
				registerAsset(cast[i])
			}
		}
		if len(staleVoiceSpeakers) > 0 {
			// 仅清未锁定说话人的旧 TTS 缓存（仓储层同样硬跳过 Locked），由流水线/批量配音自动用新声线重配
			_ = repository.ClearDramaTTSStorageBySpeakers(user.OrganizationID, project.ID, staleVoiceSpeakers, timestamp)
		}
	}

	sceneNameByID := map[string]string{}
	charNameByID := map[string]string{}
	for _, a := range assets {
		if a.Kind == model.DramaAssetKindScene {
			sceneNameByID[a.ID] = a.Name
		}
		if a.Kind == model.DramaAssetKindCharacter {
			charNameByID[a.ID] = a.Name
		}
	}
	allBefore := []model.DramaShot{}
	if replaceUnlocked {
		if before, listErr := repository.ListDramaShots(user.OrganizationID, ep.ID); listErr == nil {
			allBefore = before
		}
	}
	lockedShots := []model.DramaShot{}
	for _, s := range allBefore {
		if s.Locked {
			lockedShots = append(lockedShots, s)
		}
	}
	if replaceUnlocked {
		if err := repository.DeleteUnlockedDramaShots(user.OrganizationID, ep.ID, timestamp); err != nil {
			return model.DramaEpisodeDetail{}, err
		}
	}

	// 统一镜头落库构造：锁定镜与新镜混排时也按合并后的真实相邻场景判定 ContinueFromPrev
	buildModelShot := func(s dramaScriptShot, sortOrder int, hasPrev bool, prevSceneID string, prevSceneText string) model.DramaShot {
		sceneID := ""
		if a, ok := lookupAsset(s.SceneName); ok {
			sceneID = a.ID
		}
		charIDs := []string{}
		for _, cname := range s.CharacterNames {
			if a, ok := lookupAsset(cname); ok && !slices.Contains(charIDs, a.ID) {
				charIDs = append(charIDs, a.ID)
			}
		}
		propIDs := []string{}
		for _, pname := range s.PropNames {
			if a, ok := lookupAsset(pname); ok && !slices.Contains(propIDs, a.ID) {
				propIDs = append(propIDs, a.ID)
			}
		}
		speakerID := ""
		if a, ok := lookupAsset(s.SpeakerName); ok {
			speakerID = a.ID
		}
		dialogueMode := strings.ToLower(strings.TrimSpace(s.DialogueMode))
		if dialogueMode != "voiceover" && dialogueMode != "onscreen" {
			if speakerID != "" && !slices.Contains(charIDs, speakerID) {
				dialogueMode = "voiceover"
			} else {
				dialogueMode = "onscreen"
			}
		}
		// 内心独白若画面明确画了说话人本人，确保其母图参考与 CharacterAssetIDs 也包含他（锁定长相服装）
		if dialogueMode == "voiceover" && speakerID != "" && !slices.Contains(charIDs, speakerID) && dramaSpeakerDepictedInPrompt(s.SpeakerName, s.KeyframePrompt, s.VisualPrompt) {
			charIDs = append([]string{speakerID}, charIDs...)
		}
		continuePrev := s.ContinueFromPrev && hasPrev
		if continuePrev {
			if prevSceneID != "" && sceneID != "" && sceneID != prevSceneID {
				continuePrev = false
			}
			// 场景未建档（SceneAssetID 为空）时也必须按场景名比较，严禁跨场景拿前镜尾帧硬接
			if prevSceneText != "" && s.SceneName != "" && !dramaSceneKeyCompatible(prevSceneText, s.SceneName) {
				continuePrev = false
			}
		}
		title := strings.TrimSpace(s.Title)
		if title == "" {
			title = fmt.Sprintf("镜 %d", sortOrder)
		}
		dialogue := cleanDramaDialogueText(s.Dialogue)
		dur := dramaPlannedShotDuration(s.DurationSec, dialogue, s.DialogueStartSec, project.PaceStyle)
		dialogueStart := max(0.0, min(s.DialogueStartSec, float64(dur)-0.5))
		audioMode := resolveDramaShotAudioMode(dialogue, dialogueMode, project.VoiceMode, models.AudioModel, vidDef, vidKnown)
		shotSize := dramaNormalizeShotSize(s.ShotSize)
		return model.DramaShot{
			ID:                newID("drs"),
			OrganizationID:    user.OrganizationID,
			ProjectID:         project.ID,
			EpisodeID:         ep.ID,
			SortOrder:         sortOrder,
			Title:             truncateAgentRunes(title, 80),
			SceneAssetID:      sceneID,
			CharacterAssetIDs: charIDs,
			PropAssetIDs:      propIDs,
			SpeakerAssetID:    speakerID,
			DialogueMode:      dialogueMode,
			DialogueStartSec:  math.Round(dialogueStart*10) / 10,
			EndState:          truncateAgentRunes(strings.TrimSpace(s.EndState), 400),
			ShotSize:          shotSize,
			CameraAngle:       truncateAgentRunes(strings.TrimSpace(s.CameraAngle), 60),
			Staging:           truncateAgentRunes(strings.TrimSpace(s.Staging), 600),
			Performance:       truncateAgentRunes(strings.TrimSpace(s.Performance), 600),
			SoundDesign:       truncateAgentRunes(strings.TrimSpace(s.SoundDesign), 300),
			BeatTag:           truncateAgentRunes(strings.TrimSpace(s.BeatTag), 40),
			AudioMode:         audioMode,
			ContinueFromPrev:  continuePrev,
			DurationSec:       dur,
			TrimAuto:          true,
			CameraMove:        truncateAgentRunes(strings.TrimSpace(s.CameraMove), 120),
			LightingNote:      truncateAgentRunes(strings.TrimSpace(s.LightingNote), 240),
			KeyframePrompt:    truncateAgentRunes(strings.TrimSpace(s.KeyframePrompt), 1500),
			VisualPrompt:      truncateAgentRunes(strings.TrimSpace(s.VisualPrompt), 4000),
			Dialogue:          truncateAgentRunes(dialogue, 1000),
			Subtitles:         []model.DramaSubtitleLine{},
			Status:            "pending",
			CreatedAt:         timestamp,
			UpdatedAt:         timestamp,
		}
	}

	if replaceUnlocked {
		merged := mergeLockedDramaScriptShots(lockedShots, parsed.Shots, len(allBefore), func(sceneID string) string { return sceneNameByID[sceneID] }, func(speakerID string) string { return charNameByID[speakerID] })
		orderedIDs := make([]string, 0, len(merged))
		prevSceneID, prevSceneText := "", ""
		for pos, item := range merged {
			hasPrev := pos > 0
			if item.Locked != nil {
				ls := *item.Locked
				curSceneText := sceneNameByID[ls.SceneAssetID]
				changed := ls.SortOrder != pos+1
				ls.SortOrder = pos + 1
				crossScene := !hasPrev || (prevSceneID != "" && ls.SceneAssetID != "" && ls.SceneAssetID != prevSceneID) || (prevSceneText != "" && curSceneText != "" && !dramaSceneKeyCompatible(prevSceneText, curSceneText))
				if crossScene && ls.ContinueFromPrev {
					ls.ContinueFromPrev = false
					changed = true
				}
				if changed {
					ls.UpdatedAt = timestamp
					if err := repository.SaveDramaShot(ls, timestamp); err != nil {
						return model.DramaEpisodeDetail{}, err
					}
				}
				orderedIDs = append(orderedIDs, ls.ID)
				prevSceneID = ls.SceneAssetID
				prevSceneText = curSceneText
				continue
			}
			if item.Script == nil {
				continue
			}
			shot := buildModelShot(*item.Script, pos+1, hasPrev, prevSceneID, prevSceneText)
			curSceneText := item.Script.SceneName
			if sceneNameByID[shot.SceneAssetID] != "" {
				curSceneText = sceneNameByID[shot.SceneAssetID]
			}
			if err := repository.SaveDramaShot(shot, timestamp); err != nil {
				return model.DramaEpisodeDetail{}, err
			}
			orderedIDs = append(orderedIDs, shot.ID)
			prevSceneID = shot.SceneAssetID
			prevSceneText = curSceneText
		}
		if len(orderedIDs) > 0 {
			if err := repository.ReorderDramaShots(user.OrganizationID, ep.ID, orderedIDs, timestamp); err != nil {
				return model.DramaEpisodeDetail{}, err
			}
		}
	} else {
		existingShots, err := repository.ListDramaShots(user.OrganizationID, ep.ID)
		if err != nil {
			return model.DramaEpisodeDetail{}, err
		}
		startOrder := len(existingShots)
		prevSceneID, prevSceneText := "", ""
		if len(existingShots) > 0 {
			prevSceneID = existingShots[len(existingShots)-1].SceneAssetID
			prevSceneText = sceneNameByID[prevSceneID]
		}
		for i, s := range parsed.Shots {
			hasPrev := i > 0 // 追加模式第一镜不跨旧尾帧盲目接力
			shot := buildModelShot(s, startOrder+i+1, hasPrev, prevSceneID, prevSceneText)
			curSceneText := s.SceneName
			if sceneNameByID[shot.SceneAssetID] != "" {
				curSceneText = sceneNameByID[shot.SceneAssetID]
			}
			if err := repository.SaveDramaShot(shot, timestamp); err != nil {
				return model.DramaEpisodeDetail{}, err
			}
			prevSceneID = shot.SceneAssetID
			prevSceneText = curSceneText
		}
	}

	if strings.TrimSpace(parsed.Summary) != "" {
		ep.Summary = truncateAgentRunes(strings.TrimSpace(parsed.Summary), 2000)
		ep.UpdatedAt = timestamp
		_ = repository.SaveDramaEpisode(ep, timestamp)
	}
	return GetDramaEpisodeDetail(user, ep.ID)
}

type dramaScriptShot struct {
	Title            string   `json:"title"`
	SceneName        string   `json:"sceneName"`
	CharacterNames   []string `json:"characterNames"`
	PropNames        []string `json:"propNames"`
	SpeakerName      string   `json:"speakerName"`
	DialogueMode     string   `json:"dialogueMode"`
	DialogueStartSec float64  `json:"dialogueStartSec"`
	EndState         string   `json:"endState"`
	ContinueFromPrev bool     `json:"continueFromPrev"`
	DurationSec      int      `json:"durationSec"`
	ShotSize         string   `json:"shotSize"`
	CameraAngle      string   `json:"cameraAngle"`
	Staging          string   `json:"staging"`
	Performance      string   `json:"performance"`
	SoundDesign      string   `json:"soundDesign"`
	BeatTag          string   `json:"beatTag"`
	LightingNote     string   `json:"lightingNote"`
	CameraMove       string   `json:"cameraMove"`
	KeyframePrompt   string   `json:"keyframePrompt"`
	VisualPrompt     string   `json:"visualPrompt"`
	Dialogue         string   `json:"dialogue"`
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
	Shots []dramaScriptShot `json:"shots"`
}

func dramaVoiceInstructionsSpeedChanged(a, b string) bool {
	sa, oka := dramaParseSpeedTag(a)
	sb, okb := dramaParseSpeedTag(b)
	if oka != okb {
		return true
	}
	return oka && math.Abs(sa-sb) > 1e-6
}

var dramaWearPrefixRe = regexp.MustCompile(`^(身穿|穿着|身着|穿戴|披挂)`)

// dramaMineVisualLockFromShots 从本集分镜画面提示词中挖掘某角色具体的五官/发型/服装描述分句（纯函数）。
// 遵循中文「主语承前省略」：只要句号大句主语是该角色，句内后续逗号子句（如「束发木簪」「右眉尾有浅疤」）共享主语，按子句提取纯外观。
func dramaMineVisualLockFromShots(charName string, shots []dramaScriptShot) string {
	alias := dramaAssetShortAlias(charName)
	canonical := dramaAssetCanonicalName(charName)
	canonPart := strings.TrimSpace(strings.Split(charName, "（")[0])
	picked := []string{}
	pickedSet := map[string]bool{}
	totalRunes := 0
	names := []string{}
	for _, n := range []string{canonical, canonPart, alias} {
		if len([]rune(strings.TrimSpace(n))) >= 2 {
			names = append(names, strings.TrimSpace(n))
		}
	}
	for _, s := range shots {
		for _, prompt := range []string{s.KeyframePrompt, s.VisualPrompt} {
			cleanPrompt := stripDramaSpeechQuotes(prompt)
			for _, sent := range strings.FieldsFunc(cleanPrompt, func(r rune) bool { return strings.ContainsRune("。；;！？!?\n", r) }) {
				hit := false
				for _, n := range names {
					if strings.Contains(sent, n) {
						hit = true
						break
					}
				}
				if !hit {
					continue
				}
				body := sent
				for _, n := range names {
					body = strings.ReplaceAll(body, n, "，")
				}
				for _, rawSub := range strings.FieldsFunc(body, func(r rune) bool { return strings.ContainsRune("，,、：: \t", r) }) {
					sub := strings.TrimSpace(rawSub)
					if sub == "" {
						continue
					}
					// 瞬时动作/场面分句不是外观（即使含「石阶/台」等场景词）
					if containsDramaAny(sub, "看着", "看向", "站在", "站到", "走到", "冲", "跑", "转身", "抬头", "低头", "握紧", "挥", "刺", "砍", "踢", "跳", "围观", "站定", "围在", "身后", "前方", "镜头", "特写", "全景", "中景", "近景", "远景") {
						continue
					}
					sub = strings.TrimLeft(sub, " ，、的")
					sub = strings.TrimSpace(dramaWearPrefixRe.ReplaceAllString(sub, ""))
					cleaned := dramaCleanVisualLock(sub, model.DramaAssetKindCharacter, "")
					if cleaned == "" {
						continue
					}
					for _, c := range strings.FieldsFunc(cleaned, func(r rune) bool { return strings.ContainsRune("，,、。；;", r) }) {
						c = strings.TrimSpace(strings.Trim(c, "，,、。"))
						c = dramaWearPrefixRe.ReplaceAllString(c, "")
						n := len([]rune(c))
						if n < 2 || n > 28 {
							continue
						}
						if !dramaClauseIsVisual(c) {
							continue
						}
						if pickedSet[c] || totalRunes+n+1 > 84 {
							continue
						}
						pickedSet[c] = true
						picked = append(picked, c)
						totalRunes += n + 1
					}
					if len(picked) >= 4 || totalRunes >= 68 {
						break
					}
				}
				if len(picked) >= 4 || totalRunes >= 68 {
					break
				}
			}
			if len(picked) >= 4 || totalRunes >= 68 {
				break
			}
		}
		if len(picked) >= 4 || totalRunes >= 68 {
			break
		}
	}
	out := strings.Join(picked, "，")
	if dramaCharacterNeedsVisualLock(model.DramaAsset{Kind: model.DramaAssetKindCharacter, LockPrompt: out, Description: " "}) {
		return ""
	}
	return out
}
func parseDramaVisualLockMap(raw string) map[string]string {
	out := map[string]string{}
	objText, ok := extractFirstJSONObject(raw)
	if !ok {
		return out
	}
	var payload struct {
		Items []struct {
			Name       string `json:"name"`
			LockPrompt string `json:"lockPrompt"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(objText), &payload); err != nil {
		return out
	}
	for _, it := range payload.Items {
		name := strings.TrimSpace(it.Name)
		lp := dramaCleanVisualLock(it.LockPrompt, model.DramaAssetKindCharacter, "")
		if name == "" || lp == "" || dramaHanOnlyCount(lp) < 8 {
			continue
		}
		if containsDramaAny(lp, "性格", "身份", "弧光", "命运", "内心", "宿敌", "天才", "护道", "定位") {
			continue
		}
		cand := strings.TrimRight(truncateAgentRunes(lp, 120), "。；;")
		if dramaCharacterNeedsVisualLock(model.DramaAsset{Kind: model.DramaAssetKindCharacter, LockPrompt: cand, Description: " "}) {
			continue
		}
		out[name] = cand
		if cn := dramaAssetShortAlias(name); cn != "" {
			if _, exists := out[cn]; !exists {
				out[cn] = cand
			}
		}
	}
	return out
}

func ensureDramaVisualLocksForUnanchoredCharacters(ctx context.Context, user model.AuthUser, textModel string, project model.DramaProject, script string, shots []dramaScriptShot, registerAsset func(model.DramaAsset)) {
	allAssets, err := repository.ListDramaAssets(user.OrganizationID, project.ID)
	if err != nil {
		return
	}
	targets := []model.DramaAsset{}
	for _, a := range allAssets {
		if a.Kind != model.DramaAssetKindCharacter || a.Locked || a.ImageStorageKey != "" {
			continue
		}
		if dramaCharacterNeedsVisualLock(a) {
			targets = append(targets, a)
		}
	}
	if len(targets) == 0 {
		return
	}
	llmBriefs := []string{}
	for _, a := range targets {
		mined := dramaMineVisualLockFromShots(a.Name, shots)
		if mined != "" {
			a.LockPrompt = mined
			a.UpdatedAt = now()
			if err := repository.SaveDramaAsset(a, a.UpdatedAt); err == nil {
				registerAsset(a)
			}
			continue
		}
		bio := dramaStripMemoryAndRelationClauses(a.Description)
		if len([]rune(bio)) > 260 {
			bio = string([]rune(bio)[:260])
		}
		llmBriefs = append(llmBriefs, fmt.Sprintf("- 姓名：%s（身份背景参考：%s）", a.Name, bio))
	}
	if len(llmBriefs) == 0 || strings.TrimSpace(textModel) == "" {
		return
	}
	scriptSnippet := script
	if len([]rune(scriptSnippet)) > 2400 {
		scriptSnippet = string([]rune(scriptSnippet)[:2400])
	}
	kfBriefs := []string{}
	for i, s := range shots {
		if i >= 14 {
			break
		}
		if s.KeyframePrompt != "" {
			kfBriefs = append(kfBriefs, fmt.Sprintf("镜%d: %s", i+1, truncateAgentRunes(stripDramaSpeechQuotes(s.KeyframePrompt), 90)))
		}
	}
	sysPrompt := `你是影视角色服装造型指导。任务：为给定角色各写一条 30–60 个汉字的**纯视觉定妆外观锁词**。
硬性要求：
1. 只写肉眼可见的外观：年龄感、脸型/五官特征、发型与发色、固定服装款式+材质+具体颜色、腰带/靴/固定配饰（不写字手持武器、不写台词、不写剧情事件）。
2. 严禁写性格、身份标签、命运、人物弧光、关系词（严禁出现“天才/废柴/宿敌/护道人/内心/性格/身份与定位”等词）。
3. 不同角色的服装主色、款式与发型必须明显可区分，并贴合故事世界观与剧本提及的服饰线索（如白衣、灰布短打、白须道袍等）。
4. 只输出一个 JSON 对象：{"items":[{"name":"角色原名","lockPrompt":"纯外观锁词"}]}，name 必须与输入原名完全一致，不要输出多余解释。`
	userPrompt := fmt.Sprintf("剧目：%s\n画风：%s\n世界观：%s\n待补角色：\n%s\n剧本服饰线索（节选）：\n%s\n分镜画面已有描述参考：\n%s",
		project.Title, firstPricingNonEmpty(project.StylePrompt, "国漫番剧质感"), truncateAgentRunes(project.WorldSummary, 300),
		strings.Join(llmBriefs, "\n"), scriptSnippet, strings.Join(kfBriefs, "\n"))
	llmCtx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	raw, callErr := callDramaTextLLM(llmCtx, user, textModel, sysPrompt, userPrompt, "drama-visual-lock:"+project.ID+":"+newID("vl"))
	if callErr != nil {
		logWorkerError("drama_visual_lock", "synthesize_failed", callErr, "project_id", project.ID)
		return
	}
	parsedLocks := parseDramaVisualLockMap(raw)
	freshAll, listErr := repository.ListDramaAssets(user.OrganizationID, project.ID)
	if listErr != nil {
		return
	}
	for _, a := range freshAll {
		if a.Kind != model.DramaAssetKindCharacter || a.Locked || a.ImageStorageKey != "" || !dramaCharacterNeedsVisualLock(a) {
			continue
		}
		lp := ""
		if v, ok := parsedLocks[a.Name]; ok {
			lp = v
		} else if v, ok := parsedLocks[dramaAssetShortAlias(a.Name)]; ok {
			lp = v
		}
		if lp == "" {
			continue
		}
		a.LockPrompt = lp
		a.UpdatedAt = now()
		if err := repository.SaveDramaAsset(a, a.UpdatedAt); err == nil {
			registerAsset(a)
		}
	}
}
func decodeDramaScriptPlan(raw string) (dramaScriptPlan, error) {
	objText, ok := extractFirstJSONObject(raw)
	if !ok {
		return dramaScriptPlan{}, safeMessageError{message: "剧本拆解返回格式异常，请重试"}
	}
	var plan dramaScriptPlan
	if err := json.Unmarshal([]byte(objText), &plan); err != nil {
		return dramaScriptPlan{}, safeMessageError{message: "剧本拆解 JSON 解析失败，请重试"}
	}
	if len(plan.Shots) == 0 {
		return dramaScriptPlan{}, safeMessageError{message: "模型未拆解出有效分镜，请补充剧本内容后重试"}
	}
	if len(plan.Shots) > 28 {
		return dramaScriptPlan{}, safeMessageError{message: "分镜超过 28 镜，请合并次要过场或缩短本集剧本后重试"}
	}
	return plan, nil
}

// resolveDramaShotAudioMode 为拆镜结果选择发声方式：出镜台词优先原生口型同步，旁白优先 TTS 锁音色，无台词保留环境拟音。
func resolveDramaShotAudioMode(dialogue, dialogueMode, voiceMode, audioModel string, vidDef model.ModelDefinition, vidKnown bool) string {
	if strings.TrimSpace(dialogue) == "" {
		return "native"
	}
	if dialogueMode == "voiceover" {
		if strings.TrimSpace(audioModel) != "" {
			return "tts"
		}
		return "native"
	}
	if strings.EqualFold(strings.TrimSpace(voiceMode), "tts") && strings.TrimSpace(audioModel) != "" {
		return "tts"
	}
	if vidKnown && !vidDef.SupportsAudioOutput && strings.TrimSpace(audioModel) != "" {
		return "tts"
	}
	return "native"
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
	return callDramaWriter(ctx, user, textModel, systemPrompt, userPrompt, requestID)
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
