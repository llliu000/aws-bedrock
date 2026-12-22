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
	ValidationException           = "ValidationException"
	AccessDeniedException         = "AccessDeniedException"
	ResourceNotFoundException     = "ResourceNotFoundException"
	ThrottlingException           = "ThrottlingException"
	InternalServerException       = "InternalServerException"
	ServiceUnavailableException   = "ServiceUnavailableException"
	ModelTimeoutException         = "ModelTimeoutException"
	ModelErrorException           = "ModelErrorException"
	ModelStreamErrorException     = "ModelStreamErrorException"
	ModelNotReadyException        = "ModelNotReadyException"
	ServiceQuotaExceededException = "ServiceQuotaExceededException"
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
	message := errorMessage(err)
	return types.WithClaudeError(types.ClaudeError{
		Type:    ValidationException,
		Message: message,
	}, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
}

// NormalizeAPIError converts an internal relay error into Bedrock Runtime error
// semantics before the compatibility response is written to the client.
func NormalizeAPIError(apiErr *types.NewAPIError) *types.NewAPIError {
	if apiErr == nil {
		return nil
	}
	if apiErr.GetErrorType() == types.ErrorTypeClaudeError && isBedrockErrorType(string(apiErr.GetErrorCode())) {
		errorType := string(apiErr.GetErrorCode())
		statusCode := statusCodeForErrorType(errorType)
		if apiErr.StatusCode == statusCode {
			return apiErr
		}
		return types.WithClaudeError(types.ClaudeError{
			Type:    errorType,
			Message: errorMessage(errors.New(apiErr.Error())),
		}, statusCode, skipRetryOption(statusCode, apiErr))
	}
	errorType := errorTypeForStatus(apiErr.StatusCode)
	if apiErr.GetErrorType() == types.ErrorTypeClaudeError {
		errorType = errorTypeForClaudeError(string(apiErr.GetErrorCode()), apiErr.StatusCode)
	}
	statusCode := statusCodeForErrorType(errorType)
	return types.WithClaudeError(types.ClaudeError{
		Type:    errorType,
		Message: errorMessage(errors.New(apiErr.Error())),
	}, statusCode, skipRetryOption(statusCode, apiErr))
}

func FromHTTPResponse(resp *http.Response) *types.NewAPIError {
	if resp == nil {
		return types.WithClaudeError(types.ClaudeError{
			Type:    InternalServerException,
			Message: errorMessage(errors.New("upstream response is nil")),
		}, http.StatusInternalServerError)
	}
	var body []byte
	var err error
	if resp.Body != nil {
		body, err = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
	}
	message := ""
	upstreamType := ""
	if err == nil && len(body) > 0 {
		var envelope struct {
			Error   types.ClaudeError `json:"error"`
			Message string            `json:"message"`
			Type    string            `json:"__type"`
		}
		if kitutil.Unmarshal(body, &envelope) == nil {
			message = envelope.Error.Message
			if message == "" {
				message = envelope.Message
			}
			upstreamType = envelope.Error.Type
			if upstreamType == "" {
				upstreamType = envelope.Type
			}
		}
	}
	if message == "" {
		message = fmt.Sprintf("upstream returned HTTP status %d", resp.StatusCode)
	}
	errorType := errorTypeForStatus(resp.StatusCode)
	if headerType := strings.TrimSpace(resp.Header.Get("x-amzn-ErrorType")); headerType != "" {
		errorType = errorTypeForClaudeError(headerType, resp.StatusCode)
	} else if strings.TrimSpace(upstreamType) != "" {
		errorType = errorTypeForClaudeError(upstreamType, resp.StatusCode)
	}
	statusCode := statusCodeForErrorType(errorType)
	return types.WithClaudeError(types.ClaudeError{
		Type:    errorType,
		Message: errorMessage(errors.New(message)),
	}, statusCode, skipRetryOption(statusCode, nil))
}

func FromClaudeError(claudeError types.ClaudeError, statusCode int) *types.NewAPIError {
	errorType := errorTypeForClaudeError(claudeError.Type, statusCode)
	statusCode = statusCodeForErrorType(errorType)
	return types.WithClaudeError(types.ClaudeError{
		Type:    errorType,
		Message: errorMessage(errors.New(claudeError.Message)),
	}, statusCode, skipRetryOption(statusCode, nil))
}

func skipRetryOption(statusCode int, apiErr *types.NewAPIError) types.NewAPIErrorOptions {
	if statusCode == http.StatusBadRequest || statusCode == http.StatusForbidden || statusCode == http.StatusNotFound || (apiErr != nil && types.IsSkipRetryError(apiErr)) {
		return types.ErrOptionWithSkipRetry()
	}
	return func(*types.NewAPIError) {}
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
	case http.StatusRequestEntityTooLarge:
		return ValidationException
	case http.StatusFailedDependency:
		return ModelErrorException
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
		ModelTimeoutException, ModelErrorException, ModelStreamErrorException,
		ModelNotReadyException, ServiceQuotaExceededException:
		return true
	default:
		return false
	}
}

func errorTypeForClaudeError(errorType string, statusCode int) string {
	errorType = strings.ToLower(strings.TrimSpace(errorType))
	if separator := strings.LastIndexAny(errorType, "#:"); separator >= 0 {
		errorType = errorType[separator+1:]
	}
	switch errorType {
	case "invalid_request_error", "invalid_request":
		return ValidationException
	case "validationexception":
		return ValidationException
	case "authentication_error", "permission_error":
		return AccessDeniedException
	case "accessdeniedexception":
		return AccessDeniedException
	case "not_found_error":
		return ResourceNotFoundException
	case "resourcenotfoundexception":
		return ResourceNotFoundException
	case "rate_limit_error":
		return ThrottlingException
	case "throttlingexception":
		return ThrottlingException
	case "overloaded_error":
		return ServiceUnavailableException
	case "serviceunavailableexception":
		return ServiceUnavailableException
	case "model_error", "model_error_exception":
		return ModelErrorException
	case "modelerrorexception":
		return ModelErrorException
	case "model_stream_error", "model_stream_error_exception":
		return ModelStreamErrorException
	case "modelstreamerrorexception":
		return ModelStreamErrorException
	case "model_not_ready", "model_not_ready_exception":
		return ModelNotReadyException
	case "modelnotreadyexception":
		return ModelNotReadyException
	case "service_quota_exceeded", "service_quota_exceeded_exception":
		return ServiceQuotaExceededException
	case "servicequotaexceededexception":
		return ServiceQuotaExceededException
	case "modeltimeoutexception":
		return ModelTimeoutException
	case "internalserverexception":
		return InternalServerException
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
		return http.StatusRequestTimeout
	case ModelErrorException, ModelStreamErrorException:
		return http.StatusFailedDependency
	case ModelNotReadyException:
		return http.StatusTooManyRequests
	case ServiceQuotaExceededException:
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

func errorMessage(err error) string {
	message := ""
	if err != nil {
		message = strings.TrimSpace(err.Error())
	}
	if message == "" {
		message = "request failed"
	}
	return message
}
