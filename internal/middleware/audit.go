package middleware

import (
	"bytes"
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/user/small-erp/internal/tenant"
)

var (
	auditSensitive   = regexp.MustCompile(`"(password|nik|npwp|bank_account|bank_account_name|contact|address)"\s*:\s*"[^"]*"`)
	auditHRSensitive = regexp.MustCompile(`"(amount|gross|net|salary|tax|bpjs_employee|bpjs_employer)"\s*:\s*-?\d+(\.\d+)?`)
	auditNumSeg      = regexp.MustCompile(`^\d+$`)
)

func maskAuditBody(path string, body []byte) string {
	masked := auditSensitive.ReplaceAllString(string(body), `"$1":"***"`)
	if strings.HasPrefix(path, "/api/v1/hr") || strings.HasPrefix(path, "/api/v1/ess") {
		masked = auditHRSensitive.ReplaceAllString(masked, `"$1":"***"`)
	}
	return masked
}

type auditRecorder struct {
	http.ResponseWriter
	status int
}

func (s *auditRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Audit mencatat request yang mengubah data. Pasang setelah middleware Auth.
func Audit(db *pgxpool.Pool, secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}

			// Baca sebagian body, lalu kembalikan agar handler tetap bisa membacanya
			var body []byte
			if r.Body != nil {
				body, _ = io.ReadAll(io.LimitReader(r.Body, 4096))
				r.Body = io.NopCloser(bytes.NewReader(body))
			}

			rec := &auditRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)

			userID, username, companyID := auditUser(r, secret)
			resource, recordID := auditResource(r.URL.Path)
			req := maskAuditBody(r.URL.Path, body)
			ip := auditIP(r)

			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				ctx = tenant.WithCompanyID(ctx, companyID)
				_, err := db.Exec(ctx, `
					INSERT INTO audit_logs (user_id, username, company_id, method, path, resource, record_id, status_code, ip, request)
					VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
					userID, username, companyID, r.Method, r.URL.Path, resource, recordID, rec.status, ip, req)
				if err != nil {
					log.Printf("audit: %v", err)
				}
			}()
		})
	}
}

func auditUser(r *http.Request, secret string) (*int64, string, int) {
	h := r.Header.Get("Authorization")
	if !strings.HasPrefix(h, "Bearer ") {
		return nil, "", 1
	}
	c := &Claims{}
	tok, err := jwt.ParseWithClaims(strings.TrimPrefix(h, "Bearer "), c, func(t *jwt.Token) (any, error) {
		return []byte(secret), nil
	})
	if err != nil || !tok.Valid {
		return nil, "", 1
	}
	id := int64(c.UserID)
	companyID := c.CompanyID
	if companyID <= 0 {
		companyID = 1
	}
	return &id, c.Username, companyID
}

// /api/v1/sales-orders/12/status -> resource "sales-orders", id 12
// /api/v1/hr/workers/12 -> resource "hr/workers", id 12
func auditResource(p string) (string, *int64) {
	parts := strings.Split(strings.Trim(p, "/"), "/")
	if len(parts) < 3 {
		return "", nil
	}
	res := parts[2]
	idIdx := 3
	if res == "hr" && len(parts) >= 4 {
		res = "hr/" + parts[3]
		idIdx = 4
	}
	if res == "ess" && len(parts) >= 4 {
		res = "ess/" + parts[3]
		idIdx = 4
	}
	if len(parts) > idIdx && auditNumSeg.MatchString(parts[idIdx]) {
		if id, err := strconv.ParseInt(parts[idIdx], 10, 64); err == nil {
			return res, &id
		}
	}
	return res, nil
}

func auditIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
