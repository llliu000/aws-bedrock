package bedrockcompat

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/gin-gonic/gin"
)

const contextEnabledKey = "claude.bedrockcompat.enabled"

// SetEnabledForContext records the effective compatibility mode for the
// currently selected channel. Channel selection can change during a retry, so
// callers must set this value on every selection.
func SetEnabledForContext(c *gin.Context, enabled bool) {
	if c != nil {
		c.Set(contextEnabledKey, enabled)
	}
}

// Enabled reports whether the Anthropic channel is configured to use the
// AWS Bedrock compatibility layer.
func Enabled(settings dto.ChannelOtherSettings) bool {
	return settings.AWSBedrockCompat
}

// EnabledForContext treats the selected channel metadata and the distributor's
// context snapshot as equivalent sources of truth. Retries and adaptor paths
// can observe one before the other has been rebuilt.
func EnabledForContext(c *gin.Context, settings dto.ChannelOtherSettings) bool {
	if c != nil {
		if value, exists := c.Get(contextEnabledKey); exists {
			if enabled, ok := value.(bool); ok {
				return enabled
			}
		}
	}
	if Enabled(settings) {
		return true
	}
	if c == nil {
		return false
	}
	contextSettings, ok := common.GetContextKeyType[dto.ChannelOtherSettings](c, constant.ContextKeyChannelOtherSetting)
	return ok && Enabled(contextSettings)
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
	if !EnabledForContext(c, settings) {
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
