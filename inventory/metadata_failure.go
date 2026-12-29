package inventory

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
)

const (
	MetadataNotFound       = "mvn_metadata_not_found"
	MetadataAuthentication = "mvn_metadata_authentication_failed"
	MetadataAuthorization  = "mvn_metadata_permission_denied"
	MetadataConnection     = "mvn_metadata_connection_failed"
	MetadataTimeout        = "mvn_metadata_timeout"
	MetadataCanceled       = "mvn_metadata_canceled"
	MetadataInvalid        = "mvn_metadata_invalid"
	MetadataUnavailable    = "mvn_metadata_unavailable"
	MetadataLayout         = "mvn_repository_layout_unsupported"
)

// ErrInvalidMetadata marks a fetched document rejected by the model parser.
var ErrInvalidMetadata = errors.New("invalid dependency metadata")

// MetadataHTTPError preserves status without exposing URLs or response contents.
type MetadataHTTPError struct{ Status int }

func (err MetadataHTTPError) Error() string {
	return fmt.Sprintf("repository returned HTTP %d", err.Status)
}

// MetadataFailureCode classifies typed failures without inspecting error wording.
func MetadataFailureCode(err error) string {
	var status MetadataHTTPError
	var network net.Error
	var syntax *xml.SyntaxError
	switch {
	case errors.Is(err, ErrInvalidMetadata):
		return MetadataInvalid
	case errors.Is(err, context.Canceled):
		return MetadataCanceled
	case errors.Is(err, context.DeadlineExceeded):
		return MetadataTimeout
	case errors.As(err, &status):
		switch status.Status {
		case http.StatusNotFound, http.StatusGone:
			return MetadataNotFound
		case http.StatusUnauthorized:
			return MetadataAuthentication
		case http.StatusForbidden:
			return MetadataAuthorization
		case http.StatusRequestTimeout, http.StatusGatewayTimeout:
			return MetadataTimeout
		default:
			return MetadataUnavailable
		}
	case errors.As(err, &network):
		if network.Timeout() {
			return MetadataTimeout
		}
		return MetadataConnection
	case errors.As(err, &syntax):
		return MetadataInvalid
	case errors.Is(err, fs.ErrNotExist):
		return MetadataNotFound
	default:
		return MetadataUnavailable
	}
}
