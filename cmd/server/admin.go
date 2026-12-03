package main

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type adminSupportRequest struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	UserName  string    `json:"userName"`
	UserEmail string    `json:"userEmail"`
	Category  string    `json:"category"`
	Details   string    `json:"details"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s *server) adminSupportRequests(w http.ResponseWriter, r *http.Request) {
	u, ok := s.userFromRequest(r)
	if !ok {
		fail(w, http.StatusUnauthorized, "authentication required")
		return
	}
	adminEmail := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	if adminEmail == "" || strings.ToLower(u.Email) != adminEmail {
		fail(w, http.StatusForbidden, "administrator access is not configured for this account")
		return
	}

	switch r.Method {
	case http.MethodGet:
		rows, err := s.store.db.QueryContext(r.Context(), `
			SELECT sr.id, sr.user_id, u.name, u.email, sr.category, sr.details, sr.status, sr.created_at
			FROM cloud_messaging.support_requests sr
			JOIN cloud_messaging.users u ON u.id = sr.user_id
			ORDER BY CASE sr.status WHEN 'open' THEN 0 WHEN 'in_progress' THEN 1 ELSE 2 END,
			         sr.created_at DESC
			LIMIT 200`)
		if err != nil {
			log.Printf("list admin support requests: %v", err)
			fail(w, http.StatusInternalServerError, "could not load support requests")
			return
		}
		defer rows.Close()
		requests := make([]adminSupportRequest, 0)
		for rows.Next() {
			var item adminSupportRequest
			if err := rows.Scan(&item.ID, &item.UserID, &item.UserName, &item.UserEmail,
				&item.Category, &item.Details, &item.Status, &item.CreatedAt); err != nil {
				log.Printf("scan admin support request: %v", err)
				fail(w, http.StatusInternalServerError, "could not load support requests")
				return
			}
			requests = append(requests, item)
		}
		if err := rows.Err(); err != nil {
			log.Printf("iterate admin support requests: %v", err)
			fail(w, http.StatusInternalServerError, "could not load support requests")
			return
		}
		jsonOut(w, http.StatusOK, requests)
	case http.MethodPatch:
		id := strings.TrimPrefix(r.URL.Path, "/api/admin/support/requests/")
		if id == "" || strings.Contains(id, "/") {
			fail(w, http.StatusBadRequest, "a request ID is required")
			return
		}
		var in struct {
			Status string `json:"status"`
		}
		if err := decode(r, &in); err != nil {
			fail(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		in.Status = strings.ToLower(strings.TrimSpace(in.Status))
		switch in.Status {
		case "open", "in_progress", "resolved", "rejected":
		default:
			fail(w, http.StatusBadRequest, "status must be open, in_progress, resolved, or rejected")
			return
		}
		result, err := s.store.db.ExecContext(r.Context(),
			"UPDATE cloud_messaging.support_requests SET status=$1 WHERE id=$2", in.Status, id)
		if err != nil {
			log.Printf("update admin support request: %v", err)
			fail(w, http.StatusInternalServerError, "could not update request")
			return
		}
		changed, err := result.RowsAffected()
		if err != nil || changed == 0 {
			fail(w, http.StatusNotFound, "support request not found")
			return
		}
		jsonOut(w, http.StatusOK, map[string]string{"status": in.Status})
	default:
		w.Header().Set("Allow", "GET, PATCH")
		fail(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
