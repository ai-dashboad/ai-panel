package service

import (
	"fmt"
	"strings"

	"github.com/ai-dashboad/ai-panel/backend/internal/data"
)

// providerProto is the wire protocol a Provider row speaks.
func providerProto(p data.Provider) pproto {
	switch p.Protocol {
	case "anthropic":
		return protoAnthropic
	case "responses":
		return protoResponses
	case "":
		if p.ProviderCode == "anthropic" {
			return protoAnthropic
		}
	}
	return protoChat
}

// upstreamFor picks the protocol used towards the provider. A /v1/responses client
// talking to the official OpenAI/Azure providers stays on Responses (they serve
// both endpoints); everything else follows the provider's configured protocol.
func upstreamFor(p data.Provider, client pproto) pproto {
	up := providerProto(p)
	if client == protoResponses && up == protoChat && (p.ProviderCode == "openai" || p.ProviderCode == "azure") {
		return protoResponses
	}
	return up
}

// upstreamURL builds the request URL for the given upstream protocol.
// baseOverride, when non-empty, replaces p.BaseURL (per-key multi-endpoint).
func upstreamURL(p data.Provider, up pproto, baseOverride string) string {
	base := p.BaseURL
	if strings.TrimSpace(baseOverride) != "" {
		base = baseOverride
	}
	base = strings.TrimRight(base, "/")
	switch up {
	case protoAnthropic:
		if strings.HasSuffix(base, "/v1") {
			return base + "/messages"
		}
		return base + "/v1/messages"
	case protoResponses:
		return base + "/responses"
	default:
		return base + "/chat/completions"
	}
}

func parseClientReq(client pproto, body []byte) (*cReq, error) {
	switch client {
	case protoAnthropic:
		return parseAnthropicReq(body)
	case protoResponses:
		return parseResponsesReq(body)
	default:
		return parseChatReq(body)
	}
}

func encodeUpstreamReq(up pproto, c *cReq, stream bool) []byte {
	switch up {
	case protoAnthropic:
		return encodeAnthropicReq(c, stream)
	case protoResponses:
		return encodeResponsesReq(c, stream)
	default:
		return encodeChatReq(c, stream)
	}
}

func decodeUpstreamResp(up pproto, body []byte) (*cResp, error) {
	var (
		r   *cResp
		err error
	)
	switch up {
	case protoAnthropic:
		r, err = parseAnthropicResp(body)
	case protoResponses:
		r, err = parseResponsesResp(body)
	default:
		r, err = parseChatResp(body)
	}
	if err != nil {
		return nil, fmt.Errorf("invalid %s response: %w", up, err)
	}
	return r, nil
}

func encodeClientResp(client pproto, r *cResp, model, id string) []byte {
	switch client {
	case protoAnthropic:
		return encodeAnthropicResp(r, model, "msg_"+id)
	case protoResponses:
		return encodeResponsesResp(r, model, "resp_"+id)
	default:
		return encodeChatResp(r, model, "chatcmpl-"+id)
	}
}

// clientObjectID is the id prefix used for synthesized stream/response ids.
func clientObjectID(client pproto, id string) string {
	switch client {
	case protoAnthropic:
		return "msg_" + id
	case protoResponses:
		return "resp_" + id
	default:
		return "chatcmpl-" + id
	}
}

// estimateTokens is a crude chars/4 fallback used only when the upstream
// reported no usage (always flagged in the request log).
func estimateTokens(bytes int) int64 {
	if bytes <= 0 {
		return 0
	}
	return int64((bytes + 3) / 4)
}
