package server

import (
	"testing"

	"github.com/spf13/cast"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"

	"github.com/cosmos/cosmos-sdk/server"

	srvflags "github.com/mocachain/moca/v2/server/flags"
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

// TestStartCmdCustomJSTracersFlag checks that start registers
// --json-rpc.enable-custom-js-tracers, off by default.
func TestStartCmdCustomJSTracersFlag(t *testing.T) {
	cmd := StartCmd(NewDefaultStartOptions(nil, t.TempDir()))
	v := viper.New()
	require.NoError(t, v.BindPFlags(cmd.Flags()))
	require.False(t, v.GetBool(srvflags.JSONRPCEnableCustomJSTracers))

	require.NoError(t, cmd.ParseFlags([]string{"--" + srvflags.JSONRPCEnableCustomJSTracers}))
	require.True(t, v.GetBool(srvflags.JSONRPCEnableCustomJSTracers))
}
