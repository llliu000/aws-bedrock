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

// PrepareRequest is the compatibility-layer entry point for a typed Claude
// Messages request. Request validation and normalization are added here in
// later stages. Keeping the dispatch in this package makes native Claude
// behavior explicit when the compatibility switch is disabled.
func PrepareRequest(c *gin.Context, request *dto.ClaudeRequest, settings dto.ChannelOtherSettings) error {
	if !Enabled(settings) {
		return nil
	}
	if request == nil {
		return errors.New("claude request is nil")
	}
	if err := NormalizeRequest(c, request); err != nil {
		return err
	}
	return validateRequest(request)
}
