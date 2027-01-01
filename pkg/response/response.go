package response

import (
	"github.com/gofiber/fiber/v2"
)

// OffsetMeta menyimpan metadata pagination berbasis offset.
type OffsetMeta struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

// CursorMeta menyimpan metadata pagination berbasis cursor.
type CursorMeta struct {
	NextCursor *string `json:"nextCursor,omitempty"`
	Limit      int     `json:"limit"`
	HasMore    bool    `json:"hasMore"`
}

// SuccessEnvelope adalah format standar respons sukses API.
type SuccessEnvelope struct {
	Success bool `json:"success"`
	Data    any  `json:"data"`
	Meta    any  `json:"meta,omitempty"`
}

// ErrorDetail memuat kode error terstruktur dan pesan ramah pengguna dalam Bahasa Indonesia.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrorEnvelope adalah format standar respons error API.
type ErrorEnvelope struct {
	Success bool        `json:"success"`
	Error   ErrorDetail `json:"error"`
}

// Success mengirim respons JSON sukses standar.
func Success(c *fiber.Ctx, status int, data, meta any) error {
	return c.Status(status).JSON(SuccessEnvelope{
		Success: true,
		Data:    data,
		Meta:    meta,
	})
}

// OK mengirim respons JSON 200 tanpa metadata.
func OK(c *fiber.Ctx, data any) error {
	return Success(c, fiber.StatusOK, data, nil)
}

// OKWithMeta mengirim respons JSON 200 beserta metadata pagination (offset atau cursor).
func OKWithMeta(c *fiber.Ctx, data, meta any) error {
	return Success(c, fiber.StatusOK, data, meta)
}

// Error mengirim respons JSON error standar dengan pesan Bahasa Indonesia.
func Error(c *fiber.Ctx, status int, code, message string) error {
	return c.Status(status).JSON(ErrorEnvelope{
		Success: false,
		Error: ErrorDetail{
			Code:    code,
			Message: message,
		},
	})
}
