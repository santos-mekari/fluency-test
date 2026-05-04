package http

import (
	"regexp"
	"time"

	domainerrors "gotest/internal/domain/errors"
)

var htmlTagPattern = regexp.MustCompile(`<[^>]+>`)

type RefundRequest struct {
	PurchaseID    string  `json:"purchase_id"`
	RefundAmount  float64 `json:"refund_amount"`
	Reason        string  `json:"reason"`
	OverrideToken string  `json:"override_token,omitempty"`
}

type RefundResponse struct {
	RefundID            string    `json:"refund_id"`
	PurchaseID          string    `json:"purchase_id"`
	PurchaseCategory    string    `json:"purchase_category"`
	Decision            string    `json:"decision"`
	RequestedAmount     float64   `json:"requested_amount"`
	ProcessedAmount     float64   `json:"processed_amount"`
	RestockingFeeAmount float64   `json:"restocking_fee_amount"`
	OverrideApplied     bool      `json:"override_applied"`
	ApprovedByRole      string    `json:"approved_by_role"`
	Status              string    `json:"status"`
	CreatedAt           time.Time `json:"created_at"`
}

type ErrorResponse struct {
	ErrorCode string `json:"error_code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}

func ValidateRefundRequest(req RefundRequest) *domainerrors.AppError {
	if req.PurchaseID == "" {
		return domainerrors.NewValidation(domainerrors.ErrCodeValidationFailed, "purchase_id is required")
	}

	if req.RefundAmount <= 0 {
		return domainerrors.NewValidation(domainerrors.ErrCodeValidationFailed, "refund_amount must be greater than 0")
	}

	if req.Reason == "" {
		return domainerrors.NewValidation(domainerrors.ErrCodeValidationFailed, "reason is required")
	}

	if htmlTagPattern.MatchString(req.Reason) {
		return domainerrors.NewValidation(domainerrors.ErrCodeInvalidReasonHTML, "reason must not contain HTML or script tags")
	}

	if req.OverrideToken != "" && req.OverrideToken != "WAIVE_FEE" {
		return domainerrors.NewValidation(domainerrors.ErrCodeInvalidOverrideToken, "invalid override_token value")
	}

	return nil
}
