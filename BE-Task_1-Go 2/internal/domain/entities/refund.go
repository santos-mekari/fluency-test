package entities

import "time"

type RefundDecision string

const (
	DecisionApproved RefundDecision = "approved"
	DecisionDenied   RefundDecision = "denied"
)

type Refund struct {
	ID                  string           `json:"refund_id"`
	PurchaseID          string           `json:"purchase_id"`
	AgentID             string           `json:"agent_id"`
	Reason              string           `json:"reason"`
	Decision            RefundDecision   `json:"decision"`
	CreatedAt           time.Time        `json:"created_at"`
	RequestedAmount     float64          `json:"requested_amount"`
	ProcessedAmount     float64          `json:"processed_amount"`
	RestockingFeeAmount float64          `json:"restocking_fee_amount"`
	OverrideApplied     bool             `json:"override_applied"`
	PurchaseCategory    PurchaseCategory `json:"purchase_category"`
	ApprovedByRole      AgentRole        `json:"approved_by_role"`
	Status              string           `json:"status"`
}
