package server

import (
	"encoding/json"
	"testing"

	"github.com/ethereum/go-ethereum/eth/tracers"
	_ "github.com/ethereum/go-ethereum/eth/tracers/js"
	_ "github.com/ethereum/go-ethereum/eth/tracers/native"
	ethparams "github.com/ethereum/go-ethereum/params"
	"github.com/spf13/cast"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"

	"github.com/cosmos/cosmos-sdk/server"

	"github.com/mocachain/moca/v2/server/config"
)

// TestStartCmdQueryGasLimitFlag checks that start accepts --query-gas-limit and
// binds it to the key the app creator reads, defaulting to 0 (unbounded).
func TestStartCmdQueryGasLimitFlag(t *testing.T) {
	cmd := StartCmd(NewDefaultStartOptions(nil, t.TempDir()))
	v := viper.New()
	require.NoError(t, v.BindPFlags(cmd.Flags()))
	require.Zero(t, cast.ToUint64(v.Get(server.FlagQueryGasLimit)))

	require.NoError(t, cmd.ParseFlags([]string{"--" + server.FlagQueryGasLimit, "50000"}))
	require.Equal(t, uint64(50000), cast.ToUint64(v.Get(server.FlagQueryGasLimit)))
}

// TestStartCmdEnableCustomJSTracersFlag checks that start accepts
// --json-rpc.enable-custom-js-tracers, defaulting to false, and that it reaches
// the server config.
func TestStartCmdEnableCustomJSTracersFlag(t *testing.T) {
	const key = "json-rpc.enable-custom-js-tracers"

	cmd := StartCmd(NewDefaultStartOptions(nil, t.TempDir()))
	f := cmd.Flags().Lookup(key)
	require.NotNil(t, f)
	require.Equal(t, "false", f.DefValue)

	v := viper.New()
	require.NoError(t, v.BindPFlags(cmd.Flags()))
	require.False(t, v.GetBool(key))
	cfg, err := config.GetConfig(v)
	require.NoError(t, err)
	require.False(t, cfg.JSONRPC.EnableCustomJSTracers)

	require.NoError(t, cmd.ParseFlags([]string{"--" + key + "=true"}))
	require.True(t, v.GetBool(key))
	cfg, err = config.GetConfig(v)
	require.NoError(t, err)
	require.True(t, cfg.JSONRPC.EnableCustomJSTracers)
}

// TestDisableCustomJSTracers checks that the switch rejects custom JavaScript
// tracer code, also as a muxTracer child, and keeps registered tracers working.
func TestDisableCustomJSTracers(t *testing.T) {
	// the switch is process-wide; restore the directory for the rest of the binary
	saved := tracers.DefaultDirectory
	t.Cleanup(func() { tracers.DefaultDirectory = saved })

	const (
		jsTracer      = `{result: function() { return "ok"; }, fault: function() {}}`
		jsThrowMarker = "js tracer code evaluated"
		jsThrow       = `(function() { throw new Error("` + jsThrowMarker + `"); })()`
	)
	newTracer := func(name string, cfg json.RawMessage) error {
		tr, err := tracers.DefaultDirectory.New(name, &tracers.Context{}, cfg, ethparams.TestChainConfig)
		if err == nil {
			require.NotNil(t, tr)
		}
		return err
	}
	muxCfg := func(children ...string) json.RawMessage {
		m := make(map[string]json.RawMessage, len(children))
		for _, c := range children {
			m[c] = json.RawMessage("{}")
		}
		bz, err := json.Marshal(m)
		require.NoError(t, err)
		return bz
	}

	// before the switch the JavaScript evaluator runs the code
	require.NoError(t, newTracer(jsTracer, nil))
	require.ErrorContains(t, newTracer(jsThrow, nil), jsThrowMarker)
	require.NoError(t, newTracer("muxTracer", muxCfg("callTracer", jsTracer)))

	DisableCustomJSTracers()

	require.ErrorIs(t, newTracer(jsTracer, nil), ErrCustomJSTracerDisabled)
	require.ErrorIs(t, newTracer(jsThrow, nil), ErrCustomJSTracerDisabled)
	require.ErrorIs(t, newTracer("muxTracer", muxCfg("callTracer", jsTracer)), ErrCustomJSTracerDisabled)

	require.NoError(t, newTracer("callTracer", nil))
	require.NoError(t, newTracer("prestateTracer", nil))
	require.NoError(t, newTracer("muxTracer", muxCfg("callTracer", "4byteTracer")))
}
