package domain

import (
	"errors"
	"math"
	"time"
)

type TransactionType string

const (
	Income  TransactionType = "INCOME"
	Expense TransactionType = "EXPENSE"
)

type PaymentMethod string

const (
	PaymentCredit PaymentMethod = "credit"
	PaymentDebit  PaymentMethod = "debit"
	PaymentPix    PaymentMethod = "pix"
	PaymentBoleto PaymentMethod = "boleto"
	PaymentCash   PaymentMethod = "cash"
)

type Transaction struct {
	ID                string
	UserID            string
	CategoryID        string
	CategoryName      string
	Description       string
	Amount            float64
	Type              TransactionType
	PaymentMethod     *PaymentMethod
	Date              time.Time
	IsRecurring       bool
	RecurringMonths   *int
	RecurrenceDay     *int
	RecurringOriginID *string
	CreatedAt         time.Time
}

// ValidateAmount uses signed expenses: purchases are negative and refunds positive.
func (t *Transaction) ValidateAmount() error {
	if t.Type != Income && t.Type != Expense {
		return errors.New("tipo de transação inválido")
	}
	if math.IsNaN(t.Amount) || math.IsInf(t.Amount, 0) || math.Abs(t.Amount) < 0.01 || math.Abs(t.Amount) > 99999999.99 {
		return errors.New("valor deve estar entre 0,01 e 99.999.999,99 em módulo")
	}
	if math.Abs(t.Amount*100-math.Round(t.Amount*100)) > 0.00001 {
		return errors.New("valor deve ter no máximo duas casas decimais")
	}
	if t.Type == Income && t.Amount < 0 {
		return errors.New("receita deve ter valor positivo")
	}
	return nil
}
