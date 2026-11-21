package testdata

import "errors"

type InventoryItem struct {
	SKU       string
	Quantity  int
	Warehouse string
}

type AllocationResult struct {
	Allocated   []InventoryItem
	BackOrdered []string
	Status      string
}

func lookupStock(sku string) (int, string, error)             { return 0, "", nil }
func reserveStock(sku string, qty int, warehouse string) error { return nil }

func AllocateInventory(items []InventoryItem) (*AllocationResult, error) {
	if len(items) == 0 {
		return nil, errors.New("no items to allocate")
	}

	result := &AllocationResult{}

	for _, item := range items {
		if item.Quantity <= 0 {
			return nil, errors.New("invalid quantity for " + item.SKU)
		}

		available, warehouse, err := lookupStock(item.SKU)
		if err != nil {
			return nil, errors.New("stock lookup failed for " + item.SKU)
		}

		if available < item.Quantity {
			result.BackOrdered = append(result.BackOrdered, item.SKU)
			continue
		}

		err = reserveStock(item.SKU, item.Quantity, warehouse)
		if err != nil {
			return nil, errors.New("reservation failed for " + item.SKU)
		}

		result.Allocated = append(result.Allocated, InventoryItem{
			SKU: item.SKU, Quantity: item.Quantity, Warehouse: warehouse,
		})
	}

	if len(result.BackOrdered) > 0 {
		result.Status = "partial"
	} else {
		result.Status = "complete"
	}

	return result, nil
}
