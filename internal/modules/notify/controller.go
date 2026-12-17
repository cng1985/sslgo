package notify

import (
	"context"

	"github.com/gin-gonic/gin"

	"sslplatform/internal/platform/bind"
	"sslplatform/internal/platform/response"
	"sslplatform/internal/platform/routing"
)

func RegisterRouter(r routing.Router, s *Resource) {
	register := func(action, summary string, h gin.HandlerFunc) {
		r.Protected(routing.Meta{Resource: "notification", Action: "manage", Path: "/notification/" + action, Summary: summary}, h)
	}
	register("list", "查看本租户通知渠道和最近投递结果", handle(s.List))
	register("save", "保存通知渠道和凭据", handle(s.Save))
	register("delete", "删除通知渠道", handle(s.Delete))
	register("test", "向已保存的渠道发送一条测试通知", handle(s.Test))
}

func handle[T any](fn func(context.Context, *Request) (response.Response[T], error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req Request
		if err := bind.JSON(c, &req); err != nil {
			response.HandleError(c, err)
			return
		}
		result, err := fn(c.Request.Context(), &req)
		if err != nil {
			response.HandleError(c, err)
			return
		}
		response.SuccessResponse(c, result)
	}
}
