package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	SMSActivationStatusWaiting  = "waiting"
	SMSActivationStatusReceived = "received"
	SMSActivationStatusExpired  = "expired"
	SMSActivationStatusCanceled = "canceled"
	SMSActivationStatusError    = "error"
)

var (
	ErrSMSActivationNotFound            = infraerrors.NotFound("SMS_ACTIVATION_NOT_FOUND", "sms activation not found")
	ErrInsufficientSMSActivationCredits = infraerrors.BadRequest("INSUFFICIENT_SMS_ACTIVATION_CREDITS", "insufficient sms activation credits")
	ErrSMSActivationProviderUnavailable = infraerrors.ServiceUnavailable("SMS_ACTIVATION_PROVIDER_UNAVAILABLE", "sms activation provider unavailable")
)

type SMSActivation struct {
	ID             int64
	UserID         int64
	ActivationID   string
	Service        string
	Country        string
	PhoneNumber    string
	SMSCode        string
	Status         string
	CreditCost     int
	CreditRefunded bool
	RawResponse    string
	ErrorMessage   string
	ExpiresAt      time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type SMSActivationConfig struct {
	APIKey               string
	BaseURL              string
	DefaultCountry       string
	AllowedServices      []string
	AllowedCountries     []string
	MaxPrice             float64
	ActivationTTL        time.Duration
	TimeoutRefundEnabled bool
}

type SMSActivationRepository interface {
	Create(ctx context.Context, activation *SMSActivation) error
	GetByIDForUser(ctx context.Context, id, userID int64) (*SMSActivation, error)
	Update(ctx context.Context, activation *SMSActivation) error
	ListByUser(ctx context.Context, userID int64, limit int) ([]SMSActivation, error)
}

type GrizzlySMSClient interface {
	RequestNumber(ctx context.Context, req GrizzlySMSNumberRequest) (*GrizzlySMSNumber, error)
	GetStatus(ctx context.Context, activationID string) (*GrizzlySMSStatus, error)
	SetStatus(ctx context.Context, activationID string, status int) error
}

type GrizzlySMSNumberRequest struct {
	Service  string
	Country  string
	MaxPrice float64
}

type GrizzlySMSNumber struct {
	ActivationID string
	PhoneNumber  string
	RawResponse  string
}

type GrizzlySMSStatus struct {
	Status      string
	Code        string
	RawResponse string
}

type SMSActivationService struct {
	repo        SMSActivationRepository
	userRepo    UserRepository
	client      GrizzlySMSClient
	config      SMSActivationConfig
	settingRepo SettingRepository
	now         func() time.Time
}

func NewSMSActivationService(repo SMSActivationRepository, userRepo UserRepository, client GrizzlySMSClient, cfg SMSActivationConfig) *SMSActivationService {
	cfg = normalizeSMSActivationConfig(cfg)
	return &SMSActivationService{repo: repo, userRepo: userRepo, client: client, config: cfg, now: time.Now}
}

func (s *SMSActivationService) WithSettingRepository(repo SettingRepository) *SMSActivationService {
	s.settingRepo = repo
	return s
}

func (s *SMSActivationService) RequestNumber(ctx context.Context, userID int64, serviceCode, country string, maxPrice float64) (*SMSActivation, error) {
	if s.repo == nil || s.userRepo == nil || s.client == nil {
		return nil, ErrSMSActivationProviderUnavailable
	}
	runtimeConfig := s.runtimeConfig(ctx)
	serviceCode = strings.TrimSpace(serviceCode)
	country = strings.TrimSpace(country)
	if serviceCode == "" {
		return nil, infraerrors.BadRequest("SMS_ACTIVATION_SERVICE_REQUIRED", "service is required")
	}
	if country == "" {
		country = runtimeConfig.DefaultCountry
	}
	if err := s.validateAllowed("service", serviceCode, runtimeConfig.AllowedServices); err != nil {
		return nil, err
	}
	if err := s.validateAllowed("country", country, runtimeConfig.AllowedCountries); err != nil {
		return nil, err
	}
	if runtimeConfig.MaxPrice > 0 && maxPrice > runtimeConfig.MaxPrice {
		return nil, infraerrors.BadRequest("SMS_ACTIVATION_MAX_PRICE_EXCEEDED", "max price exceeds configured limit")
	}

	if err := s.userRepo.UpdateSMSActivationCredits(ctx, userID, -1); err != nil {
		return nil, err
	}

	number, err := s.client.RequestNumber(ctx, GrizzlySMSNumberRequest{Service: serviceCode, Country: country, MaxPrice: maxPrice})
	if err != nil {
		_ = s.userRepo.UpdateSMSActivationCredits(ctx, userID, 1)
		return nil, err
	}

	activation := &SMSActivation{
		UserID:       userID,
		ActivationID: number.ActivationID,
		Service:      serviceCode,
		Country:      country,
		PhoneNumber:  number.PhoneNumber,
		Status:       SMSActivationStatusWaiting,
		CreditCost:   1,
		RawResponse:  number.RawResponse,
		ExpiresAt:    s.now().Add(runtimeConfig.ActivationTTL),
	}
	if err := s.repo.Create(ctx, activation); err != nil {
		_ = s.userRepo.UpdateSMSActivationCredits(ctx, userID, 1)
		return nil, err
	}
	return activation, nil
}

func (s *SMSActivationService) RefreshStatus(ctx context.Context, userID, activationID int64) (*SMSActivation, error) {
	if s.repo == nil {
		return nil, ErrSMSActivationProviderUnavailable
	}
	activation, err := s.repo.GetByIDForUser(ctx, activationID, userID)
	if err != nil {
		return nil, err
	}
	if activation.Status == SMSActivationStatusReceived || activation.Status == SMSActivationStatusCanceled || activation.Status == SMSActivationStatusExpired {
		return activation, nil
	}
	if !activation.ExpiresAt.IsZero() && !s.now().Before(activation.ExpiresAt) {
		return s.expireAndMaybeRefund(ctx, activation)
	}
	if s.client == nil {
		return activation, nil
	}
	status, err := s.client.GetStatus(ctx, activation.ActivationID)
	if err != nil {
		return nil, err
	}
	activation.RawResponse = status.RawResponse
	if status.Code != "" {
		activation.SMSCode = status.Code
		activation.Status = SMSActivationStatusReceived
		if err := s.repo.Update(ctx, activation); err != nil {
			return nil, err
		}
	}
	return activation, nil
}

func (s *SMSActivationService) expireAndMaybeRefund(ctx context.Context, activation *SMSActivation) (*SMSActivation, error) {
	activation.Status = SMSActivationStatusExpired
	if s.config.TimeoutRefundEnabled && !activation.CreditRefunded && activation.CreditCost > 0 && s.userRepo != nil {
		if err := s.userRepo.UpdateSMSActivationCredits(ctx, activation.UserID, activation.CreditCost); err != nil {
			return nil, err
		}
		activation.CreditRefunded = true
	}
	if err := s.repo.Update(ctx, activation); err != nil {
		return nil, err
	}
	return activation, nil
}

func (s *SMSActivationService) ListUserActivations(ctx context.Context, userID int64, limit int) ([]SMSActivation, error) {
	if s.repo == nil {
		return nil, ErrSMSActivationProviderUnavailable
	}
	return s.repo.ListByUser(ctx, userID, limit)
}

func normalizeSMSActivationConfig(cfg SMSActivationConfig) SMSActivationConfig {
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	cfg.BaseURL = strings.TrimSpace(cfg.BaseURL)
	cfg.DefaultCountry = strings.TrimSpace(cfg.DefaultCountry)
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.grizzlysms.com/stubs/handler_api.php"
	}
	if cfg.ActivationTTL <= 0 {
		cfg.ActivationTTL = 20 * time.Minute
	}
	return cfg
}

