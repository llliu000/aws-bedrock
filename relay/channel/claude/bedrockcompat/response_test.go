package bedrockcompat

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnabledForContextFollowsSelectedChannel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())

	SetEnabledForContext(c, true)
	assert.True(t, EnabledForContext(c, dto.ChannelOtherSettings{}))

	SetEnabledForContext(c, false)
	assert.False(t, EnabledForContext(c, dto.ChannelOtherSettings{AWSBedrockCompat: true}))
}

func TestWriteErrorUsesBedrockEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)

	apiErr := FromClaudeError(types.ClaudeError{
		Type:    "invalid_request_error",
		Message: "tools.0.name must be str_replace_editor",
	}, http.StatusBadRequest)
	WriteError(c, apiErr, "req-bedrock-1")

	require.Equal(t, http.StatusBadRequest, recorder.Code)
	assert.JSONEq(t, `{"message":"tools.0.name must be str_replace_editor"}`, recorder.Body.String())
	assert.Equal(t, ValidationException, recorder.Header().Get("x-amzn-ErrorType"))
	assert.Equal(t, "req-bedrock-1", recorder.Header().Get("x-amzn-RequestId"))
	assert.NotContains(t, recorder.Body.String(), `"error"`)
	assert.NotContains(t, recorder.Body.String(), `"type"`)
}

func TestBedrockErrorStatusMapping(t *testing.T) {
	tests := []struct {
		name       string
		claudeType string
		wantType   string
		wantStatus int
	}{
		{name: "authentication", claudeType: "authentication_error", wantType: AccessDeniedException, wantStatus: http.StatusForbidden},
		{name: "not found", claudeType: "not_found_error", wantType: ResourceNotFoundException, wantStatus: http.StatusNotFound},
		{name: "rate limit", claudeType: "rate_limit_error", wantType: ThrottlingException, wantStatus: http.StatusTooManyRequests},
		{name: "overloaded", claudeType: "overloaded_error", wantType: ServiceUnavailableException, wantStatus: http.StatusServiceUnavailable},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			apiErr := FromClaudeError(types.ClaudeError{Type: test.claudeType, Message: "upstream failed"}, 400)
			normalized := NormalizeAPIError(apiErr)
			require.NotNil(t, normalized)
			assert.Equal(t, test.wantType, string(normalized.GetErrorCode()))
			assert.Equal(t, test.wantStatus, normalized.StatusCode)
		})
	}
}
