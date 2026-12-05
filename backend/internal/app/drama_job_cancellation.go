package app

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

const dramaJobCancellationMessage = "已撤出队列"

func (s *Service) CancelQueuedDramaJob(userID, projectID, jobID string) (DramaJobView, error) {
	project, _, err := s.dramaForUser(userID, projectID)
	if err != nil {
		return DramaJobView{}, err
	}
	job, err := s.repo.DramaJob(project.ID, jobID)
	if err != nil {
		return DramaJobView{}, err
	}
	if job.Status == model.DramaJobCanceled {
		return dramaJobView(*job), nil
	}
	if job.Status != model.DramaJobQueued || job.TaskID != "" {
		return DramaJobView{}, dramaJobNotQueued()
	}
	now := time.Now()
	next := *job
	next.Status, next.FinishedAt, next.Error = model.DramaJobCanceled, &now, ""
	err = s.repo.Transaction(func(repo *repository.Repository) error {
		if err := repo.BindDramaJobTask(&next, model.DramaJobQueued, ""); err != nil {
			return err
		}
		return restoreDramaSlotAfterWithdrawal(repo, job)
	})
	if errors.Is(err, repository.ErrDramaJobChanged) {
		return DramaJobView{}, dramaJobNotQueued()
	}
	if err != nil {
		return DramaJobView{}, err
	}
	s.wakeDramaScheduler()
	return dramaJobView(next), nil
}

func dramaJobNotQueued() error {
	return &AppError{Status: 409, Code: 409, Reason: "drama_job_not_cancelable", Message: "作业已离开队列，请刷新后查看状态"}
}

func restoreDramaSlotAfterWithdrawal(repo *repository.Repository, job *model.DramaJob) error {
	var payload dramaRevisionPayload
	switch job.Kind {
	case model.DramaJobSegmentPrompt, model.DramaJobSegmentVideo, model.DramaJobCastImage, model.DramaJobScript, model.DramaJobRender:
		if job.PayloadJSON != "" {
			if err := json.Unmarshal([]byte(job.PayloadJSON), &payload); err != nil {
				return err
			}
		}
	}
	switch job.Kind {
	case model.DramaJobSegmentPrompt, model.DramaJobSegmentVideo:
		segment, err := repo.DramaSegment(job.ProjectID, job.ShotID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		field, errorField, status := "prompt_status", "prompt_error", segment.PromptStatus
		nextStatus, message := model.DramaMediaSkipped, ""
		if strings.TrimSpace(firstNonEmpty(segment.VideoPromptOverride, segment.VideoPrompt)) != "" {
			nextStatus, message = model.DramaPromptConflict, "已撤出撰写队列，请核对并保存已有提示词"
		}
		if job.Kind == model.DramaJobSegmentVideo {
			field, errorField, status = "video_status", "video_error", segment.VideoStatus
			nextStatus, message = model.DramaMediaSkipped, ""
			if segment.VideoResourceID != "" {
				nextStatus = model.DramaMediaStale
			}
		}
		if (job.PayloadJSON == "" || payload.Revision == segment.Revision) && (status == "" || mediaBusyStatus(status)) {
			_, err = repo.UpdateDramaSegmentRevision(segment.ID, segment.Revision, map[string]any{field: nextStatus, errorField: message})
		}
		return err
	case model.DramaJobCastImage:
		cast, err := repo.DramaCast(job.ProjectID, job.CastID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err == nil && (job.PayloadJSON == "" || payload.Revision == cast.Revision) && (cast.ImageStatus == "" || mediaBusyStatus(cast.ImageStatus)) {
			_, err = repo.UpdateDramaCastRevision(cast.ID, cast.Revision, map[string]any{"image_status": model.DramaMediaSkipped})
		}
		return err
	case model.DramaJobScript, model.DramaJobRender:
		episode, err := repo.DramaEpisode(job.ProjectID, job.EpisodeID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		stage := model.DramaEpisodeScript
		if job.Kind == model.DramaJobRender {
			stage = model.DramaEpisodeRender
		}
		if err == nil && episode.Stage == stage && (job.PayloadJSON == "" || payload.Revision == episode.Revision) {
			_, err = repo.UpdateDramaEpisodeIfRevision(episode.ID, episode.Revision, map[string]any{"error": dramaJobCancellationMessage})
		}
		return err
	case model.DramaJobBible, model.DramaJobPlan:
		production, err := repo.DramaProduction(job.ProjectID)
		if err != nil || production.Status != model.DramaStatusRunning {
			return err
		}
		return repo.UpdateDramaProduction(job.ProjectID, map[string]any{"status": model.DramaStatusPaused, "pause_reason": ""})
	}
	return nil
}