func (s *SMSActivationService) runtimeConfig(ctx context.Context) SMSActivationConfig {
	cfg := normalizeSMSActivationConfig(s.config)
	if s.settingRepo == nil {
		return cfg
	}
	settings, err := s.settingRepo.GetMultiple(ctx, []string{
		SettingKeySMSActivationAPIKey,
		SettingKeySMSActivationBaseURL,
		SettingKeySMSActivationDefaultCountry,
		SettingKeySMSActivationAllowedServices,
		SettingKeySMSActivationAllowedCountries,
		SettingKeySMSActivationMaxPrice,
		SettingKeySMSActivationActivationTTLMinutes,
		SettingKeySMSActivationTimeoutRefundEnabled,
	})
	if err != nil {
		return cfg
	}
	if value, ok := settings[SettingKeySMSActivationAPIKey]; ok {
		cfg.APIKey = strings.TrimSpace(value)
	}
	if value, ok := settings[SettingKeySMSActivationBaseURL]; ok {
		cfg.BaseURL = strings.TrimSpace(value)
	}
	if value, ok := settings[SettingKeySMSActivationDefaultCountry]; ok {
		cfg.DefaultCountry = strings.TrimSpace(value)
	}
	if value, ok := settings[SettingKeySMSActivationAllowedServices]; ok {
		cfg.AllowedServices = splitCommaSetting(value)
	}
	if value, ok := settings[SettingKeySMSActivationAllowedCountries]; ok {
		cfg.AllowedCountries = splitCommaSetting(value)
	}
	if value, ok := settings[SettingKeySMSActivationMaxPrice]; ok {
		if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil && parsed >= 0 {
			cfg.MaxPrice = parsed
		}
	}
	if value, ok := settings[SettingKeySMSActivationActivationTTLMinutes]; ok {
		if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && parsed > 0 {
			cfg.ActivationTTL = time.Duration(parsed) * time.Minute
		}
	}
	if value, ok := settings[SettingKeySMSActivationTimeoutRefundEnabled]; ok {
		cfg.TimeoutRefundEnabled = strings.TrimSpace(value) == "true"
	}
	return normalizeSMSActivationConfig(cfg)
}

