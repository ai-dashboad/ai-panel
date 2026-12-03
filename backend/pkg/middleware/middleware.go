package middleware

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/pkg/auth"
	"github.com/ai-dashboad/ai-panel/backend/pkg/errors"
	"github.com/ai-dashboad/ai-panel/backend/pkg/response"
	"github.com/google/uuid"
)

type ctxKey string

const (
	CtxRequestID ctxKey = "requestId"
	CtxUserID    ctxKey = "userId"
	CtxUsername  ctxKey = "username"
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
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-User-ID, X-Request-ID")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// JWTOptional extracts Bearer token when present; also accepts X-User-ID for internal calls.
func JWTOptional(m *auth.Manager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			if h := r.Header.Get("X-User-ID"); h != "" {
				if id, err := strconv.ParseInt(h, 10, 64); err == nil {
					ctx = context.WithValue(ctx, CtxUserID, id)
				}
			}
			authz := r.Header.Get("Authorization")
			if strings.HasPrefix(authz, "Bearer ") && m != nil {
				if claims, err := m.Parse(strings.TrimPrefix(authz, "Bearer ")); err == nil {
					ctx = context.WithValue(ctx, CtxUserID, claims.UserID)
					ctx = context.WithValue(ctx, CtxUsername, claims.Username)
				}
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func JWTRequired(m *auth.Manager) func(http.Handler) http.Handler {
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
			if err != nil {
				response.WriteFail(w, http.StatusUnauthorized, errors.Unauthorized, "Invalid token")
				return
			}
			ctx := context.WithValue(r.Context(), CtxUserID, claims.UserID)
			ctx = context.WithValue(ctx, CtxUsername, claims.Username)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func UserID(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(CtxUserID).(int64)
	return id, ok && id > 0
}
