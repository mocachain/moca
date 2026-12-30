package types_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/mocachain/moca/v2/x/sp/types"
)

func TestValidateEndpointURL(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{"empty", "", true},
		{"unparseable", "http://\n", true},
		{"fully qualified path disallowed", "http://127.0.0.1:9033/foo", true},
		{"root path ok", "http://127.0.0.1:9033/", false},
		{"no path ok", "http://127.0.0.1:9033", false},
		{"longest endpoint", "http://" + strings.Repeat("a", types.MaxEndpointLength-len("http://")), false},
		{"endpoint too long", "http://" + strings.Repeat("a", types.MaxEndpointLength-len("http://")+1), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := types.ValidateEndpointURL(tc.url)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}
