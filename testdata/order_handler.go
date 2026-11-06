package testdata

import (
	"errors"
	"fmt"
)

type OrderRequest struct {
	UserID    string
	Tier      string
	CartTotal float64
	PromoCode string
	ItemCount int
}

type OrderResponse struct {
	OrderID    string
	Discount   float64
	FinalTotal float64
	Status     string
}

func validateUser(userID string) error                  { return nil }
func checkInventory(itemCount int) (bool, error)        { return true, nil }
func applyPromoCode(code string, total float64) float64 { return total }
func chargePayment(userID string, amount float64) error { return nil }
func sendConfirmation(userID, orderID string) error     { return nil }

// ProcessOrder is the primary target function.
func ProcessOrder(req OrderRequest) (*OrderResponse, error) {
	if req.UserID == "" {
		return nil, errors.New("user ID is required")
	}

	err := validateUser(req.UserID)
	if err != nil {
		return nil, fmt.Errorf("invalid user: %w", err)
	}

	if req.CartTotal <= 0 {
		return nil, errors.New("cart total must be positive")
	}

	inStock, err := checkInventory(req.ItemCount)
	if err != nil {
		return nil, fmt.Errorf("inventory check failed: %w", err)
	}
	if !inStock {
		return nil, errors.New("items out of stock")
	}

	discount := 0.0
	if req.Tier == "VIP" {
		if req.CartTotal > 1000 {
			discount = req.CartTotal * 0.20
		} else {
			discount = req.CartTotal * 0.10
		}
	} else {
		if req.PromoCode != "" {
			discount = req.CartTotal - applyPromoCode(req.PromoCode, req.CartTotal)
		}
	}

	finalTotal := req.CartTotal - discount

	err = chargePayment(req.UserID, finalTotal)
	if err != nil {
		return nil, fmt.Errorf("payment failed: %w", err)
	}

	orderID := fmt.Sprintf("ORD-%s-%d", req.UserID, int(finalTotal))
	err = sendConfirmation(req.UserID, orderID)
	if err != nil {
		return &OrderResponse{
			OrderID: orderID, Discount: discount,
			FinalTotal: finalTotal, Status: "completed_with_warning",
		}, nil
	}

	return &OrderResponse{
		OrderID: orderID, Discount: discount,
		FinalTotal: finalTotal, Status: "completed",
	}, nil
}
