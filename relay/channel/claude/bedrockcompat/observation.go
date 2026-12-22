package bedrockcompat

import (
	"encoding/json"
	"net/http"
	"slices"

	"github.com/QuantumNous/new-api/logger"
	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
	"github.com/gin-gonic/gin"
)

// LogRequestHeaders records only non-sensitive upstream protocol headers.
func LogRequestHeaders(c *gin.Context, model string, headers http.Header) {
	if c == nil {
		return
	}
	logger.LogDebug(c, "bedrock compatibility upstream headers model=%q anthropic-version=%q anthropic-beta=%q", model, headers.Get("anthropic-version"), headers.Get("anthropic-beta"))
}

// LogRequestBody records the final top-level fields sent upstream without
// logging their values. The full request body remains controlled by the
// existing debug logging policy in the relay handler.
func LogRequestBody(c *gin.Context, model string, body []byte) {
	if c == nil {
		return
	}
	var fields map[string]json.RawMessage
	if err := kitutil.Unmarshal(body, &fields); err != nil {
		logger.LogDebug(c, "bedrock compatibility upstream request model=%q fields=<invalid-json>", model)
		return
	}
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	slices.Sort(names)
	logger.LogDebug(c, "bedrock compatibility upstream request model=%q fields=%v", model, names)
}

func LogUpstreamError(c *gin.Context, statusCode int, errorType, message string) {
	if c == nil {
		return
	}
	logger.LogDebug(c, "bedrock compatibility upstream error status=%d type=%q message=%q", statusCode, errorType, message)
}
