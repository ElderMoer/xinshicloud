//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/stretchr/testify/require"
)

type smsCreditUserRepoStub struct {
	*userRepoStub
	creditUpdates []int
}

func (s *smsCreditUserRepoStub) UpdateSMSActivationCredits(_ context.Context, userID int64, delta int) error {
	s.creditUpdates = append(s.creditUpdates, delta)
	if s.userRepoStub != nil && s.userRepoStub.user != nil {
		s.userRepoStub.user.SMSActivationCredits += delta
	}
	return nil
}

type smsRedeemRepoStub struct {
	code *RedeemCode
}

func (s *smsRedeemRepoStub) Create(_ context.Context, code *RedeemCode) error { return nil }
func (s *smsRedeemRepoStub) CreateBatch(_ context.Context, codes []RedeemCode) error { return nil }
func (s *smsRedeemRepoStub) GetByID(_ context.Context, id int64) (*RedeemCode, error) {
	if s.code == nil || s.code.ID != id {
		return nil, ErrRedeemCodeNotFound
	}
	clone := *s.code
	return &clone, nil
}
func (s *smsRedeemRepoStub) GetByCode(_ context.Context, code string) (*RedeemCode, error) {
	if s.code == nil || s.code.Code != code {
		return nil, ErrRedeemCodeNotFound
	}
	clone := *s.code
	return &clone, nil
}
func (s *smsRedeemRepoStub) Update(_ context.Context, code *RedeemCode) error { return nil }
func (s *smsRedeemRepoStub) Delete(_ context.Context, id int64) error { return nil }
func (s *smsRedeemRepoStub) Use(_ context.Context, id, userID int64) error {
	if s.code == nil || s.code.ID != id || s.code.Status != StatusUnused {
		return ErrRedeemCodeUsed
	}
	now := time.Now()
	s.code.Status = StatusUsed
	s.code.UsedBy = &userID
	s.code.UsedAt = &now
	return nil
}
func (s *smsRedeemRepoStub) List(_ context.Context, params pagination.PaginationParams) ([]RedeemCode, *pagination.PaginationResult, error) {
	return nil, nil, nil
}
func (s *smsRedeemRepoStub) ListWithFilters(_ context.Context, params pagination.PaginationParams, codeType, status, search string) ([]RedeemCode, *pagination.PaginationResult, error) {
	return nil, nil, nil
}
func (s *smsRedeemRepoStub) ListByUser(_ context.Context, userID int64, limit int) ([]RedeemCode, error) {
	return nil, nil
}
func (s *smsRedeemRepoStub) ListByUserPaginated(_ context.Context, userID int64, params pagination.PaginationParams, codeType string) ([]RedeemCode, *pagination.PaginationResult, error) {
	return nil, nil, nil
}
func (s *smsRedeemRepoStub) SumPositiveBalanceByUser(_ context.Context, userID int64) (float64, error) {
	return 0, nil
}

func TestRedeemSMSActivationCodeAddsCredits(t *testing.T) {
	ctx := context.Background()
	userRepo := &smsCreditUserRepoStub{userRepoStub: &userRepoStub{user: &User{ID: 7, Email: "sms@example.com"}}}
	redeemRepo := &smsRedeemRepoStub{code: &RedeemCode{
		ID:     101,
		Code:   "SMS-3",
		Type:   RedeemTypeSMSActivation,
		Value:  3,
		Status: StatusUnused,
	}}

	svc := NewRedeemService(redeemRepo, userRepo, nil, nil, nil, nil, nil)

	result, err := svc.Redeem(ctx, 7, "SMS-3")

	require.NoError(t, err)
	require.Equal(t, RedeemTypeSMSActivation, result.Type)
	require.Equal(t, []int{3}, userRepo.creditUpdates)
	require.Equal(t, 3, userRepo.user.SMSActivationCredits)
}

type smsActivationRepoStub struct {
	activation *SMSActivation
	updated    *SMSActivation
}

func (s *smsActivationRepoStub) Create(_ context.Context, activation *SMSActivation) error {
	clone := *activation
	if clone.ID == 0 {
		clone.ID = 1
	}
	s.activation = &clone
	*activation = clone
	return nil
}

func (s *smsActivationRepoStub) GetByIDForUser(_ context.Context, id, userID int64) (*SMSActivation, error) {
	if s.activation == nil || s.activation.ID != id || s.activation.UserID != userID {
		return nil, ErrSMSActivationNotFound
	}
	clone := *s.activation
	return &clone, nil
}

func (s *smsActivationRepoStub) Update(_ context.Context, activation *SMSActivation) error {
	clone := *activation
	s.updated = &clone
	s.activation = &clone
	return nil
}

func (s *smsActivationRepoStub) ListByUser(_ context.Context, userID int64, limit int) ([]SMSActivation, error) {
	if s.activation == nil || s.activation.UserID != userID {
		return nil, nil
	}
	return []SMSActivation{*s.activation}, nil
}

type smsActivationSettingRepoStub struct {
	values map[string]string
}

