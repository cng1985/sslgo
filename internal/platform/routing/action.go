package routing

import (
	"context"

	"github.com/gin-gonic/gin"
	"sslplatform/internal/platform/bind"
	"sslplatform/internal/platform/response"
)

func Action[I, O any](fn func(context.Context, *I) (response.Response[O], error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var in I
		if err := bind.JSON(c, &in); err != nil {
			response.HandleError(c, err)
			return
		}
		out, err := fn(c.Request.Context(), &in)
		if err != nil {
			response.HandleError(c, err)
			return
		}
		response.SuccessResponse(c, out)
	}
}
