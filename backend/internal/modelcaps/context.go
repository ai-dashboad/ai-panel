package modelcaps

import "strings"

// ContextPolicySoft fits max_tokens only; ContextPolicyFailClosed rejects when
// the prompt already fills MaxIn.
const (
	ContextPolicySoft       = "soft"
	ContextPolicyFailClosed = "fail_closed"
)

// ContextCheck reports whether the prompt fits the upstream input window.
// When policy is soft, Always OK=true (Fit still shrinks max_tokens).
func ContextCheck(policy string, cap Cap, promptTokens int) (ok bool, remain int) {
	if strings.EqualFold(policy, ContextPolicyFailClosed) && cap.MaxIn > 0 && promptTokens > 0 {
		pad := promptPad(promptTokens)
		remain = cap.MaxIn - promptTokens - pad
		if remain <= 0 {
			return false, remain
		}
		return true, remain
	}
	if cap.MaxIn > 0 && promptTokens > 0 {
		remain = cap.MaxIn - promptTokens - promptPad(promptTokens)
	}
	return true, remain
}
