package entities

import (
	"time"

	domainerrors "gotest/internal/domain/errors"
)

const (
	OverrideTokenWaiveFee = "WAIVE_FEE"

	roleLimitL1 = 50.0
	roleLimitL2 = 200.0

	digitalDownloadWindow          = 24 * time.Hour
	digitalDownloadDefectiveWindow = 48 * time.Hour

	electronicsRestockingFeeRate = 0.10
)

func CheckRegion(agentRegion, purchaseRegion Region) *domainerrors.AppError {
	if agentRegion != purchaseRegion {
		return domainerrors.NewForbidden(domainerrors.ErrCodeRegionMismatch, "agent cannot refund purchases outside assigned region")
	}
	return nil
}

func CheckOverrideRestriction(role AgentRole, overrideToken string) *domainerrors.AppError {
	if role == RoleL1Support && overrideToken != "" {
		return domainerrors.NewForbidden(domainerrors.ErrCodeOverrideNotAllowed, "L1_Support cannot use override tokens")
	}
	return nil
}

func CheckRoleLimit(role AgentRole, amount float64) *domainerrors.AppError {
	switch role {
	case RoleL1Support:
		if amount > roleLimitL1 {
			return domainerrors.NewPolicyRejected(domainerrors.ErrCodeRoleLimitExceeded, "requested refund amount exceeds the agent approval limit")
		}
	case RoleL2Support:
		if amount > roleLimitL2 {
			return domainerrors.NewPolicyRejected(domainerrors.ErrCodeRoleLimitExceeded, "requested refund amount exceeds the agent approval limit")
		}
	case RoleManager:
		// no limit
	}
	return nil
}

func CheckDigitalDownloadWindow(purchasedAt time.Time, now time.Time, reason string) *domainerrors.AppError {
	window := digitalDownloadWindow
	if reason == "defective" {
		window = digitalDownloadDefectiveWindow
	}
	if now.Sub(purchasedAt) > window {
		return domainerrors.NewPolicyRejected(domainerrors.ErrCodeDigitalWindowExpired, "digital_download refund window has expired")
	}
	return nil
}

func CalculateElectronicsFee(amount float64, overrideToken string, role AgentRole) (processedAmount, feeAmount float64, overrideApplied bool) {
	if overrideToken == OverrideTokenWaiveFee && role != RoleL1Support {
		return amount, 0, true
	}
	feeAmount = amount * electronicsRestockingFeeRate
	processedAmount = amount - feeAmount
	return processedAmount, feeAmount, false
}

func EvaluateRefund(agent Agent, purchase Purchase, amount float64, reason string, overrideToken string, now time.Time) (processedAmount, feeAmount float64, overrideApplied bool, err *domainerrors.AppError) {
	if err = CheckRegion(agent.Region, purchase.Region); err != nil {
		return
	}

	if err = CheckOverrideRestriction(agent.Role, overrideToken); err != nil {
		return
	}

	if err = CheckRoleLimit(agent.Role, amount); err != nil {
		return
	}

	switch purchase.Category {
	case CategoryDigitalDownload:
		if err = CheckDigitalDownloadWindow(purchase.PurchasedAt, now, reason); err != nil {
			return
		}
		processedAmount = amount
		feeAmount = 0
		overrideApplied = false
	case CategoryElectronics:
		processedAmount, feeAmount, overrideApplied = CalculateElectronicsFee(amount, overrideToken, agent.Role)
	default:
		processedAmount = amount
		feeAmount = 0
		overrideApplied = false
	}

	return
}
