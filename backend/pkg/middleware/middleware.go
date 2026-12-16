package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
	"github.com/ai-dashboad/ai-panel/backend/pkg/auth"
	"github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ctxKey string

const (
	CtxRequestID ctxKey = "requestId"
	CtxUserID    ctxKey = "userId"
	CtxUsername  ctxKey = "username"
	CtxRole      ctxKey = "role"
)

func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = uuid.NewString()
		}
		ctx := context.WithValue(r.Context(), CtxRequestID, id)
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID, x-api-key, anthropic-version, anthropic-beta")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// JWTOptional extracts the user identity from a valid Bearer token when present.
// When db is non-nil, the claim Ver must match t_user.token_version (revoked sessions are ignored).
//
// SECURITY: the caller identity is derived ONLY from a verified JWT. A client-supplied
// X-User-ID header must never be trusted (it allowed unauthenticated admin impersonation
// before v0.2.2).
func JWTOptional(m *auth.Manager, db *gorm.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			authz := r.Header.Get("Authorization")
			if strings.HasPrefix(authz, "Bearer ") && m != nil {
				if claims, err := m.Parse(strings.TrimPrefix(authz, "Bearer ")); err == nil {
					if sessionVersionOK(db, claims) {
						ctx = context.WithValue(ctx, CtxUserID, claims.UserID)
						ctx = context.WithValue(ctx, CtxUsername, claims.Username)
						ctx = context.WithValue(ctx, CtxRole, claims.Role)
					}
				}
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func JWTRequired(m *auth.Manager, db *gorm.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if uid, _ := r.Context().Value(CtxUserID).(int64); uid > 0 {
				next.ServeHTTP(w, r)
				return
			}
			authz := r.Header.Get("Authorization")
			if !strings.HasPrefix(authz, "Bearer ") || m == nil {
				response.WriteFail(w, http.StatusUnauthorized, errors.Unauthorized, "Unauthorized")
				return
			}
			claims, err := m.Parse(strings.TrimPrefix(authz, "Bearer "))
			if err != nil || !sessionVersionOK(db, claims) {
				response.WriteFail(w, http.StatusUnauthorized, errors.Unauthorized, "Invalid token")
				return
			}
			ctx := context.WithValue(r.Context(), CtxUserID, claims.UserID)
			ctx = context.WithValue(ctx, CtxUsername, claims.Username)
			ctx = context.WithValue(ctx, CtxRole, claims.Role)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func sessionVersionOK(db *gorm.DB, claims *auth.Claims) bool {
	if claims == nil {
		return false
	}
	if db == nil {
		return true
	}
	return data.TokenVersionOf(db, claims.UserID) == claims.Ver
}

func UserID(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(CtxUserID).(int64)
	return id, ok && id > 0
}

func Role(ctx context.Context) string {
	role, _ := ctx.Value(CtxRole).(string)
	return role
}

func IsAdmin(ctx context.Context) bool {
	return Role(ctx) == "admin"
}

// RequireUser requires a valid JWT user id.
func RequireUser(w http.ResponseWriter, r *http.Request) (int64, bool) {
	uid, ok := UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, errors.Unauthorized, "Unauthorized")
		return 0, false
	}
	return uid, true
}

// RequireAdmin checks JWT role, optionally reloading from DB when claim role is empty.
func RequireAdmin(db *gorm.DB, w http.ResponseWriter, r *http.Request) (int64, bool) {
	uid, ok := UserID(r.Context())
	if !ok {
		response.WriteFail(w, 401, errors.Unauthorized, "Unauthorized")
		return 0, false
	}
	if IsAdmin(r.Context()) {
		return uid, true
	}
	if db != nil {
		var role string
		if err := db.Model(&data.User{}).Select("role").Where("id = ?", uid).Scan(&role).Error; err == nil && role == "admin" {
			return uid, true
		}
	}
	response.WriteFail(w, 200, errors.Forbidden, "Admin only")
	return 0, false
}

// AdminOnly wraps a handler so only admins reach it (401 without a valid JWT, 200+Forbidden for non-admins,
// matching RequireAdmin).
func AdminOnly(db *gorm.DB, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := RequireAdmin(db, w, r); !ok {
			return
		}
		h(w, r)
	}
}

// UserOnly wraps a handler so only authenticated users reach it.
func UserOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := RequireUser(w, r); !ok {
			return
		}
		h(w, r)
	}
}
