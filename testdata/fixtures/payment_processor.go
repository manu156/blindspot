package testdata

import "errors"

type PaymentRequest struct {
	Amount     float64
	Currency   string
	MerchantID string
	CardLast4  string
	RiskScore  int
}

type PaymentResult struct {
	TransactionID string
	Status        string
	Message       string
}

func checkFraud(req PaymentRequest) (int, error)            { return 0, nil }
func processCharge(req PaymentRequest) (string, error)      { return "", nil }
func flagForReview(req PaymentRequest) error                { return nil }
func notifyMerchant(merchantID, txnID, status string) error { return nil }

func ProcessPayment(req PaymentRequest) (*PaymentResult, error) {
	if req.Amount <= 0 {
		return nil, errors.New("invalid amount")
	}
	if req.Amount > 50000 {
		return nil, errors.New("amount exceeds single transaction limit")
	}

	if req.Currency != "USD" && req.Currency != "EUR" && req.Currency != "GBP" {
		return nil, errors.New("unsupported currency")
	}

	riskScore, err := checkFraud(req)
	if err != nil {
		return nil, errors.New("fraud check unavailable")
	}

	if riskScore > 80 {
		return &PaymentResult{Status: "blocked", Message: "high fraud risk"}, nil
	}

	if riskScore > 50 {
		err = flagForReview(req)
		if err != nil {
			return nil, errors.New("unable to flag for review")
		}
	}

	txnID, err := processCharge(req)
	if err != nil {
		return nil, errors.New("charge failed")
	}

	if req.Amount > 10000 {
		err = notifyMerchant(req.MerchantID, txnID, "large_transaction")
		if err != nil {
			return &PaymentResult{
				TransactionID: txnID,
				Status:        "completed_notification_failed",
				Message:       "payment processed but merchant notification failed",
			}, nil
		}
	}

	return &PaymentResult{
		TransactionID: txnID,
		Status:        "completed",
		Message:       "payment successful",
	}, nil
}
