package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"yingce/backend/internal/model"
	"yingce/backend/internal/production"
)

func dramaSourceWindows(episode *model.DramaEpisode) (map[string]production.SourceWindow, error) {
	var windows map[string]production.SourceWindow
	if raw := strings.TrimSpace(episode.SourceWindowsJSON); raw != "" {
		if err := json.Unmarshal([]byte(raw), &windows); err != nil {
			return nil, fmt.Errorf("读取本集取材范围失败：%w", err)
		}
	}
	return windows, nil
}

func (r *dramaRun) loadEpisodeSource(episode *model.DramaEpisode) ([]production.Chapter, error) {
	chapters, err := r.loadChapters(decodeStringList(episode.ChapterIDsJSON))
	if err != nil {
		return nil, err
	}
	windows, err := dramaSourceWindows(episode)
	if err != nil {
		return nil, err
	}
	for i := range chapters {
		chapter := &chapters[i]
		if window, ok := windows[chapter.ID]; ok {
			start, end, err := window.Bounds(chapter.Text)
			if err != nil {
				return nil, fmt.Errorf("本集《%s》取材定位失败，请检查原文首尾引句：%w", chapter.Title, err)
			}
			chapter.Text = chapter.Text[start:end]
			delete(windows, chapter.ID)
		}
	}
	if len(windows) != 0 {
		return nil, fmt.Errorf("本集取材所用的原文章节已不存在")
	}
	return chapters, nil
}
