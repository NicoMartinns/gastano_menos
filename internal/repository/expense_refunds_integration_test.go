package repository_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/NicoMartinns/gastano-menos/internal/domain"
	"github.com/NicoMartinns/gastano-menos/internal/handler"
	"github.com/NicoMartinns/gastano-menos/internal/repository"
	"github.com/NicoMartinns/gastano-menos/internal/service"
	"github.com/go-chi/chi/v5"
	_ "github.com/lib/pq"
)

// Opt-in: uses a unique schema in a disposable PostgreSQL test database.
func TestExpenseRefundsPostgres(t *testing.T) {
	dsn := os.Getenv("REFUNDS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set REFUNDS_TEST_DATABASE_URL to a disposable PostgreSQL database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	schema := fmt.Sprintf("refunds_test_%d", time.Now().UnixNano())
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE SCHEMA " + schema)
	defer db.Exec("DROP SCHEMA " + schema + " CASCADE")
	exec("SET search_path TO " + schema + ", public")
	migration := func(name string) string {
		t.Helper()
		content, err := os.ReadFile(filepath.Join("..", "..", "migrations", name))
		if err != nil {
			t.Fatal(err)
		}
		// UUID generation is built into PostgreSQL 14; no shared extension needed.
		return strings.ReplaceAll(string(content), `CREATE EXTENSION IF NOT EXISTS "pgcrypto";`, "")
	}
	files, err := filepath.Glob("../../migrations/*.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if !strings.HasPrefix(filepath.Base(file), "000007") {
			exec(migration(filepath.Base(file)))
		}
	}
	const userID = "00000000-0000-0000-0000-000000000001"
	const categoryID = "00000000-0000-0000-0000-000000000002"
	exec("INSERT INTO users(id, name, email, password_hash) VALUES ($1, 'Test', 'test@example.com', 'unused')", userID)
	exec("INSERT INTO categories(id, user_id, name, type) VALUES ($1, $2, 'Test', 'EXPENSE')", categoryID, userID)
	for _, row := range []struct {
		description, kind string
		amount            float64
	}{
		{"purchase", "EXPENSE", 100}, {"legacy refund", "EXPENSE", -30},
		{"income", "INCOME", 1000}, {"invalid zero", "EXPENSE", 0},
	} {
		exec("INSERT INTO transactions(user_id, category_id, description, type, amount, date) VALUES($1, $2, $3, $4, $5, '2026-12-10')", userID, categoryID, row.description, row.kind, row.amount)
	}
	up := migration("000007_signed_expenses.up.sql")
	if _, err := db.Exec(up); err == nil {
		t.Fatal("migration should reject zero legacy amount")
	}
	exec("ROLLBACK")
	var amount float64
	if err := db.QueryRow("SELECT amount FROM transactions WHERE description = 'purchase'").Scan(&amount); err != nil || amount != 100 {
		t.Fatalf("failed migration must preserve legacy purchase: amount=%v err=%v", amount, err)
	}
	exec("DELETE FROM transactions WHERE description = 'invalid zero'")
	exec(up)
	repo := repository.NewTransactionRepository(db)
	assertSummary := func(expense float64) {
		t.Helper()
		summary, err := repo.GetMonthlySummary(2026)
		if err != nil {
			t.Fatal(err)
		}
		if len(summary) != 12 || summary[11].Income != 1000 || summary[11].Expense != expense {
			t.Fatalf("unexpected summary: %+v, expected expense=%v", summary, expense)
		}
	}
	assertSummary(70)
	h := handler.NewTransactionHandler(service.NewTransactionService(repo))
	create := func(amount float64, recurring bool) domain.Transaction {
		t.Helper()
		body := fmt.Sprintf(`{"category_id":%q,"description":"new refund","amount":%v,"type":"EXPENSE","date":"2026-12-11","is_recurring":%v,"recurrence_day":11,"recurring_months":2}`, categoryID, amount, recurring)
		req := httptest.NewRequest(http.MethodPost, "/transactions", strings.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), handler.UserIDKey, userID))
		rec := httptest.NewRecorder()
		h.Create(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
		}
		var transaction domain.Transaction
		if err := json.NewDecoder(rec.Body).Decode(&transaction); err != nil {
			t.Fatal(err)
		}
		if transaction.Amount != amount {
			t.Fatalf("create changed sign: %+v", transaction)
		}
		return transaction
	}

	purchase := create(-5, false)
	assertSummary(75)
	if err := repo.Delete(purchase.ID); err != nil {
		t.Fatal(err)
	}
	assertSummary(70)
	refund := create(20, false)
	assertSummary(50)
	update := func(id string, amount float64, scope string) {
		t.Helper()
		body := fmt.Sprintf(`{"category_id":%q,"description":"edited refund","amount":%v,"type":"EXPENSE","date":"2026-12-11"}`, categoryID, amount)
		req := httptest.NewRequest(http.MethodPut, "/transactions/"+id+"?scope="+scope, strings.NewReader(body))
		route := chi.NewRouteContext()
		route.URLParams.Add("id", id)
		ctx := context.WithValue(req.Context(), handler.UserIDKey, userID)
		req = req.WithContext(context.WithValue(ctx, chi.RouteCtxKey, route))
		rec := httptest.NewRecorder()
		h.Update(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("update status=%d body=%s", rec.Code, rec.Body.String())
		}
	}
	update(refund.ID, 70, "single")
	assertSummary(0) // full refund
	update(refund.ID, 100, "single")
	assertSummary(-30) // credits exceed purchases
	update(refund.ID, -10, "single")
	assertSummary(80) // refund converted to purchase
	recurring := create(40, true)
	update(recurring.ID, -25, "future")
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM transactions WHERE (id = $1 OR recurring_origin_id = $1) AND amount = -25", recurring.ID).Scan(&count); err != nil || count != 2 {
		t.Fatalf("future update must preserve purchase sign on both occurrences: count=%v err=%v", count, err)
	}

	update(recurring.ID, 40, "future")
	if err := db.QueryRow("SELECT COUNT(*) FROM transactions WHERE (id = $1 OR recurring_origin_id = $1) AND amount = 40", recurring.ID).Scan(&count); err != nil || count != 2 {
		t.Fatalf("future update must preserve credit sign on both occurrences: count=%v err=%v", count, err)
	}
	update(recurring.ID, -25, "future")
	listed, err := repo.FindByMonth(2026, 12)
	if err != nil {
		t.Fatal(err)
	}
	foundPurchase, foundRefund := false, false
	for _, transaction := range listed {
		foundPurchase = foundPurchase || (transaction.Description == "purchase" && transaction.Amount == -100)
		foundRefund = foundRefund || (transaction.Description == "legacy refund" && transaction.Amount == 30)
	}
	if !foundPurchase || !foundRefund {
		t.Fatal("list must preserve signed legacy values")
	}
	assertSummary(105)
	for _, invalid := range []string{"0", "'NaN'", "-100000000"} {
		if _, err := db.Exec("UPDATE transactions SET amount = " + invalid + " WHERE description = 'purchase'"); err == nil {
			t.Fatalf("constraint accepted %s", invalid)
		}
	}
	if _, err := db.Exec("UPDATE transactions SET amount = -1 WHERE type = 'INCOME'"); err == nil {
		t.Fatal("constraint accepted negative income")
	}
	exec(migration("000007_signed_expenses.down.sql"))
	if err := db.QueryRow("SELECT amount FROM transactions WHERE description = 'purchase'").Scan(&amount); err != nil || amount != 100 {
		t.Fatalf("rollback purchase: amount=%v err=%v", amount, err)
	}
	exec(up)
	assertSummary(105)
}