func splitCommaSetting(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if value := strings.TrimSpace(part); value != "" {
			out = append(out, value)
		}
	}
	return out
}

func (s *SMSActivationService) validateAllowed(kind, value string, allowed []string) error {
	if len(allowed) == 0 || value == "" || strings.EqualFold(value, "any") {
		return nil
	}
	for _, item := range allowed {
		if strings.EqualFold(strings.TrimSpace(item), value) {
			return nil
		}
	}
	return infraerrors.BadRequest("SMS_ACTIVATION_"+strings.ToUpper(kind)+"_NOT_ALLOWED", kind+" is not allowed")
}

type HTTPGrizzlySMSClient struct {
	apiKey     string
	baseURL    string
	settingRepo SettingRepository
	client     *http.Client
}

func NewHTTPGrizzlySMSClient(apiKey, baseURL string) *HTTPGrizzlySMSClient {
	if baseURL == "" {
		baseURL = "https://api.grizzlysms.com/stubs/handler_api.php"
	}
	return &HTTPGrizzlySMSClient{apiKey: strings.TrimSpace(apiKey), baseURL: baseURL, client: &http.Client{Timeout: 15 * time.Second}}
}

func (c *HTTPGrizzlySMSClient) WithSettingRepository(repo SettingRepository) *HTTPGrizzlySMSClient {
	c.settingRepo = repo
	return c
}

func (c *HTTPGrizzlySMSClient) RequestNumber(ctx context.Context, req GrizzlySMSNumberRequest) (*GrizzlySMSNumber, error) {
	values := url.Values{}
	values.Set("action", "getNumber")
	values.Set("service", req.Service)
	if req.Country != "" {
		values.Set("country", req.Country)
	}
	if req.MaxPrice > 0 {
		values.Set("maxPrice", fmt.Sprintf("%.6f", req.MaxPrice))
	}
	body, err := c.do(ctx, values)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(strings.TrimSpace(body), ":")
	if len(parts) >= 3 && parts[0] == "ACCESS_NUMBER" {
		return &GrizzlySMSNumber{ActivationID: parts[1], PhoneNumber: parts[2], RawResponse: body}, nil
	}
	return nil, mapGrizzlyError(body)
}

