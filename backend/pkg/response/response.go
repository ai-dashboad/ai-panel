package response

import (
	"encoding/json"
	"net/http"
	"time"
)

// R mirrors ai-panel-common R<T> for UI compatibility (code 200 = success).
type R struct {
	Code      int         `json:"code"`
	Message   string      `json:"message"`
	Data      interface{} `json:"data"`
	Timestamp int64       `json:"timestamp"`
	RequestID string      `json:"requestId,omitempty"`
}

func OK(data interface{}) R {
	return R{Code: 200, Message: "Success", Data: data, Timestamp: time.Now().UnixMilli()}
}

func OKMsg(data interface{}, message string) R {
	return R{Code: 200, Message: message, Data: data, Timestamp: time.Now().UnixMilli()}
}

func Fail(code int, message string) R {
	return R{Code: code, Message: message, Data: nil, Timestamp: time.Now().UnixMilli()}
}

func Write(w http.ResponseWriter, status int, body R) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func WriteOK(w http.ResponseWriter, data interface{}) {
	Write(w, http.StatusOK, OK(data))
}

func WriteOKMsg(w http.ResponseWriter, data interface{}, message string) {
	Write(w, http.StatusOK, OKMsg(data, message))
}

func WriteFail(w http.ResponseWriter, httpStatus, code int, message string) {
	Write(w, httpStatus, Fail(code, message))
}
