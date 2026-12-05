package handler

import (
	"bytes"
	"encoding/json"

	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
)

func decodeDramaSettingsPreset(c *gin.Context) (service.CreateDramaSettingsPresetRequest, error) {
	var req service.CreateDramaSettingsPresetRequest
	var raw json.RawMessage
	if err := decodeAgentJSON(c, &raw, 256<<10); err != nil {
		return req, service.BadAuthRequest("设置方案请求须为一个有效 JSON 对象，最大 256 KiB")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		return req, service.BadAuthRequest("设置方案字段类型错误或含有未知字段")
	}
	var shape struct {
		Settings map[string]*json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return req, service.BadAuthRequest("设置方案字段无效")
	}
	for _, field := range []string{"aspectRatio", "episodeSeconds", "styleName", "stylePrompt", "language", "assets", "storyboard", "reviewMode", "mediaMode", "referenceLimit", "concurrency", "models"} {
		if shape.Settings[field] == nil {
			return req, service.BadAuthRequest("设置方案缺少必填字段 " + field)
		}
	}
	return req, nil
}

func registerDramaSettingsPresetRoutes(r *gin.RouterGroup, svc *service.Service) {
	presets := r.Group("/dramas/settings-presets")
	presets.GET("", dramaRoute(svc, 0, func(c *gin.Context, userID string) (any, error) {
		items, err := svc.ListDramaSettingsPresets(userID)
		return gin.H{"presets": items}, err
	}))
	presets.POST("", dramaRoute(svc, 0, func(c *gin.Context, userID string) (any, error) {
		req, err := decodeDramaSettingsPreset(c)
		if err != nil {
			return nil, err
		}
		return svc.CreateDramaSettingsPreset(userID, req)
	}))
	presets.PATCH("/:presetId", dramaRoute(svc, 0, func(c *gin.Context, userID string) (any, error) {
		var req struct {
			Name string `json:"name"`
		}
		if err := decodeAgentJSON(c, &req, 4<<10); err != nil {
			return nil, service.BadAuthRequest("设置方案重命名请求格式错误")
		}
		return svc.RenameDramaSettingsPreset(userID, c.Param("presetId"), req.Name)
	}))
	presets.DELETE("/:presetId", dramaRoute(svc, 0, func(c *gin.Context, userID string) (any, error) {
		return gin.H{"deleted": true}, svc.DeleteDramaSettingsPreset(userID, c.Param("presetId"))
	}))
}
