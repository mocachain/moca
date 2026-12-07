package rpc

import (
	"path/filepath"
	"testing"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/server"
	ethrpc "github.com/ethereum/go-ethereum/rpc"
	"github.com/stretchr/testify/require"

	"github.com/evmos/evmos/v12/rpc/namespaces/ethereum/debug"
)

const (
	errCodeMethodNotFound = -32601
	errCodeInvalidParams  = -32602
)

// callErrCode returns the JSON-RPC error code of a call, or 0 if the call succeeds.
func callErrCode(t *testing.T, c *ethrpc.Client, result interface{}, method string, args ...interface{}) int {
	t.Helper()
	err := c.Call(result, method, args...)
	if err == nil {
		return 0
	}
	var rpcErr ethrpc.Error
	require.ErrorAs(t, err, &rpcErr)
	return rpcErr.ErrorCode()
}

// TestProfileAPIsJoinDebugNamespace checks that the profile entry serves the Go runtime
// profiling methods under their debug_ names, next to the tracing methods, and that
// they are not served without it.
func TestProfileAPIsJoinDebugNamespace(t *testing.T) {
	ctx := server.NewDefaultContext()

	apis := GetRPCAPIs(ctx, client.Context{}, nil, false, nil, []string{ProfileAPIs})
	require.Len(t, apis, 1)
	require.Equal(t, DebugNamespace, apis[0].Namespace)
	require.IsType(t, &debug.ProfileAPI{}, apis[0].Service)

	srv := ethrpc.NewServer()
	defer srv.Stop()
	require.NoError(t, srv.RegisterName(DebugNamespace, debug.NewAPI(ctx, nil)))
	c := ethrpc.DialInProc(srv)
	defer c.Close()

	// debug alone: tracing is served (a malformed hash fails argument decoding,
	// before the backend is used), profiling is not.
	require.Equal(t, errCodeInvalidParams, callErrCode(t, c, nil, "debug_traceTransaction", "x"))
	require.Equal(t, errCodeMethodNotFound, callErrCode(t, c, nil, "debug_memStats"))

	for _, api := range apis {
		require.NoError(t, srv.RegisterName(api.Namespace, api.Service))
	}

	// debug plus profile: both sets are served under debug.
	var stats map[string]interface{}
	require.Equal(t, 0, callErrCode(t, c, &stats, "debug_memStats"))
	require.NotEmpty(t, stats)
	file := filepath.Join(t.TempDir(), "mem.prof")
	require.Equal(t, 0, callErrCode(t, c, nil, "debug_writeMemProfile", file))
	require.FileExists(t, file)
	require.Equal(t, errCodeInvalidParams, callErrCode(t, c, nil, "debug_traceTransaction", "x"))
	require.Equal(t, errCodeMethodNotFound, callErrCode(t, c, nil, "profile_memStats"))
}
