package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTransactionInvalidAmountHTTP(t *testing.T) {
	// A nil service ensures validation happens before any persistence access.
	h := NewTransactionHandler(nil)
	for _, endpoint := range []struct {
		name string
		run  http.HandlerFunc
	}{
		{"create", h.Create}, {"update", h.Update},
	} {
		for _, tc := range []struct {
			kind   string
			amount string
		}{
			{"EXPENSE", "0"}, {"EXPENSE", "0.001"}, {"EXPENSE", "1.001"},
			{"INCOME", "-10"}, {"EXPENSE", "100000000"}, {"OTHER", "10"},
		} {
			t.Run(endpoint.name+tc.kind+tc.amount, func(t *testing.T) {
				body := fmt.Sprintf(`{"amount":%s,"type":%q,"date":"2026-12-11"}`, tc.amount, tc.kind)
				req := httptest.NewRequest(http.MethodPost, "/transactions", strings.NewReader(body))
				req = req.WithContext(context.WithValue(req.Context(), UserIDKey, "test-user"))
				rec := httptest.NewRecorder()
				endpoint.run(rec, req)
				if rec.Code != http.StatusBadRequest {
					t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
				}
			})
		}
	}
}
