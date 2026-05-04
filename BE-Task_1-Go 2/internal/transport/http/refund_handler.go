package http

import (
	"encoding/json"
	stdhttp "net/http"
	"time"

	"gotest/internal/domain/entities"
	domainerrors "gotest/internal/domain/errors"
	"gotest/internal/logging"
	"gotest/internal/transport/http/middleware"
)

func (handler *Handler) handleCreateRefund(w stdhttp.ResponseWriter, r *stdhttp.Request) {
	ctx := r.Context()
	start := time.Now()
	logger := handler.dependencies.Logger

	requestID := ""
	if rc, ok := logging.GetRequestContext(ctx); ok {
		requestID = rc.RequestID
	}

	logger.Info(ctx, logging.EventRefundRequestReceived, map[string]any{
		"status_code": 0,
	})

	// Step 3: Auth — decode bearer token
	agentID, err := middleware.DecodeAgentID(r.Header.Get("Authorization"))
	if err != nil {
		logger.Error(ctx, logging.EventRefundAuthFailed, map[string]any{
			"error_code":  string(domainerrors.ErrCodeUnauthorized),
			"status_code": 401,
			"latency_ms":  time.Since(start).Milliseconds(),
		})
		middleware.WriteJSON(w, stdhttp.StatusUnauthorized, ErrorResponse{
			ErrorCode: string(domainerrors.ErrCodeUnauthorized),
			Message:   "authentication failed",
			RequestID: requestID,
		})
		return
	}

	// Step 4: Agent lookup
	agent, found, repoErr := handler.dependencies.AgentRepository.FindByID(ctx, agentID)
	if repoErr != nil || !found {
		logger.Error(ctx, logging.EventRefundAuthFailed, map[string]any{
			"error_code":  string(domainerrors.ErrCodeUnauthorized),
			"status_code": 401,
			"latency_ms":  time.Since(start).Milliseconds(),
		})
		middleware.WriteJSON(w, stdhttp.StatusUnauthorized, ErrorResponse{
			ErrorCode: string(domainerrors.ErrCodeUnauthorized),
			Message:   "authentication failed",
			RequestID: requestID,
		})
		return
	}

	// Step 5: Parse & validate body
	var req RefundRequest
	if decodeErr := json.NewDecoder(r.Body).Decode(&req); decodeErr != nil {
		logger.Error(ctx, logging.EventRefundValidationFailed, map[string]any{
			"agent_id":     agent.ID,
			"agent_role":   string(agent.Role),
			"agent_region": string(agent.Region),
			"error_code":   string(domainerrors.ErrCodeValidationFailed),
			"status_code":  400,
			"latency_ms":   time.Since(start).Milliseconds(),
		})
		middleware.WriteJSON(w, stdhttp.StatusBadRequest, ErrorResponse{
			ErrorCode: string(domainerrors.ErrCodeValidationFailed),
			Message:   "invalid request body",
			RequestID: requestID,
		})
		return
	}

	if validationErr := ValidateRefundRequest(req); validationErr != nil {
		logger.Error(ctx, logging.EventRefundValidationFailed, map[string]any{
			"agent_id":               agent.ID,
			"agent_role":             string(agent.Role),
			"agent_region":           string(agent.Region),
			"purchase_id":            req.PurchaseID,
			"requested_amount":       req.RefundAmount,
			"override_token_present": req.OverrideToken != "",
			"reason_is_defective":    req.Reason == "defective",
			"error_code":             string(validationErr.ErrorCode),
			"status_code":            validationErr.Status,
			"latency_ms":             time.Since(start).Milliseconds(),
		})
		middleware.WriteJSON(w, validationErr.Status, ErrorResponse{
			ErrorCode: string(validationErr.ErrorCode),
			Message:   validationErr.Message,
			RequestID: requestID,
		})
		return
	}

	// Step 6: Purchase lookup
	purchase, found, repoErr := handler.dependencies.PurchaseRepository.FindByID(ctx, req.PurchaseID)
	if repoErr != nil {
		logger.Error(ctx, logging.EventRefundProcessingError, map[string]any{
			"agent_id":    agent.ID,
			"purchase_id": req.PurchaseID,
			"error_code":  string(domainerrors.CodeProcessing),
			"status_code": 500,
			"latency_ms":  time.Since(start).Milliseconds(),
		})
		middleware.WriteJSON(w, stdhttp.StatusInternalServerError, ErrorResponse{
			ErrorCode: string(domainerrors.CodeProcessing),
			Message:   "internal server error",
			RequestID: requestID,
		})
		return
	}
	if !found {
		logger.Error(ctx, logging.EventRefundPurchaseNotFound, map[string]any{
			"agent_id":     agent.ID,
			"agent_role":   string(agent.Role),
			"agent_region": string(agent.Region),
			"purchase_id":  req.PurchaseID,
			"error_code":   string(domainerrors.ErrCodePurchaseNotFound),
			"status_code":  404,
			"latency_ms":   time.Since(start).Milliseconds(),
		})
		middleware.WriteJSON(w, stdhttp.StatusNotFound, ErrorResponse{
			ErrorCode: string(domainerrors.ErrCodePurchaseNotFound),
			Message:   "purchase_id was not found",
			RequestID: requestID,
		})
		return
	}

	// Step 7: Policy evaluation
	now := time.Now().UTC()
	processedAmount, feeAmount, overrideApplied, policyErr := entities.EvaluateRefund(
		agent, purchase, req.RefundAmount, req.Reason, req.OverrideToken, now,
	)
	if policyErr != nil {
		event := logging.EventRefundPolicyRejected
		if policyErr.Status == 403 {
			event = logging.EventRefundForbidden
		}
		logger.Error(ctx, event, map[string]any{
			"agent_id":               agent.ID,
			"agent_role":             string(agent.Role),
			"agent_region":           string(agent.Region),
			"purchase_id":            purchase.ID,
			"purchase_region":        string(purchase.Region),
			"purchase_category":      string(purchase.Category),
			"requested_amount":       req.RefundAmount,
			"override_token_present": req.OverrideToken != "",
			"reason_is_defective":    req.Reason == "defective",
			"error_code":             string(policyErr.ErrorCode),
			"decision":               "denied",
			"status_code":            policyErr.Status,
			"latency_ms":             time.Since(start).Milliseconds(),
		})
		middleware.WriteJSON(w, policyErr.Status, ErrorResponse{
			ErrorCode: string(policyErr.ErrorCode),
			Message:   policyErr.Message,
			RequestID: requestID,
		})
		return
	}

	// Step 8: Persist refund
	refundID := handler.dependencies.RefundRepository.NextID(ctx)
	createdAt := time.Now().UTC()
	refund := entities.Refund{
		ID:                  refundID,
		PurchaseID:          purchase.ID,
		AgentID:             agent.ID,
		Reason:              req.Reason,
		Decision:            entities.DecisionApproved,
		CreatedAt:           createdAt,
		RequestedAmount:     req.RefundAmount,
		ProcessedAmount:     processedAmount,
		RestockingFeeAmount: feeAmount,
		OverrideApplied:     overrideApplied,
		PurchaseCategory:    purchase.Category,
		ApprovedByRole:      agent.Role,
		Status:              "processed",
	}

	if createErr := handler.dependencies.RefundRepository.Create(ctx, refund); createErr != nil {
		logger.Error(ctx, logging.EventRefundProcessingError, map[string]any{
			"agent_id":    agent.ID,
			"purchase_id": purchase.ID,
			"error_code":  string(domainerrors.CodeProcessing),
			"status_code": 500,
			"latency_ms":  time.Since(start).Milliseconds(),
		})
		middleware.WriteJSON(w, stdhttp.StatusInternalServerError, ErrorResponse{
			ErrorCode: string(domainerrors.CodeProcessing),
			Message:   "internal server error",
			RequestID: requestID,
		})
		return
	}

	// Step 9: Success
	logger.Info(ctx, logging.EventRefundProcessed, map[string]any{
		"agent_id":               agent.ID,
		"agent_role":             string(agent.Role),
		"agent_region":           string(agent.Region),
		"purchase_id":            purchase.ID,
		"purchase_region":        string(purchase.Region),
		"purchase_category":      string(purchase.Category),
		"requested_amount":       req.RefundAmount,
		"processed_amount":       processedAmount,
		"restocking_fee_amount":  feeAmount,
		"override_token_present": req.OverrideToken != "",
		"override_applied":       overrideApplied,
		"reason_is_defective":    req.Reason == "defective",
		"decision":               "approved",
		"status_code":            200,
		"latency_ms":             time.Since(start).Milliseconds(),
	})

	middleware.WriteJSON(w, stdhttp.StatusOK, RefundResponse{
		RefundID:            refund.ID,
		PurchaseID:          refund.PurchaseID,
		PurchaseCategory:    string(refund.PurchaseCategory),
		Decision:            string(refund.Decision),
		RequestedAmount:     refund.RequestedAmount,
		ProcessedAmount:     refund.ProcessedAmount,
		RestockingFeeAmount: refund.RestockingFeeAmount,
		OverrideApplied:     refund.OverrideApplied,
		ApprovedByRole:      string(refund.ApprovedByRole),
		Status:              refund.Status,
		CreatedAt:           refund.CreatedAt,
	})
}
