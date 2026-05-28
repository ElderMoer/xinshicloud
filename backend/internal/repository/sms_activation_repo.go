package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type smsActivationRepository struct {
	db *sql.DB
}

func NewSMSActivationRepository(db *sql.DB) service.SMSActivationRepository {
	return &smsActivationRepository{db: db}
}

func (r *smsActivationRepository) Create(ctx context.Context, activation *service.SMSActivation) error {
	if activation == nil {
		return nil
	}
	now := time.Now()
	if activation.CreatedAt.IsZero() {
		activation.CreatedAt = now
	}
	activation.UpdatedAt = now
	return r.db.QueryRowContext(ctx, `
		INSERT INTO sms_activations (
			user_id, activation_id, service, country, phone_number, sms_code, status,
			credit_cost, credit_refunded, raw_response, error_message, expires_at, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		RETURNING id, created_at, updated_at
	`, activation.UserID, activation.ActivationID, activation.Service, nullableSMSString(activation.Country), activation.PhoneNumber,
		nullableSMSString(activation.SMSCode), activation.Status, activation.CreditCost, activation.CreditRefunded,
		nullableSMSString(activation.RawResponse), nullableSMSString(activation.ErrorMessage), activation.ExpiresAt,
		activation.CreatedAt, activation.UpdatedAt).Scan(&activation.ID, &activation.CreatedAt, &activation.UpdatedAt)
}

func (r *smsActivationRepository) GetByIDForUser(ctx context.Context, id, userID int64) (*service.SMSActivation, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT id, user_id, activation_id, service, COALESCE(country,''), phone_number,
		       COALESCE(sms_code,''), status, credit_cost, credit_refunded,
		       COALESCE(raw_response,''), COALESCE(error_message,''), expires_at, created_at, updated_at
		FROM sms_activations
		WHERE id = $1 AND user_id = $2
	`, id, userID)
	return scanSMSActivation(row)
}

func (r *smsActivationRepository) Update(ctx context.Context, activation *service.SMSActivation) error {
	if activation == nil {
		return nil
	}
	activation.UpdatedAt = time.Now()
	result, err := r.db.ExecContext(ctx, `
		UPDATE sms_activations
		SET sms_code = $2,
		    status = $3,
		    credit_refunded = $4,
		    raw_response = $5,
		    error_message = $6,
		    updated_at = $7
		WHERE id = $1
	`, activation.ID, nullableSMSString(activation.SMSCode), activation.Status, activation.CreditRefunded,
		nullableSMSString(activation.RawResponse), nullableSMSString(activation.ErrorMessage), activation.UpdatedAt)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return service.ErrSMSActivationNotFound
	}
	return nil
}

func (r *smsActivationRepository) ListByUser(ctx context.Context, userID int64, limit int) ([]service.SMSActivation, error) {
	if limit <= 0 || limit > 100 {
		limit = 25
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, user_id, activation_id, service, COALESCE(country,''), phone_number,
		       COALESCE(sms_code,''), status, credit_cost, credit_refunded,
		       COALESCE(raw_response,''), COALESCE(error_message,''), expires_at, created_at, updated_at
		FROM sms_activations
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2
	`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	out := make([]service.SMSActivation, 0)
	for rows.Next() {
		activation, err := scanSMSActivation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *activation)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

type smsActivationScanner interface {
	Scan(dest ...any) error
}

func nullableSMSString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func scanSMSActivation(scanner smsActivationScanner) (*service.SMSActivation, error) {
	var out service.SMSActivation
	if err := scanner.Scan(
		&out.ID,
		&out.UserID,
		&out.ActivationID,
		&out.Service,
		&out.Country,
		&out.PhoneNumber,
		&out.SMSCode,
		&out.Status,
		&out.CreditCost,
		&out.CreditRefunded,
		&out.RawResponse,
		&out.ErrorMessage,
		&out.ExpiresAt,
		&out.CreatedAt,
		&out.UpdatedAt,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, service.ErrSMSActivationNotFound
		}
		return nil, err
	}
	return &out, nil
}
