package bedrockcompat

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/relaykit/dto"
	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
	"github.com/gin-gonic/gin"
)

const headerStateContextKey = "claude.bedrockcompat.header_state"

type headerState struct {
	Beta []string
}

// NormalizeRequest removes Bedrock-only body header fields after validating
// their JSON shape. Beta values are kept in the request context so the Claude
// adaptor can send them as an upstream HTTP header.
func NormalizeRequest(c *gin.Context, request *dto.ClaudeRequest) error {
	state := headerState{}
	if raw, ok := request.Extra["anthropic_version"]; ok {
		var version string
		if err := kitutil.Unmarshal(raw, &version); err != nil || strings.TrimSpace(version) == "" {
			return fmt.Errorf("anthropic_version must be a non-empty string")
		}
		delete(request.Extra, "anthropic_version")
	}
	if raw, ok := request.Extra["anthropic_beta"]; ok {
		beta, err := decodeBetaValues(raw)
		if err != nil {
			return err
		}
		state.Beta = beta
		delete(request.Extra, "anthropic_beta")
	}
	if c != nil {
		c.Set(headerStateContextKey, state)
	}
	return nil
}

func decodeBetaValues(raw json.RawMessage) ([]string, error) {
	switch kitutil.GetJsonType(raw) {
	case "string":
		var value string
		if err := kitutil.Unmarshal(raw, &value); err != nil {
			return nil, fmt.Errorf("anthropic_beta must be a string or an array of strings")
		}
		return splitBetaValues(value), nil
	case "array":
		var values []string
		if err := kitutil.Unmarshal(raw, &values); err != nil {
			return nil, fmt.Errorf("anthropic_beta must be a string or an array of strings")
		}
		return normalizeBetaValues(values), nil
	default:
		return nil, fmt.Errorf("anthropic_beta must be a string or an array of strings")
	}
}

func splitBetaValues(value string) []string {
	values := make([]string, 0)
	for token := range strings.SplitSeq(value, ",") {
		values = append(values, token)
	}
	return normalizeBetaValues(values)
}

func normalizeBetaValues(values []string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

// ApplyHeaders applies Beta values extracted from the request body. The
// native Claude API always receives its standard version header.
func ApplyHeaders(c *gin.Context, headers *http.Header) {
	if headers == nil {
		return
	}
	state, ok := headerStateFromContext(c)
	if !ok {
		return
	}
	headerValues := make([]string, 0)
	for _, value := range headers.Values("anthropic-beta") {
		headerValues = append(headerValues, splitBetaValues(value)...)
	}
	headerValues = append(headerValues, state.Beta...)
	headerValues = normalizeBetaValues(headerValues)
	if len(headerValues) > 0 {
		headers.Set("anthropic-beta", strings.Join(headerValues, ","))
	}
	headers.Set("anthropic-version", "2023-06-01")
}

func headerStateFromContext(c *gin.Context) (headerState, bool) {
	if c == nil {
		return headerState{}, false
	}
	value, exists := c.Get(headerStateContextKey)
	if !exists {
		return headerState{}, false
	}
	state, ok := value.(headerState)
	return state, ok
}
