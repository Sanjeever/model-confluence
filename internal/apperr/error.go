// Package apperr 为管理后台提供稳定错误码，保留原始错误和错误链。
package apperr

import "errors"

type Details struct {
	Code   string            `json:"error_code,omitempty"`
	Params map[string]string `json:"error_params,omitempty"`
}

type codedError struct {
	Details
	cause error
}

func (e *codedError) Error() string { return e.cause.Error() }
func (e *codedError) Unwrap() error { return e.cause }

func New(code, message string) error {
	return Wrap(code, errors.New(message), nil)
}

func Wrap(code string, cause error, params map[string]string) error {
	return &codedError{Details{code, params}, cause}
}

func Describe(err error) Details {
	var e *codedError
	if errors.As(err, &e) {
		return e.Details
	}
	return Details{}
}

type Response struct {
	Details
	Message string `json:"error"`
}

func From(err error) Response {
	return Response{Describe(err), err.Error()}
}
