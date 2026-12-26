package domain

import (
	"math"
	"testing"
)

func TestValidateTransactionAmount(t *testing.T) {
	cases := []struct {
		name   string
		kind   TransactionType
		amount float64
		valid  bool
	}{
		{"purchase", Expense, -100, true},
		{"partial refund", Expense, 30, true},
		{"full refund", Expense, 100, true},
		{"excess credit", Expense, 150, true},
		{"income", Income, 1000, true},
		{"negative income", Income, -10, false},
		{"zero", Expense, 0, false},
		{"fractional cent", Expense, 1.001, false},
		{"sub cent", Expense, 0.001, false},
		{"decimal", Expense, -19.99, true},
		{"maximum", Expense, 99999999.99, true},
		{"overflow", Expense, 100000000, false},
		{"nan", Expense, math.NaN(), false},
		{"infinite", Expense, math.Inf(1), false},
		{"unknown type", "OTHER", 10, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			transaction := Transaction{Type: tc.kind, Amount: tc.amount}
			if err := transaction.ValidateAmount(); (err == nil) != tc.valid {
				t.Fatalf("ValidateAmount() = %v, valid = %v", err, tc.valid)
			}
		})
	}
}
