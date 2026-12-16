package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	UserID   int64  `json:"userId"`
	Username string `json:"username"`
	Role     string `json:"role"`
	// Ver is the user's TokenVersion at issue time. Middleware rejects the session when the DB
	// version has been bumped (password reset, password change, MFA clear, admin reset).
	Ver int `json:"ver,omitempty"`
	// Purpose is empty for session tokens. Scoped tokens (e.g. "mfa", the 5-minute token between password
	// and second factor) carry it, and Parse REJECTS them, so a scoped token can never be used as a session.
	Purpose string `json:"purpose,omitempty"`
	jwt.RegisteredClaims
}

type Manager struct {
	secret []byte
	ttl    time.Duration
}

func NewManager(secret string, ttlHours int) *Manager {
	if ttlHours <= 0 {
		ttlHours = 72
	}
	return &Manager{secret: []byte(secret), ttl: time.Duration(ttlHours) * time.Hour}
}

func (m *Manager) Issue(userID int64, username, role string) (string, time.Time, error) {
	return m.IssueVersion(userID, username, role, 0)
}

// IssueVersion signs a session token bound to the user's current TokenVersion.
func (m *Manager) IssueVersion(userID int64, username, role string, ver int) (string, time.Time, error) {
	if role == "" {
		role = "employee"
	}
	exp := time.Now().Add(m.ttl)
	claims := Claims{
		UserID:   userID,
		Username: username,
		Role:     role,
		Ver:      ver,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(exp),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	s, err := t.SignedString(m.secret)
	return s, exp, err
}

// IssueScoped signs a short-lived token for one purpose only (see Claims.Purpose). It carries no role
// and is refused by Parse; read it back with ParseScoped.
func (m *Manager) IssueScoped(userID int64, username, purpose string, ttl time.Duration) (string, time.Time, error) {
	if purpose == "" {
		return "", time.Time{}, errors.New("purpose required")
	}
	exp := time.Now().Add(ttl)
	claims := Claims{
		UserID:   userID,
		Username: username,
		Purpose:  purpose,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(exp),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	return s, exp, err
}

// ParseScoped verifies a token issued by IssueScoped for exactly this purpose.
func (m *Manager) ParseScoped(token, purpose string) (*Claims, error) {
	claims, err := m.parse(token)
	if err != nil {
		return nil, err
	}
	if purpose == "" || claims.Purpose != purpose {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

// Parse verifies a SESSION token. Scoped tokens (Purpose != "") are rejected.
func (m *Manager) Parse(token string) (*Claims, error) {
	claims, err := m.parse(token)
	if err != nil {
		return nil, err
	}
	if claims.Purpose != "" {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

func (m *Manager) parse(token string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(token, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		return m.secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}))
	if err != nil {
		return nil, err
	}
	claims, ok := parsed.Claims.(*Claims)
	if !ok || !parsed.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}
