package bedrockcompat

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	kitutil "github.com/QuantumNous/new-api/relaykit/relayconvert/kitutil"
	"github.com/QuantumNous/new-api/relaykit/types"
)

const (
	ValidationException         = "ValidationException"
	AccessDeniedException       = "AccessDeniedException"
	ResourceNotFoundException   = "ResourceNotFoundException"
	ThrottlingException         = "ThrottlingException"
	InternalServerException     = "InternalServerException"
	ServiceUnavailableException = "ServiceUnavailableException"
	ModelTimeoutException       = "ModelTimeoutException"
)

type RequestValidationError struct {
	Err error
}

func (e *RequestValidationError) Error() string {
	if e == nil || e.Err == nil {
		return "request validation failed"
	}
	return e.Err.Error()
}

func (e *RequestValidationError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func wrapRequestValidationError(err error) error {
	if err == nil {
		return nil
	}
	var validationErr *RequestValidationError
	if errors.As(err, &validationErr) {
		return err
	}
	return &RequestValidationError{Err: err}
}

func IsRequestValidationError(err error) bool {
	var validationErr *RequestValidationError
	return errors.As(err, &validationErr)
}

func NewValidationAPIError(err error) *types.NewAPIError {
	message := errorMessage(ValidationException, err)
	return types.WithClaudeError(types.ClaudeError{
		Type:    ValidationException,
		Message: message,
	}, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
}

// NormalizeAPIError converts an internal relay error into Bedrock error
// semantics before the Claude outer envelope is written to the client.
func NormalizeAPIError(apiErr *types.NewAPIError) *types.NewAPIError {
	if apiErr == nil {
		return nil
	}
	if apiErr.GetErrorType() == types.ErrorTypeClaudeError && isBedrockErrorType(string(apiErr.GetErrorCode())) {
		return apiErr
	}
	errorType := errorTypeForStatus(apiErr.StatusCode)
	if apiErr.GetErrorType() == types.ErrorTypeClaudeError {
		errorType = errorTypeForClaudeError(string(apiErr.GetErrorCode()), apiErr.StatusCode)
	}
	statusCode := apiErr.StatusCode
	if statusCode <= 0 || statusCode == http.StatusOK {
		statusCode = statusCodeForErrorType(errorType)
	}
	options := make([]types.NewAPIErrorOptions, 0, 1)
	if statusCode == http.StatusBadRequest || statusCode == http.StatusForbidden || statusCode == http.StatusNotFound || types.IsSkipRetryError(apiErr) {
		options = append(options, types.ErrOptionWithSkipRetry())
	}
	return types.WithClaudeError(types.ClaudeError{
		Type:    errorType,
		Message: errorMessage(errorType, errors.New(apiErr.Error())),
	}, statusCode, options...)
}

func FromHTTPResponse(resp *http.Response) *types.NewAPIError {
	if resp == nil {
		return types.WithClaudeError(types.ClaudeError{
			Type:    InternalServerException,
			Message: errorMessage(InternalServerException, errors.New("upstream response is nil")),
		}, http.StatusInternalServerError)
	}
	var body []byte
	var err error
	if resp.Body != nil {
		body, err = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
	}
	message := ""
	if err == nil && len(body) > 0 {
		var envelope struct {
			Error   types.ClaudeError `json:"error"`
			Message string            `json:"message"`
		}
		if kitutil.Unmarshal(body, &envelope) == nil {
			message = envelope.Error.Message
			if message == "" {
				message = envelope.Message
			}
		}
	}
	if message == "" {
		message = fmt.Sprintf("upstream returned HTTP status %d", resp.StatusCode)
	}
	errorType := errorTypeForStatus(resp.StatusCode)
	options := make([]types.NewAPIErrorOptions, 0, 1)
	if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound {
		options = append(options, types.ErrOptionWithSkipRetry())
	}
	return types.WithClaudeError(types.ClaudeError{
		Type:    errorType,
		Message: errorMessage(errorType, errors.New(message)),
	}, resp.StatusCode, options...)
}

func FromClaudeError(claudeError types.ClaudeError, statusCode int) *types.NewAPIError {
	errorType := errorTypeForClaudeError(claudeError.Type, statusCode)
	if statusCode <= 0 || statusCode == http.StatusOK {
		statusCode = statusCodeForErrorType(errorType)
	}
	options := make([]types.NewAPIErrorOptions, 0, 1)
	if statusCode == http.StatusBadRequest || statusCode == http.StatusForbidden || statusCode == http.StatusNotFound {
		options = append(options, types.ErrOptionWithSkipRetry())
	}
	return types.WithClaudeError(types.ClaudeError{
		Type:    errorType,
		Message: errorMessage(errorType, errors.New(claudeError.Message)),
	}, statusCode, options...)
}

func errorTypeForStatus(statusCode int) string {
	switch statusCode {
	case http.StatusBadRequest:
		return ValidationException
	case http.StatusUnauthorized, http.StatusForbidden:
		return AccessDeniedException
	case http.StatusNotFound:
		return ResourceNotFoundException
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return ModelTimeoutException
	case http.StatusTooManyRequests:
		return ThrottlingException
	case http.StatusServiceUnavailable:
		return ServiceUnavailableException
	default:
		if statusCode >= 500 {
			return InternalServerException
		}
		return ValidationException
	}
}

func isBedrockErrorType(errorType string) bool {
	switch errorType {
	case ValidationException, AccessDeniedException, ResourceNotFoundException,
		ThrottlingException, InternalServerException, ServiceUnavailableException,
		ModelTimeoutException:
		return true
	default:
		return false
	}
}

func errorTypeForClaudeError(errorType string, statusCode int) string {
	switch strings.ToLower(strings.TrimSpace(errorType)) {
	case "invalid_request_error", "invalid_request":
		return ValidationException
	case "authentication_error", "permission_error":
		return AccessDeniedException
	case "not_found_error":
		return ResourceNotFoundException
	case "rate_limit_error":
		return ThrottlingException
	case "overloaded_error":
		return ServiceUnavailableException
	default:
		return errorTypeForStatus(statusCode)
	}
}

func statusCodeForErrorType(errorType string) int {
	switch errorType {
	case ValidationException:
		return http.StatusBadRequest
	case AccessDeniedException:
		return http.StatusForbidden
	case ResourceNotFoundException:
		return http.StatusNotFound
	case ThrottlingException:
		return http.StatusTooManyRequests
	case ServiceUnavailableException:
		return http.StatusServiceUnavailable
	case ModelTimeoutException:
		return http.StatusGatewayTimeout
	default:
		return http.StatusInternalServerError
	}
}

func errorMessage(errorType string, err error) string {
	message := ""
	if err != nil {
		message = strings.TrimSpace(err.Error())
	}
	if message == "" {
		message = "request failed"
	}
	if strings.HasPrefix(message, errorType+":") {
		return message
	}
	return errorType + ": " + message
}
