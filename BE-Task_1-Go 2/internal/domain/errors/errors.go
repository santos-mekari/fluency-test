package errors

import "fmt"

type Code string

const (
	CodeValidation     Code = "validation_failed"
	CodeUnauthorized   Code = "unauthorized"
	CodeForbidden      Code = "forbidden"
	CodeNotFound       Code = "not_found"
	CodePolicyRejected Code = "policy_rejected"
	CodeProcessing     Code = "processing_error"
)

type ErrorCode string

const (
	ErrCodeUnauthorized         ErrorCode = "UNAUTHORIZED"
	ErrCodeValidationFailed     ErrorCode = "VALIDATION_FAILED"
	ErrCodeInvalidReasonHTML    ErrorCode = "INVALID_REASON_HTML"
	ErrCodeInvalidOverrideToken ErrorCode = "INVALID_OVERRIDE_TOKEN"
	ErrCodePurchaseNotFound     ErrorCode = "PURCHASE_NOT_FOUND"
	ErrCodeRegionMismatch       ErrorCode = "REGION_MISMATCH"
	ErrCodeOverrideNotAllowed   ErrorCode = "OVERRIDE_NOT_ALLOWED"
	ErrCodeRoleLimitExceeded    ErrorCode = "ROLE_LIMIT_EXCEEDED"
	ErrCodeDigitalWindowExpired ErrorCode = "DIGITAL_WINDOW_EXPIRED"
)

type AppError struct {
	Code      Code
	ErrorCode ErrorCode
	Message   string
	Status    int
}

func (e *AppError) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func NewValidation(errorCode ErrorCode, message string) *AppError {
	return &AppError{Code: CodeValidation, ErrorCode: errorCode, Message: message, Status: 400}
}

func NewUnauthorized(message string) *AppError {
	return &AppError{Code: CodeUnauthorized, ErrorCode: ErrCodeUnauthorized, Message: message, Status: 401}
}

func NewForbidden(errorCode ErrorCode, message string) *AppError {
	return &AppError{Code: CodeForbidden, ErrorCode: errorCode, Message: message, Status: 403}
}

func NewNotFound(errorCode ErrorCode, message string) *AppError {
	return &AppError{Code: CodeNotFound, ErrorCode: errorCode, Message: message, Status: 404}
}

func NewPolicyRejected(errorCode ErrorCode, message string) *AppError {
	return &AppError{Code: CodePolicyRejected, ErrorCode: errorCode, Message: message, Status: 422}
}

func NewProcessing(message string) *AppError {
	return &AppError{Code: CodeProcessing, ErrorCode: ErrorCode(CodeProcessing), Message: message, Status: 500}
}
