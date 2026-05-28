package admin

import (
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

type SMSActivationHandler struct {
	smsService *service.SMSActivationService
}

func NewSMSActivationHandler(smsService *service.SMSActivationService) *SMSActivationHandler {
	return &SMSActivationHandler{smsService: smsService}
}

func (h *SMSActivationHandler) ListForUser(c *gin.Context) {
	userID, err := strconv.ParseInt(c.Param("user_id"), 10, 64)
	if err != nil || userID <= 0 {
		response.BadRequest(c, "Invalid user ID")
		return
	}
	limit := 50
	if raw := c.Query("limit"); raw != "" {
		if parsed, parseErr := strconv.Atoi(raw); parseErr == nil && parsed > 0 && parsed <= 200 {
			limit = parsed
		}
	}
	items, err := h.smsService.ListUserActivations(c.Request.Context(), userID, limit)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]smsActivationAdminResponse, 0, len(items))
	for i := range items {
		out = append(out, smsActivationAdminResponseFromService(&items[i]))
	}
	response.Success(c, out)
}

type smsActivationAdminResponse struct {
	ID             int64  `json:"id"`
	UserID         int64  `json:"user_id"`
	ActivationID   string `json:"activation_id"`
	Service        string `json:"service"`
	Country        string `json:"country"`
	PhoneNumber    string `json:"phone_number"`
	SMSCode        string `json:"sms_code,omitempty"`
	Status         string `json:"status"`
	CreditCost     int    `json:"credit_cost"`
	CreditRefunded bool   `json:"credit_refunded"`
	RawResponse    string `json:"raw_response,omitempty"`
	ErrorMessage   string `json:"error_message,omitempty"`
	ExpiresAt      string `json:"expires_at"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

func smsActivationAdminResponseFromService(a *service.SMSActivation) smsActivationAdminResponse {
	if a == nil {
		return smsActivationAdminResponse{}
	}
	return smsActivationAdminResponse{
		ID:             a.ID,
		UserID:         a.UserID,
		ActivationID:   a.ActivationID,
		Service:        a.Service,
		Country:        a.Country,
		PhoneNumber:    a.PhoneNumber,
		SMSCode:        a.SMSCode,
		Status:         a.Status,
		CreditCost:     a.CreditCost,
		CreditRefunded: a.CreditRefunded,
		RawResponse:    a.RawResponse,
		ErrorMessage:   a.ErrorMessage,
		ExpiresAt:      a.ExpiresAt.Format(time.RFC3339),
		CreatedAt:      a.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      a.UpdatedAt.Format(time.RFC3339),
	}
}
