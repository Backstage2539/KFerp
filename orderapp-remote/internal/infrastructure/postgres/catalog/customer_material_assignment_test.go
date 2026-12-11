package catalog

import (
	"os"
	"strings"
	"testing"
)

func TestCustomerMaterialClassificationUsesActualOwner(t *testing.T) {
	raw, err := os.ReadFile("repository.go")
	if err != nil {
		t.Fatal(err)
	}
	source := catalogRepositoryFunctionForTest(t, string(raw), "func (r Repository) SaveBusinessGroupAssignment", "func (r Repository) DeleteBusinessGroupAssignment")
	for _, term := range []string{"usageKey == \"material_catalog\"", "owner_customer_id", "CustomerClassification", "TransactionFromContext"} {
		if !strings.Contains(source, term) {
			t.Fatalf("customer material assignment missing %s", term)
		}
	}
}
