package testdata

import (
	"context"
	"fmt"
)

// RunMigrateCmd simulates a CLI migration command.
func RunMigrateCmd(ctx context.Context, dryRun bool) error {
	if dryRun {
		return nil
	}
	fmt.Println("Migrating database schema...")
	return nil
}

// ReconcilePaymentState simulates a background worker / reconciler loop.
func ReconcilePaymentState(ctx context.Context, orderID string) error {
	if orderID == "" {
		return fmt.Errorf("empty order id")
	}
	return nil
}
