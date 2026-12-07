package keeper

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCheckTracer(t *testing.T) {
	jsSource := `{data: [], fault: function(log) {}, step: function(log) {}, result: function() { return this.data; }}`

	testCases := []struct {
		name     string
		tracer   string
		enableJS bool
		expErr   error
	}{
		{"no tracer", "", false, nil},
		{"4byteTracer", "4byteTracer", false, nil},
		{"callTracer", "callTracer", false, nil},
		{"noopTracer", "noopTracer", false, nil},
		{"prestateTracer", "prestateTracer", false, nil},
		{"revertReasonTracer", "revertReasonTracer", false, nil},
		{"javascript source", jsSource, false, ErrCustomJSTracerDisabled},
		{"bundled javascript tracer name", "bigramTracer", false, ErrCustomJSTracerDisabled},
		{"unknown name", "invalid_tracer", false, ErrCustomJSTracerDisabled},
		{"javascript source with custom tracers enabled", jsSource, true, nil},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			k := (&Keeper{}).SetEnableCustomJSTracers(tc.enableJS)
			require.ErrorIs(t, k.checkTracer(tc.tracer), tc.expErr)
		})
	}
}