func (s *smsActivationSettingRepoStub) Get(context.Context, string) (*Setting, error) { return nil, ErrSettingNotFound }
func (s *smsActivationSettingRepoStub) GetValue(_ context.Context, key string) (string, error) {
	if value, ok := s.values[key]; ok {
		return value, nil
	}
	return "", ErrSettingNotFound
}
func (s *smsActivationSettingRepoStub) Set(_ context.Context, key, value string) error {
	if s.values == nil {
		s.values = make(map[string]string)
	}
	s.values[key] = value
	return nil
}
func (s *smsActivationSettingRepoStub) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	for _, key := range keys {
		if value, ok := s.values[key]; ok {
			out[key] = value
		}
	}
	return out, nil
}
func (s *smsActivationSettingRepoStub) SetMultiple(_ context.Context, values map[string]string) error {
	if s.values == nil {
		s.values = make(map[string]string)
	}
	for key, value := range values {
		s.values[key] = value
	}
	return nil
}
func (s *smsActivationSettingRepoStub) GetAll(context.Context) (map[string]string, error) { return s.values, nil }
func (s *smsActivationSettingRepoStub) Delete(_ context.Context, key string) error {
	delete(s.values, key)
	return nil
}

type smsNumberClientStub struct {
	lastRequest GrizzlySMSNumberRequest
}

func (s *smsNumberClientStub) RequestNumber(_ context.Context, req GrizzlySMSNumberRequest) (*GrizzlySMSNumber, error) {
	s.lastRequest = req
	return &GrizzlySMSNumber{ActivationID: "act-1", PhoneNumber: "+123456789", RawResponse: "ACCESS_NUMBER:act-1:+123456789"}, nil
}

func (s *smsNumberClientStub) GetStatus(context.Context, string) (*GrizzlySMSStatus, error) {
	return &GrizzlySMSStatus{Status: SMSActivationStatusWaiting}, nil
}

func (s *smsNumberClientStub) SetStatus(context.Context, string, int) error { return nil }

func TestSMSActivationRequestNumberUsesRuntimeSettingOverrides(t *testing.T) {
	ctx := context.Background()
	userRepo := &smsCreditUserRepoStub{userRepoStub: &userRepoStub{user: &User{ID: 7, SMSActivationCredits: 2}}}
	repo := &smsActivationRepoStub{}
	client := &smsNumberClientStub{}
	settings := &smsActivationSettingRepoStub{values: map[string]string{
		SettingKeySMSActivationDefaultCountry: "CN",
		SettingKeySMSActivationMaxPrice:       "0.5",
	}}
	svc := NewSMSActivationService(repo, userRepo, client, SMSActivationConfig{DefaultCountry: "US", MaxPrice: 10}).WithSettingRepository(settings)

	activation, err := svc.RequestNumber(ctx, 7, "tg", "", 0.4)

	require.NoError(t, err)
	require.NotNil(t, activation)
	require.Equal(t, "CN", client.lastRequest.Country)
	require.Equal(t, 0.4, client.lastRequest.MaxPrice)
	require.Equal(t, []int{-1}, userRepo.creditUpdates)
}

func TestSMSActivationRequestNumberEmptyRuntimeSettingsOverrideDefaults(t *testing.T) {
	ctx := context.Background()
	userRepo := &smsCreditUserRepoStub{userRepoStub: &userRepoStub{user: &User{ID: 7, SMSActivationCredits: 2}}}
	repo := &smsActivationRepoStub{}
	client := &smsNumberClientStub{}
	settings := &smsActivationSettingRepoStub{values: map[string]string{
		SettingKeySMSActivationDefaultCountry:   "",
		SettingKeySMSActivationAllowedServices:  "",
		SettingKeySMSActivationAllowedCountries: "",
		SettingKeySMSActivationMaxPrice:         "0",
	}}
	svc := NewSMSActivationService(repo, userRepo, client, SMSActivationConfig{
		DefaultCountry:   "US",
		AllowedServices:  []string{"tg"},
		AllowedCountries: []string{"US"},
		MaxPrice:         0.5,
	}).WithSettingRepository(settings)

	activation, err := svc.RequestNumber(ctx, 7, "go", "CN", 1.2)

	require.NoError(t, err)
	require.NotNil(t, activation)
	require.Equal(t, "CN", client.lastRequest.Country)
	require.Equal(t, "go", client.lastRequest.Service)
	require.Equal(t, 1.2, client.lastRequest.MaxPrice)
}

func TestSMSActivationTimeoutRefundsOneCredit(t *testing.T) {
	ctx := context.Background()
	userRepo := &smsCreditUserRepoStub{userRepoStub: &userRepoStub{user: &User{ID: 7, SMSActivationCredits: 0}}}
	repo := &smsActivationRepoStub{activation: &SMSActivation{
		ID:           55,
		UserID:       7,
		ActivationID: "38496653",
		Service:      "tg",
		PhoneNumber:  "66846426435",
		Status:       SMSActivationStatusWaiting,
		CreditCost:   1,
		ExpiresAt:    time.Now().Add(-time.Minute),
	}}
	svc := NewSMSActivationService(repo, userRepo, nil, SMSActivationConfig{TimeoutRefundEnabled: true})

	activation, err := svc.RefreshStatus(ctx, 7, 55)

	require.NoError(t, err)
	require.Equal(t, SMSActivationStatusExpired, activation.Status)
	require.True(t, activation.CreditRefunded)
	require.Equal(t, []int{1}, userRepo.creditUpdates)
}
