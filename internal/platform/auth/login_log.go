package auth

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"sslplatform/internal/platform/bind"
	"sslplatform/internal/platform/domain"
	"sslplatform/internal/platform/errors"
	"sslplatform/internal/platform/response"
)

type LoginLog struct {
	ID        uint      `json:"id" gorm:"primaryKey"`
	TenantID  uint      `json:"-" gorm:"index:login_tenant_time;not null"`
	CreatedAt time.Time `json:"createdAt" gorm:"index:login_tenant_time"`
	UserID    uint      `json:"userId"`
	Username  string    `json:"username"`
	IP        string    `json:"ip"`
	UserAgent string    `json:"userAgent"`
	Success   bool      `json:"success"`
	Reason    string    `json:"reason"`
}

type LoginLogSearch struct {
	Page     int        `json:"page"`
	Size     int        `json:"size"`
	Username string     `json:"username"`
	Success  *bool      `json:"success"`
	From     *time.Time `json:"from"`
	Until    *time.Time `json:"until"`
}

// 认证前只能根据已查到的账号确定租户。
func (r *Repository) recordLogin(ctx context.Context, user *User, ip, agent string, loginErr error) {
	logCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	ua := []rune(strings.ToValidUTF8(agent, ""))
	if len(ua) > 512 {
		ua = ua[:512]
	}
	row := LoginLog{TenantID: user.TenantID, UserID: user.ID, Username: user.Username, IP: ip, UserAgent: string(ua), Success: loginErr == nil}
	switch {
	case apperror.IsCode(loginErr, 401):
		row.Reason = "凭据错误"
	case apperror.IsCode(loginErr, 403):
		row.Reason = "账号或租户已停用"
	case loginErr != nil:
		row.Reason = "认证服务异常"
	}
	if err := r.db.WithContext(logCtx).Create(&row).Error; err != nil {
		slog.Error("登录日志写入失败", "userId", user.ID, "err", err)
	}
}

func (r *Repository) loginLogs(ctx context.Context, tenant uint, in LoginLogSearch) (response.PageResponse[LoginLog], error) {
	page, size := domain.Norm(in.Page, in.Size)
	q := r.db.WithContext(ctx).Model(&LoginLog{}).Where("tenant_id = ?", tenant)
	if name := strings.TrimSpace(in.Username); name != "" {
		q = q.Where("username LIKE ?", "%"+name+"%")
	}
	if in.Success != nil {
		q = q.Where("success = ?", *in.Success)
	}
	if in.From != nil {
		q = q.Where("created_at >= ?", in.From.Local())
	}
	if in.Until != nil {
		q = q.Where("created_at < ?", in.Until.Local())
	}
	var total int64
	var rows []LoginLog
	if err := q.Count(&total).Error; err != nil {
		return response.PageResponse[LoginLog]{}, err
	}
	err := q.Order("created_at desc, id desc").Limit(size).Offset((page - 1) * size).Find(&rows).Error
	return response.PageOf(rows, page, size, total), err
}

func (s *Resource) LoginLogs(ctx context.Context, in *LoginLogSearch) (response.PageResponse[LoginLog], error) {
	scope, err := domain.Must(ctx)
	if err != nil {
		return response.PageResponse[LoginLog]{}, err
	}
	if in == nil || (in.From != nil && in.Until != nil && !in.From.Before(*in.Until)) {
		return response.PageResponse[LoginLog]{}, apperror.New(400, "登录时间范围无效")
	}
	return s.repo.loginLogs(ctx, scope.TenantID, *in)
}

func (c *Controller) LoginLogs(ctx *gin.Context) {
	var req LoginLogSearch
	if err := bind.JSON(ctx, &req); err != nil {
		response.HandleError(ctx, err)
		return
	}
	out, err := c.svc.LoginLogs(ctx.Request.Context(), &req)
	if err != nil {
		response.HandleError(ctx, err)
		return
	}
	response.SuccessPage(ctx, out)
}
