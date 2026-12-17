package monitor

import (
	"context"

	"github.com/gin-gonic/gin"

	"sslplatform/internal/platform/bind"
	"sslplatform/internal/platform/response"
	"sslplatform/internal/platform/routing"
)

func RegisterRouter(r routing.Router, s *Resource) {
	r.Protected(routing.Meta{Resource: "monitor", Action: "list", Path: "/monitor/list", Summary: "分页查询 HTTPS 证书监控",
		Fields: []routing.Field{
			{Name: "keyword", Type: "string", Description: "域名关键词"},
			{Name: "status", Type: "string", Description: "pending、healthy、warning、expired、error 或 disabled"},
			{Name: "page", Type: "number", Description: "页码"},
			{Name: "size", Type: "number", Description: "每页条数"},
		},
	}, func(c *gin.Context) {
		var req Search
		if err := bind.JSON(c, &req); err != nil {
			response.HandleError(c, err)
			return
		}
		out, err := s.List(c.Request.Context(), &req)
		if err != nil {
			response.HandleError(c, err)
			return
		}
		response.SuccessPage(c, out)
	})
	r.Protected(routing.Meta{Resource: "monitor", Action: "manage", Path: "/monitor/save", Summary: "新增或修改 HTTPS 监控、间隔和提醒天数",
		Fields: []routing.Field{
			{Name: "id", Type: "number", Description: "更新时传入监控 ID"},
			{Name: "host", Type: "string", Required: true, Description: "公网域名"},
			{Name: "warnDays", Type: "number", Required: true, Description: "提前提醒天数，1–365"},
			{Name: "intervalMinutes", Type: "number", Required: true, Description: "检查间隔分钟数，5–1440"},
			{Name: "enabled", Type: "boolean", Description: "启用自动检查"},
		},
	}, handle(s.Save))
	id := []routing.Field{{Name: "id", Type: "number", Required: true, Description: "监控 ID"}}
	r.Protected(routing.Meta{Resource: "monitor", Action: "manage", Fields: id, Path: "/monitor/delete", Summary: "删除 HTTPS 监控"}, handle(s.Delete))
	r.Protected(routing.Meta{Resource: "monitor", Action: "check", Fields: id, Path: "/monitor/check", Summary: "立即检查 HTTPS 证书"}, handle(s.Check))
}

func handle[T any](fn func(context.Context, *Request) (response.Response[T], error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req Request
		if err := bind.JSON(c, &req); err != nil {
			response.HandleError(c, err)
			return
		}
		out, err := fn(c.Request.Context(), &req)
		if err != nil {
			response.HandleError(c, err)
			return
		}
		response.SuccessResponse(c, out)
	}
}
