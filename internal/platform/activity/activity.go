package activity

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"sslplatform/internal/platform/bind"
	"sslplatform/internal/platform/domain"
	"sslplatform/internal/platform/response"
	"sslplatform/internal/platform/routing"
)

type Entry struct {
	ID        uint      `json:"id"`
	TenantID  uint      `json:"-" gorm:"index:idx_activity"`
	Kind      string    `json:"kind" gorm:"index:idx_activity"`
	CreatedAt time.Time `json:"createdAt"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Target    string    `json:"target"`
	Detail    string    `json:"detail"`
	IP        string    `json:"ip"`
	Success   bool      `json:"success"`
}

func Audit(db *gorm.DB, m routing.Meta) gin.HandlerFunc {
	return func(c *gin.Context) {
		scope, ok := domain.From(c.Request.Context())
		if !ok || m.Action == "list" || m.Action == "detail" || m.Action == "summary" || m.Action == "profile" || m.Action == "catalog" || strings.HasSuffix(m.Path, "/list") {
			c.Next()
			return
		}
		entry := Entry{Kind: "audit", TenantID: scope.TenantID, Actor: scope.Username, IP: c.ClientIP(), Action: strings.TrimPrefix(m.Path, "/")}
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			entry.Target = c.GetString("auditTarget")
			entry.Detail = c.Request.Method + " " + c.Request.URL.Path
			if err := db.WithContext(ctx).Create(&entry).Error; err != nil {
				slog.Error("操作审计写入失败", "err", err)
			}
		}()
		c.Next()
		entry.Success = c.Writer.Status() >= 200 && c.Writer.Status() < 300 && !c.IsAborted()
	}
}

type ActivitySearch struct {
	Page    int    `json:"page"`
	Size    int    `json:"size"`
	Keyword string `json:"keyword"`
	Success *bool  `json:"success"`
}

func Register(r routing.Router, db *gorm.DB) {
	for _, kind := range []string{"audit", "delivery"} {
		r.Protected(routing.Meta{Resource: kind, Action: "list", Path: "/" + kind + "/list", Summary: "查询本租户操作或通知记录"}, func(c *gin.Context) {
			var req ActivitySearch
			if err := bind.JSON(c, &req); err != nil {
				response.HandleError(c, err)
				return
			}
			out, err := search(c.Request.Context(), db, kind, req)
			if err != nil {
				response.HandleError(c, err)
				return
			}
			response.SuccessPage(c, out)
		})
	}
}
func search(ctx context.Context, db *gorm.DB, kind string, in ActivitySearch) (response.PageResponse[Entry], error) {
	var empty response.PageResponse[Entry]
	scope, err := domain.Must(ctx)
	if err != nil {
		return empty, err
	}
	page, size := domain.Norm(in.Page, in.Size)
	q := db.WithContext(ctx).Model(&Entry{}).Where("tenant_id=? AND kind=?", scope.TenantID, kind)
	if in.Success != nil {
		q = q.Where("success=?", *in.Success)
	}
	if word := strings.TrimSpace(in.Keyword); word != "" {
		like := "%" + word + "%"
		q = q.Where("(actor LIKE ? OR action LIKE ? OR target LIKE ? OR ip LIKE ?)", like, like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return empty, err
	}
	var rows []Entry
	err = q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return response.PageOf(rows, page, size, total), err
}
