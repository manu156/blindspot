package testdata

import (
	"errors"
	"fmt"
)

type Account struct {
	ID      string
	Balance float64
	Profile *Profile
}

type Profile struct {
	Tier string
}

func deductFunds(accountID string, amount float64) error { return nil }
func sendReceipt(email string, amount float64) error     { return errors.New("smtp down") }
func notifySlack(msg string) error                       { return errors.New("webhook timeout") }

// ProcessAccountCheckout demonstrates 3 classes of blindspots:
// 1. Nil dereference: acc.Profile.Tier accessed without checking if acc.Profile == nil (PROVEN)
// 2. Rollback leak: deductFunds succeeds, but sendReceipt fails without refunding funds (PROVEN)
// 3. Unchecked error: notifySlack error is ignored and returns success (PROVEN)
// 4. Silent fallthrough: unknown tier falls through without discount (POTENTIAL)
func ProcessAccountCheckout(acc *Account, amount float64) (string, error) {
	if acc == nil {
		return "", errors.New("account is required")
	}

	if amount <= 0 {
		return "", errors.New("invalid amount")
	}

	// BLINDSPOT 1: acc.Profile is a pointer dereferenced without nil guard!
	discount := 0.0
	if acc.Profile.Tier == "VIP" {
		discount = amount * 0.20
	} else if acc.Profile.Tier == "REGULAR" {
		discount = amount * 0.05
	}
	// BLINDSPOT 4 (Potential): what if Tier is "UNKNOWN"? Silent fallthrough with discount = 0.0

	finalTotal := amount - discount

	// Side effect: deduct funds
	err := deductFunds(acc.ID, finalTotal)
	if err != nil {
		return "", fmt.Errorf("deduct failed: %w", err)
	}

	// BLINDSPOT 2: Side effect executed, but subsequent failure returns error without refunding funds!
	err = sendReceipt("user@example.com", finalTotal)
	if err != nil {
		return "", fmt.Errorf("receipt failed: %w", err)
	}

	// BLINDSPOT 3: Unchecked error! Error from notifySlack is never checked and returns success
	err = notifySlack("checkout completed")

	return fmt.Sprintf("TXN-%s", acc.ID), nil
}
