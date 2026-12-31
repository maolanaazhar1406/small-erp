package tenant

import "context"

type contextKey string

const companyIDKey contextKey = "company_id"

// WithCompanyID stores the active company id in the request context.
func WithCompanyID(ctx context.Context, companyID int) context.Context {
	return context.WithValue(ctx, companyIDKey, companyID)
}

// CompanyID returns the active company id from context, defaulting to 1 for
// backward compatibility with single-company requests and background jobs.
func CompanyID(ctx context.Context) int {
	if ctx == nil {
		return 1
	}
	if id, ok := ctx.Value(companyIDKey).(int); ok && id > 0 {
		return id
	}
	return 1
}

// HasCompanyID reports whether an explicit company id is present in context.
func HasCompanyID(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	id, ok := ctx.Value(companyIDKey).(int)
	return ok && id > 0
}
