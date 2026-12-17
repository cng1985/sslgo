package bind

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"

	"github.com/gin-gonic/gin"

	"sslplatform/internal/platform/errors"
)

// JSON 解析请求体。空对象允许通过，字段校验由 Resource 完成。
func JSON(c *gin.Context, dst any) error {
	if c.Request.Body == nil {
		return nil
	}
	raw, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return apperror.New(400, "读取请求失败")
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return apperror.New(400, "请求 JSON 无效")
	}
	var target struct {
		ID     uint `json:"id"`
		RoleID uint `json:"roleId"`
		UserID uint `json:"userId"`
	}
	if json.Unmarshal(raw, &target) == nil {
		if target.ID == 0 {
			target.ID = target.RoleID
		}
		if target.ID == 0 {
			target.ID = target.UserID
		}
		if target.ID == 0 {
			return nil
		}
		c.Set("auditTarget", strconv.FormatUint(uint64(target.ID), 10))
	}
	return nil
}
