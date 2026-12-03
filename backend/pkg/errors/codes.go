package errors

// Business codes aligned with Java ErrorCode / workers.
const (
	Success            = 200
	ParamError         = 400
	Unauthorized       = 401
	Forbidden          = 403
	NotFound           = 404
	Conflict           = 409
	InternalError      = 500
	ServiceUnavailable = 503

	ModelNotFound      = 4001
	ModelUnavailable   = 4002
	APIKeyLimitReached = 4101
	APIKeyInvalid      = 4102
	InsufficientQuota  = 4201
)

type BizError struct {
	Code    int
	Message string
}

func (e *BizError) Error() string { return e.Message }

func New(code int, message string) *BizError {
	return &BizError{Code: code, Message: message}
}
