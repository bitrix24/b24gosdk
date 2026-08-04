package b24gosdk

import (
	"errors"
	"strings"
)

// ErrorCode is the machine-readable code Bitrix24 puts in an error body.
//
// It is a string type rather than an enum on purpose: the portal ships new codes
// without warning, and a closed set would make an unknown one unexpressible.
// The constants below are spelling aids for the ones met most often, not a
// complete list — b24gosdk.Code("SOME_NEW_CODE") is equally valid.
type ErrorCode string

// Normalize folds a code to a canonical form for comparison.
//
// Bitrix24 is not consistent about case: REST errors come upper-cased
// (QUERY_LIMIT_EXCEEDED) while the OAuth ones come lower-cased (expired_token),
// and the same code has been seen both ways in the documentation. Comparing
// normalized forms means a caller never has to guess which spelling arrived.
func (c ErrorCode) Normalize() ErrorCode {
	return ErrorCode(strings.ToUpper(strings.TrimSpace(string(c))))
}

// Codes seen most often. The list is deliberately short: it covers what a caller
// routinely branches on, not everything the portal can answer.
const (
	// Rate and resource limits.
	CodeQueryLimitExceeded ErrorCode = "QUERY_LIMIT_EXCEEDED"
	CodeOperationTimeLimit ErrorCode = "OPERATION_TIME_LIMIT"
	CodeOverloadLimit      ErrorCode = "OVERLOAD_LIMIT"

	// Authorization.
	CodeExpiredToken      ErrorCode = "expired_token"
	CodeInvalidToken      ErrorCode = "invalid_token"
	CodeInvalidGrant      ErrorCode = "invalid_grant"
	CodeNoAuthFound       ErrorCode = "NO_AUTH_FOUND"
	CodeInsufficientScope ErrorCode = "insufficient_scope"

	// Method and rights.
	CodeMethodNotFound  ErrorCode = "ERROR_METHOD_NOT_FOUND"
	CodeAccessDenied    ErrorCode = "ACCESS_DENIED"
	CodePaymentRequired ErrorCode = "PAYMENT_REQUIRED"

	// Batch.
	CodeBatchLengthExceeded ErrorCode = "ERROR_BATCH_LENGTH_EXCEEDED"
	CodeBatchMethodNotAllow ErrorCode = "ERROR_BATCH_METHOD_NOT_ALLOWED"
)

// Frequently matched codes as ready sentinels.
var (
	ErrQueryLimitExceeded = Code(CodeQueryLimitExceeded)
	ErrOperationTimeLimit = Code(CodeOperationTimeLimit)
	ErrExpiredToken       = Code(CodeExpiredToken)
	ErrInvalidToken       = Code(CodeInvalidToken)
	ErrInvalidGrant       = Code(CodeInvalidGrant)
	ErrInsufficientScope  = Code(CodeInsufficientScope)
	ErrMethodNotFound     = Code(CodeMethodNotFound)
	ErrAccessDenied       = Code(CodeAccessDenied)
	ErrPaymentRequired    = Code(CodePaymentRequired)
)

// errCode is the sentinel type Code returns. It is unexported so the only way to
// build one is Code, which normalizes — a sentinel with an unnormalized code
// would silently never match.
type errCode ErrorCode

func (e errCode) Error() string { return "b24gosdk: " + string(e) }

// Code returns a sentinel error that errors.Is matches against any error
// carrying that code:
//
//	if errors.Is(err, b24gosdk.ErrMethodNotFound) { … }
//	if errors.Is(err, b24gosdk.Code("CREATE_DYNAMIC_TYPE_RESTRICTED")) { … }
//
// # Why not compare the string
//
// apiErr.Code == "ERROR_METHOD_NOT_FUND" compiles, runs, and quietly takes the
// wrong branch forever. Going through Code means the comparison is
// case-insensitive and the well-known codes have a named constant the compiler
// checks. A code the SDK has never heard of still works — the argument is a
// plain string type.
func Code(c ErrorCode) error { return errCode(c.Normalize()) }

// CodeOf reports the Bitrix24 error code an error carries, if any.
//
// ok is false for an error that is not an *APIError, and for an *APIError whose
// body carried no code — which happens when a proxy answers instead of the
// portal. Compare with the normalized constants, or use errors.Is with Code.
func CodeOf(err error) (ErrorCode, bool) {
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Code != "" {
		return ErrorCode(apiErr.Code).Normalize(), true
	}
	var sentinel errCode
	if errors.As(err, &sentinel) {
		return ErrorCode(sentinel), true
	}
	return "", false
}

// Is lets errors.Is match an *APIError against a Code sentinel.
//
// Matching is on the CODE ALONE, never on the HTTP status: OVERLOAD_LIMIT and
// QUERY_LIMIT_EXCEEDED both arrive as 503, so a status-based match would treat a
// manual block as a rate limit and retry something that must not be retried.
func (e *APIError) Is(target error) bool {
	var want errCode
	if !errors.As(target, &want) {
		return false
	}
	if e == nil || e.Code == "" {
		return false
	}
	return ErrorCode(e.Code).Normalize() == ErrorCode(want)
}
