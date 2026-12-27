package handler

import "github.com/somnifex/wekbgo/internal/errors"

// AuthErrorResponse 对应认证和密钥访问控制中间件直接返回的错误。
type AuthErrorResponse struct {
	Error string `json:"error"`
}

// ErrorResponse 对应 ErrorHandler 包装后的业务错误。
type ErrorResponse struct {
	Success bool            `json:"success" example:"false"`
	Error   errors.AppError `json:"error"`
}

// Swagger 响应结构与处理器写入的 JSON 对应，具体 data 类型由各操作指定。

// DataResponse is the {"success": true, "data": ...} body.
type DataResponse struct {
	Success bool `json:"success" example:"true"`
	Data    any  `json:"data"`
}

// PageResponse is a page of a list with the total match count.
type PageResponse struct {
	Success  bool  `json:"success" example:"true"`
	Data     any   `json:"data"`
	Total    int64 `json:"total" extensions:"x-agent"`
	Page     int   `json:"page" extensions:"x-agent"`
	PageSize int   `json:"page_size" extensions:"x-agent"`
}

// DataMessageResponse is DataResponse with a human-readable message.
type DataMessageResponse struct {
	Success bool   `json:"success" example:"true"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

// MessageResponse is the {"success": true, "message": ...} body.
type MessageResponse struct {
	Success bool   `json:"success" example:"true" extensions:"x-agent"`
	Message string `json:"message"`
}
