package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"yingce/backend/internal/auth"
	"yingce/backend/internal/database"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
)

func TestAgentEventReplayDrainsBeforeTerminalSnapshot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := database.Open(database.Config{Driver: "sqlite", DSN: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	connection.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = connection.Close() })
	if err := database.MigrateSchema(db); err != nil {
		t.Fatal(err)
	}
	const user, run, total = "replay-user", "replay-run", 1003
	for _, row := range []any{
		&model.User{ID: user, Username: user, Role: model.UserRoleUser, Status: model.UserStatusActive},
		&model.AuthSession{ID: "replay-session", UserID: user, TokenHash: auth.HashToken("test-token"), ExpiresAt: time.Now().Add(time.Hour)},
		&model.Task{ID: run, UserID: user, Operation: "cloud_agent", Status: model.TaskStatusSucceeded, InputJSON: "{}"},
		&model.CloudAgentExecution{ID: run, UserID: user, Status: "completed", Revision: 1, EventCount: total, CheckpointVersion: 2, StateJSON: "{}"},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	records := make([]model.CloudAgentEventRecord, 0, total)
	for seq := 1; seq <= total; seq++ {
		value := fmt.Sprintf(`{"runId":%q,"eventId":"%s:%d","seq":%d,"type":"text","payload":{}}`, run, run, seq, seq)
		records = append(records, model.CloudAgentEventRecord{RunID: run, UserID: user, Sequence: seq, EventJSON: value})
	}
	if err := db.CreateInBatches(records, 100).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	RegisterAgentRoutes(router.Group("/api"), service.New(repository.New(db), t.TempDir()))
	ids := regexp.MustCompile(`(?m)^id: (\d+)$`)
	for _, cursor := range []int{0, 1, 502, total} {
		t.Run(fmt.Sprint(cursor), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/agent/runs/"+run+"/events", nil)
			req.Header.Set("Last-Event-ID", fmt.Sprint(cursor))
			req.AddCookie(&http.Cookie{Name: service.SessionCookieName, Value: "replay-session.test-token"})
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)
			body := recorder.Body.String()
			matches := ids.FindAllStringSubmatch(body, -1)
			if recorder.Code != http.StatusOK || len(matches) != total-cursor || strings.Count(body, "event: run_snapshot") != 1 || strings.Contains(body, "event: error") {
				t.Fatalf("cursor %d produced status %d and %d events", cursor, recorder.Code, len(matches))
			}
			for index, match := range matches {
				if match[1] != fmt.Sprint(cursor+index+1) {
					t.Fatalf("event %d has id %s", index, match[1])
				}
			}
		})
	}
}