func (c *HTTPGrizzlySMSClient) GetStatus(ctx context.Context, activationID string) (*GrizzlySMSStatus, error) {
	values := url.Values{}
	values.Set("action", "getStatus")
	values.Set("id", activationID)
	body, err := c.do(ctx, values)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(body)
	if strings.HasPrefix(trimmed, "STATUS_OK:") {
		return &GrizzlySMSStatus{Status: "ok", Code: strings.TrimPrefix(trimmed, "STATUS_OK:"), RawResponse: body}, nil
	}
	return &GrizzlySMSStatus{Status: trimmed, RawResponse: body}, nil
}

func (c *HTTPGrizzlySMSClient) SetStatus(ctx context.Context, activationID string, status int) error {
	values := url.Values{}
	values.Set("action", "setStatus")
	values.Set("id", activationID)
	values.Set("status", fmt.Sprintf("%d", status))
	_, err := c.do(ctx, values)
	return err
}

func (c *HTTPGrizzlySMSClient) do(ctx context.Context, values url.Values) (string, error) {
	apiKey, baseURL := c.runtimeCredentials(ctx)
	if apiKey == "" {
		return "", infraerrors.BadRequest("SMS_ACTIVATION_API_KEY_MISSING", "sms activation api key is not configured")
	}
	values.Set("api_key", apiKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"?"+values.Encode(), nil)
	if err != nil {
		return "", err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return "", ErrSMSActivationProviderUnavailable
	}
	defer func() { _ = resp.Body.Close() }()
	limited := io.LimitReader(resp.Body, 8*1024)
	bodyBytes, err := io.ReadAll(limited)
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", ErrSMSActivationProviderUnavailable
	}
	return string(bodyBytes), nil
}

func (c *HTTPGrizzlySMSClient) runtimeCredentials(ctx context.Context) (string, string) {
	apiKey := strings.TrimSpace(c.apiKey)
	baseURL := strings.TrimSpace(c.baseURL)
	if c.settingRepo != nil {
		values, err := c.settingRepo.GetMultiple(ctx, []string{SettingKeySMSActivationAPIKey, SettingKeySMSActivationBaseURL})
		if err == nil {
			if value := strings.TrimSpace(values[SettingKeySMSActivationAPIKey]); value != "" {
				apiKey = value
			}
			if value := strings.TrimSpace(values[SettingKeySMSActivationBaseURL]); value != "" {
				baseURL = value
			}
		}
	}
	if baseURL == "" {
		baseURL = "https://api.grizzlysms.com/stubs/handler_api.php"
	}
	return apiKey, baseURL
}

var grizzlyCodeRegexp = regexp.MustCompile(`\d{3,8}`)

func ExtractSMSCode(text string) string {
	return grizzlyCodeRegexp.FindString(text)
}

func mapGrizzlyError(raw string) error {
	trimmed := strings.TrimSpace(raw)
	switch trimmed {
	case "BAD_KEY":
		return infraerrors.BadRequest("SMS_ACTIVATION_BAD_KEY", "invalid sms activation api key")
	case "NO_BALANCE":
		return infraerrors.ServiceUnavailable("SMS_ACTIVATION_NO_PROVIDER_BALANCE", "sms activation provider balance is insufficient")
	case "NO_NUMBERS":
		return infraerrors.NotFound("SMS_ACTIVATION_NO_NUMBERS", "no phone numbers available")
	case "SERVICE_UNAVAILABLE_REGION":
		return infraerrors.ServiceUnavailable("SMS_ACTIVATION_SERVICE_UNAVAILABLE_REGION", "sms activation service unavailable in this region")
	}
	if strings.Contains(trimmed, "prohibited") {
		return infraerrors.BadRequest("SMS_ACTIVATION_SERVICE_PROHIBITED", "sms activation service is prohibited")
	}
	if trimmed == "" {
		return ErrSMSActivationProviderUnavailable
	}
	return errors.New(trimmed)
}
