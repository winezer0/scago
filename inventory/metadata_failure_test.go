package inventory

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"testing"
)

func TestMetadataFailureCode(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code string
	}{
		{"not found", MetadataHTTPError{Status: 404}, MetadataNotFound},
		{"authentication", fmt.Errorf("wrapped: %w", MetadataHTTPError{Status: 401}), MetadataAuthentication},
		{"forbidden", MetadataHTTPError{Status: 403}, MetadataAuthentication},
		{"connection", &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("refused")}, MetadataConnection},
		{"timeout", context.DeadlineExceeded, MetadataTimeout},
		{"cancel", context.Canceled, MetadataCanceled},
		{"invalid POM", &xml.SyntaxError{Msg: "invalid model"}, MetadataInvalid},
		{"unknown", errors.New("opaque failure"), MetadataUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := MetadataFailureCode(tc.err); got != tc.code {
				t.Fatalf("got %q, want %q", got, tc.code)
			}
		})
	}
}
