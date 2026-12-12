package errors

// Business codes aligned with Java ErrorCode / workers.
const (
	Success            = 200
	ParamError         = 400
	Unauthorized       = 401
	Forbidden          = 403
	NotFound           = 404
	Conflict           = 409
	TooManyRequests    = 429 // login/MFA locked or rate limited; data.retryAfter = seconds
	InternalError      = 500
	ServiceUnavailable = 503

	ModelNotFound      = 4001
	ModelUnavailable   = 4002
	APIKeyLimitReached = 4101
	APIKeyInvalid      = 4102
	InsufficientQuota  = 4201
	CaptchaRequired    = 4301 // login/forgot-password needs a captchaToken; data.captchaRequired = true
)

type BizError struct {
	Code    int
	Message string
}

func (e *BizError) Error() string { return e.Message }

func New(code int, message string) *BizError {
	return &BizError{Code: code, Message: message}
}
