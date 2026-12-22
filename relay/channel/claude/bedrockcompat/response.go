package bedrockcompat

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
)

// WriteError writes the AWS Bedrock Runtime error shape for the compatibility
// endpoint. Bedrock keeps the error type and request ID in response headers and
// returns only a message object in the JSON body.
func WriteError(c *gin.Context, apiErr *types.NewAPIError, requestID string, upstreamURLs ...string) {
	if c == nil {
		return
	}

	normalized := NormalizeAPIError(apiErr)
	if normalized == nil {
		normalized = NewValidationAPIError(nil)
	}
	claudeError := normalized.ToClaudeError(upstreamURLs...)
	errorType := strings.TrimSpace(claudeError.Type)
	if errorType == "" {
		errorType = ValidationException
	}
	message := strings.TrimSpace(claudeError.Message)
	if message == "" {
		message = "request failed"
	}

	c.Header("Content-Type", "application/json; charset=utf-8")
	c.Header("x-amzn-ErrorType", errorType)
	if strings.TrimSpace(requestID) != "" {
		c.Header("x-amzn-RequestId", requestID)
	}
	c.JSON(normalized.StatusCode, gin.H{"message": message})
}

// StreamErrorData writes the JSON error payload used after the /v1/messages
// SSE stream has already started. HTTP status and headers can no longer be
// changed at that point, so the payload follows the Bedrock message shape.
func StreamErrorData(c *gin.Context, apiErr *types.NewAPIError, upstreamURLs ...string) {
	if c == nil {
		return
	}

	normalized := NormalizeAPIError(apiErr)
	if normalized == nil {
		normalized = NewValidationAPIError(nil)
	}
	message := strings.TrimSpace(normalized.ToClaudeError(upstreamURLs...).Message)
	if message == "" {
		message = "request failed"
	}

	status, _ := common.GetContextKeyType[*relaycommon.StreamStatus](c, constant.ContextKeyResponseStreamStatus)
	if status == nil {
		status = relaycommon.NewStreamStatus()
		common.SetContextKey(c, constant.ContextKeyResponseStreamStatus, status)
	}
	status.MarkFailed(string(normalized.GetErrorCode()), string(normalized.GetErrorType()), normalized.StatusCode)
	c.SSEvent("error", gin.H{"message": message})
	if flusher, ok := c.Writer.(http.Flusher); ok {
		flusher.Flush()
	}
}
