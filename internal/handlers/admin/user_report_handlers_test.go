package admin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"bbs-go/internal/models"
	"bbs-go/internal/models/constants"
	"bbs-go/internal/pkg/idcodec"

	"github.com/gin-gonic/gin"
)

func TestUserReportDetailSanitizesStoredHTML(t *testing.T) {
	idcodec.Init(1)
	db := setupAdminCategoryTestDB(t)
	if err := db.AutoMigrate(&models.Topic{}, &models.Article{}, &models.Comment{}, &models.UserReport{}); err != nil {
		t.Fatal(err)
	}

	const safeHTML = `<p><strong>Preview</strong><img src="/uploads/example.png" alt="Example"></p>`
	const storedHTML = `<p><strong>Preview</strong><img src="/uploads/example.png" alt="Example" onclick="preview"></p>`
	const text = "<strong>Literal text</strong>"

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/api/admin/user-report/:id", UserReportDetail)

	tests := []struct {
		name        string
		targetType  string
		contentType constants.ContentType
		id          int64
		record      interface{}
		want        string
	}{
		{"topic", "topic", constants.ContentTypeHtml, 1, &models.Topic{
			Model: models.Model{Id: 1}, Content: storedHTML, ContentType: constants.ContentTypeHtml,
		}, safeHTML},
		{"article", "article", constants.ContentTypeHtml, 2, &models.Article{
			Model: models.Model{Id: 2}, Content: storedHTML, ContentType: constants.ContentTypeHtml,
		}, safeHTML},
		{"comment", "comment", constants.ContentTypeHtml, 3, &models.Comment{
			Model: models.Model{Id: 3}, Content: storedHTML, ContentType: constants.ContentTypeHtml,
		}, safeHTML},
		{"plain text", "topic", constants.ContentTypeText, 4, &models.Topic{
			Model: models.Model{Id: 4}, Content: text, ContentType: constants.ContentTypeText,
		}, text},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Insert directly to represent content saved before the fix.
			if err := db.Create(tt.record).Error; err != nil {
				t.Fatal(err)
			}
			report := models.UserReport{DataType: tt.targetType, DataId: tt.id}
			if err := db.Create(&report).Error; err != nil {
				t.Fatal(err)
			}

			w := httptest.NewRecorder()
			path := "/api/admin/user-report/" + strconv.FormatInt(report.Id, 10)
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
			var response struct {
				Success bool
				Data    struct {
					Target struct {
						Content     string
						ContentType constants.ContentType
					}
				}
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if w.Code != http.StatusOK || !response.Success {
				t.Fatalf("unexpected response: %d %s", w.Code, w.Body.String())
			}
			target := response.Data.Target
			if target.ContentType != tt.contentType || target.Content != tt.want {
				t.Fatalf("got %s %q, want %s %q", target.ContentType, target.Content, tt.contentType, tt.want)
			}
		})
	}
}
