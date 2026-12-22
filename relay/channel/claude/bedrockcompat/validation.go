package bedrockcompat

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/QuantumNous/new-api/relaykit/dto"
	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
)

func validateRequest(request *dto.ClaudeRequest) error {
	if strings.TrimSpace(request.Model) == "" {
		return fmt.Errorf("model is required")
	}
	if strings.TrimSpace(request.Prompt) != "" {
		return fmt.Errorf("prompt is not supported by the Messages API")
	}
	if len(request.Messages) == 0 {
		return fmt.Errorf("messages must contain at least one message")
	}
	if request.MaxTokens == nil || *request.MaxTokens == 0 {
		return fmt.Errorf("max_tokens must be greater than zero")
	}
	if request.MaxTokensToSample != nil {
		return fmt.Errorf("max_tokens_to_sample is not supported by the Messages API")
	}
	if request.Temperature != nil && (*request.Temperature < 0 || *request.Temperature > 1) {
		return fmt.Errorf("temperature must be between 0 and 1")
	}
	if request.TopP != nil && (*request.TopP < 0 || *request.TopP > 1) {
		return fmt.Errorf("top_p must be between 0 and 1")
	}
	if request.TopK != nil && *request.TopK < 0 {
		return fmt.Errorf("top_k must be greater than or equal to zero")
	}
	if err := validateMessages(request.Messages); err != nil {
		return err
	}
	if err := validateThinking(request); err != nil {
		return err
	}
	if request.ToolChoice != nil && request.Tools == nil {
		return fmt.Errorf("tools is required when tool_choice is set")
	}
	if err := validateToolChoice(request.ToolChoice); err != nil {
		return err
	}
	if err := validateTools(request.Tools); err != nil {
		return err
	}
	return validateComplexFields(request)
}

func validateMessages(messages []dto.ClaudeMessage) error {
	for i, message := range messages {
		switch message.Role {
		case "user", "assistant":
		default:
			return fmt.Errorf("messages[%d].role must be user or assistant", i)
		}
		if message.Content == nil {
			return fmt.Errorf("messages[%d].content is required", i)
		}
	}
	return nil
}

func validateThinking(request *dto.ClaudeRequest) error {
	thinking := request.Thinking
	if thinking == nil {
		return nil
	}
	if thinking.Type == "enabled" || thinking.Type == "adaptive" || thinking.Type == "between_tools" {
		if request.Temperature != nil {
			return fmt.Errorf("temperature cannot be set when thinking is enabled")
		}
		if request.TopP != nil {
			return fmt.Errorf("top_p cannot be set when thinking is enabled")
		}
		if request.TopK != nil {
			return fmt.Errorf("top_k cannot be set when thinking is enabled")
		}
	}
	switch thinking.Type {
	case "enabled":
		if thinking.BudgetTokens == nil || *thinking.BudgetTokens <= 0 {
			return fmt.Errorf("thinking.budget_tokens must be greater than zero when thinking.type is enabled")
		}
	case "adaptive", "between_tools", "disabled":
		if (thinking.Type == "disabled" || thinking.Type == "between_tools") && thinking.BudgetTokens != nil {
			return fmt.Errorf("thinking.budget_tokens cannot be set when thinking.type is %s", thinking.Type)
		}
	default:
		return fmt.Errorf("thinking.type must be enabled, adaptive, between_tools, or disabled")
	}
	return nil
}

func validateToolChoice(choice any) error {
	if choice == nil {
		return nil
	}
	data, err := kitutil.Marshal(choice)
	if err != nil {
		return fmt.Errorf("tool_choice must be an object")
	}
	var fields struct {
		Type string `json:"type"`
		Name string `json:"name"`
	}
	if err := kitutil.Unmarshal(data, &fields); err != nil || fields.Type == "" {
		return fmt.Errorf("tool_choice.type is required")
	}
	switch fields.Type {
	case "auto", "any", "none":
		return nil
	case "tool":
		if strings.TrimSpace(fields.Name) == "" {
			return fmt.Errorf("tool_choice.name is required when tool_choice.type is tool")
		}
		return nil
	default:
		return fmt.Errorf("tool_choice.type is invalid")
	}
}

