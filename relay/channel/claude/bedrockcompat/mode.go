package bedrockcompat

import (
	"errors"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
)

// Enabled reports whether the Anthropic channel is configured to use the
// AWS Bedrock compatibility layer.
func Enabled(settings dto.ChannelOtherSettings) bool {
	return settings.AWSBedrockCompat
}

// ApplyMappedModel uses the model name already resolved by the channel's
// normal local model-mapping flow. It intentionally performs no AWS model ID
// conversion or regional prefixing.
func ApplyMappedModel(request *dto.ClaudeRequest, upstreamModelName string) {
	if request == nil || upstreamModelName == "" {
		return
	}
	request.SetModelName(upstreamModelName)
}

// PrepareRequest is the compatibility-layer entry point for a typed Claude
// Messages request. Keeping the dispatch in this package makes native Claude
// behavior explicit when the compatibility switch is disabled.
func PrepareRequest(c *gin.Context, request *dto.ClaudeRequest, settings dto.ChannelOtherSettings) error {
	if !Enabled(settings) {
		return nil
	}
	if request == nil {
		return errors.New("claude request is nil")
	}
	if err := NormalizeRequest(c, request); err != nil {
		return wrapRequestValidationError(err)
	}
	return wrapRequestValidationError(validateRequest(request))
}
