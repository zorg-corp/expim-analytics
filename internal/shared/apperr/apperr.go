package apperr

type Code string

const (
	CodeValidation        Code = "validation_error"
	CodeInsufficientStock Code = "insufficient_stock"
	CodeNotFound          Code = "not_found"
	CodeMethodNotAllowed  Code = "method_not_allowed"
	CodeInternal          Code = "internal"
)

type Error struct {
	Code    Code
	Message string
	Details map[string]any
	cause   error
}

func New(code Code, message string, details map[string]any) *Error {
	return &Error{Code: code, Message: message, Details: details}
}

func Wrap(code Code, message string, cause error) *Error {
	return &Error{Code: code, Message: message, cause: cause}
}

func Validation(message string, details map[string]any) *Error {
	return New(CodeValidation, message, details)
}

func NotFound(message string) *Error {
	return New(CodeNotFound, message, nil)
}

func Internal(cause error) *Error {
	return Wrap(CodeInternal, "internal error", cause)
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.cause != nil {
		return e.Message + ": " + e.cause.Error()
	}
	return e.Message
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}