func validateTools(tools any) error {
	if tools == nil {
		return nil
	}
	data, err := kitutil.Marshal(tools)
	if err != nil {
		return fmt.Errorf("tools must be an array")
	}
	var items []json.RawMessage
	if err := kitutil.Unmarshal(data, &items); err != nil {
		return fmt.Errorf("tools must be an array")
	}
	for i, item := range items {
		if kitutil.GetJsonType(item) != "object" {
			return fmt.Errorf("tools[%d] must be an object", i)
		}
	}
	return nil
}

func validateComplexFields(request *dto.ClaudeRequest) error {
	for _, field := range []struct {
		name string
		data json.RawMessage
	}{
		{name: "cache_control", data: request.CacheControl},
		{name: "output_config", data: request.OutputConfig},
		{name: "output_format", data: request.OutputFormat},
		{name: "container", data: request.Container},
		{name: "metadata", data: request.Metadata},
	} {
		if err := validateRawJSONType(field.name, field.data, "object"); err != nil {
			return err
		}
	}
	if err := validateContextManagement(request.ContextManagement); err != nil {
		return err
	}
	if err := validateObjectArray("mcp_servers", request.McpServers); err != nil {
		return err
	}
	if err := validateObjectArray("safeguards", request.Safeguards); err != nil {
		return err
	}
	return validateRawJSONValue("fallbacks", request.Fallbacks, "object", "array")
}

func validateRawJSONType(name string, data json.RawMessage, want string) error {
	if len(data) == 0 || kitutil.GetJsonType(data) == "null" {
		return nil
	}
	if kitutil.GetJsonType(data) != want {
		return fmt.Errorf("%s must be a %s", name, want)
	}
	return nil
}

func validateRawJSONValue(name string, data json.RawMessage, allowed ...string) error {
	if len(data) == 0 || kitutil.GetJsonType(data) == "null" {
		return nil
	}
	actual := kitutil.GetJsonType(data)
	for _, want := range allowed {
		if actual == want {
			return nil
		}
	}
	return fmt.Errorf("%s has an invalid JSON type", name)
}

func validateContextManagement(data json.RawMessage) error {
	if len(data) == 0 || kitutil.GetJsonType(data) == "null" {
		return nil
	}
	if kitutil.GetJsonType(data) != "object" {
		return fmt.Errorf("context_management must be an object")
	}
	var fields map[string]json.RawMessage
	if err := kitutil.Unmarshal(data, &fields); err != nil {
		return fmt.Errorf("context_management must be an object")
	}
	edits, ok := fields["edits"]
	if !ok || kitutil.GetJsonType(edits) == "null" {
		return nil
	}
	if kitutil.GetJsonType(edits) != "array" {
		return fmt.Errorf("context_management.edits must be an array")
	}
	var items []json.RawMessage
	if err := kitutil.Unmarshal(edits, &items); err != nil {
		return fmt.Errorf("context_management.edits must be an array")
	}
	for i, item := range items {
		if kitutil.GetJsonType(item) != "object" {
			return fmt.Errorf("context_management.edits[%d] must be an object", i)
		}
	}
	return nil
}

func validateObjectArray(name string, data json.RawMessage) error {
	if len(data) == 0 || kitutil.GetJsonType(data) == "null" {
		return nil
	}
	if kitutil.GetJsonType(data) != "array" {
		return fmt.Errorf("%s must be an array", name)
	}
	var items []json.RawMessage
	if err := kitutil.Unmarshal(data, &items); err != nil {
		return fmt.Errorf("%s must be an array", name)
	}
	for i, item := range items {
		if kitutil.GetJsonType(item) != "object" {
			return fmt.Errorf("%s[%d] must be an object", name, i)
		}
	}
	return nil
}
