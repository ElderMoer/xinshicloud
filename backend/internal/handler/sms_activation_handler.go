package handler

import (
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

type SMSActivationHandler struct {
	smsService *service.SMSActivationService
}

func NewSMSActivationHandler(smsService *service.SMSActivationService) *SMSActivationHandler {
	return &SMSActivationHandler{smsService: smsService}
}

type requestSMSNumberRequest struct {
	Service  string  `json:"service" binding:"required"`
	Country  string  `json:"country"`
	MaxPrice float64 `json:"max_price"`
}

func (h *SMSActivationHandler) RequestNumber(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	var req requestSMSNumberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	activation, err := h.smsService.RequestNumber(c.Request.Context(), subject.UserID, req.Service, req.Country, req.MaxPrice)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, smsActivationResponseFromService(activation))
}

func (h *SMSActivationHandler) RefreshStatus(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid activation ID")
		return
	}
	activation, err := h.smsService.RefreshStatus(c.Request.Context(), subject.UserID, id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, smsActivationResponseFromService(activation))
}

func (h *SMSActivationHandler) List(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	limit := 25
	if raw := c.Query("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	items, err := h.smsService.ListUserActivations(c.Request.Context(), subject.UserID, limit)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	out := make([]smsActivationResponse, 0, len(items))
	for i := range items {
		out = append(out, *smsActivationResponseFromService(&items[i]))
	}
	response.Success(c, out)
}

type smsActivationResponse struct {
	ID             int64  `json:"id"`
	ActivationID   string `json:"activation_id"`
	Service        string `json:"service"`
	Country        string `json:"country"`
	PhoneNumber    string `json:"phone_number"`
	SMSCode        string `json:"sms_code,omitempty"`
	Status         string `json:"status"`
	CreditCost     int    `json:"credit_cost"`
	CreditRefunded bool   `json:"credit_refunded"`
	ExpiresAt      string `json:"expires_at"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

func smsActivationResponseFromService(a *service.SMSActivation) *smsActivationResponse {
	if a == nil {
		return nil
	}
	return &smsActivationResponse{
		ID:             a.ID,
		ActivationID:   a.ActivationID,
		Service:        a.Service,
		Country:        a.Country,
		PhoneNumber:    a.PhoneNumber,
		SMSCode:        a.SMSCode,
		Status:         a.Status,
		CreditCost:     a.CreditCost,
		CreditRefunded: a.CreditRefunded,
		ExpiresAt:      a.ExpiresAt.Format(time.RFC3339),
		CreatedAt:      a.CreatedAt.Format(time.RFC3339),
		UpdatedAt:      a.UpdatedAt.Format(time.RFC3339),
	}
}
