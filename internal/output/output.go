package output

import (
	"encoding/json"
	"fmt"
	"io"

	"gopkg.in/yaml.v3"
)

type Code string

const (
	Usage         Code = "invalid_arguments"
	Auth          Code = "authentication_failed"
	NotFound      Code = "not_found"
	Conflict      Code = "conflict"
	Timeout       Code = "timeout"
	Connection    Code = "connection_failed"
	API           Code = "api_failed"
	Write         Code = "output_failed"
	Canceled      Code = "canceled"
	General       Code = "operation_failed"
	GuestFailed   Code = "guest_nonzero"
	GuestCanceled Code = "guest_canceled"
	GuestTimedOut Code = "guest_timeout"
	GuestUnknown  Code = "guest_outcome_unknown"
)

type Error struct {
	Code        Code
	Message     string
	Phase       string
	Reason      string
	ExecutionID string
}

func (e *Error) Error() string { return e.Message }

func Failure(code Code, message string) error { return &Error{Code: code, Message: message} }

type Diagnostic struct {
	Code        Code   `json:"code" yaml:"code"`
	Message     string `json:"message" yaml:"message"`
	ExitCode    int    `json:"exitCode" yaml:"exitCode"`
	Phase       string `json:"phase,omitempty" yaml:"phase,omitempty"`
	Reason      string `json:"reason,omitempty" yaml:"reason,omitempty"`
	ExecutionID string `json:"executionId,omitempty" yaml:"executionId,omitempty"`
}

func Describe(err error) Diagnostic {
	codes := map[Code]int{
		General: 1, Usage: 2, Auth: 3, NotFound: 4, Conflict: 5, Timeout: 6,
		Connection: 7, API: 8, Write: 9, Canceled: 130,
		GuestFailed: 10, GuestCanceled: 11, GuestTimedOut: 12, GuestUnknown: 13,
	}
	value := Diagnostic{Code: General, Message: "Operation failed."}
	if safe, ok := err.(*Error); ok {
		value.Code, value.Message, value.Phase = safe.Code, safe.Message, safe.Phase
		value.Reason, value.ExecutionID = safe.Reason, safe.ExecutionID
	}
	value.ExitCode = codes[value.Code]
	return value
}

func Diagnose(err error, w io.Writer, format string) int {
	value := Describe(err)
	if format == "json" {
		_ = json.NewEncoder(w).Encode(map[string]Diagnostic{"error": value})
	} else {
		if value.ExecutionID != "" {
			_, _ = fmt.Fprintf(w, "Error: %s Execution ID: %s\n", value.Message, value.ExecutionID)
		} else {
			_, _ = fmt.Fprintln(w, "Error:", value.Message)
		}
	}
	return value.ExitCode
}

func Print(w io.Writer, format string, data any, human func(io.Writer) error) error {
	var err error
	switch format {
	case "json":
		encoder := json.NewEncoder(w)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(data)
	case "yaml":
		err = YAML(w, data)
	default:
		err = human(w)
	}
	if err != nil {
		return Failure(Write, "Unable to write command output.")
	}
	return nil
}

func YAML(w io.Writer, data any) error {
	encoder := yaml.NewEncoder(w)
	encoder.SetIndent(2)
	if err := encoder.Encode(data); err != nil {
		return err
	}
	return encoder.Close()
}
