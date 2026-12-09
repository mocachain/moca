package server

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"github.com/rs/cors"
	"golang.org/x/sync/errgroup"

	rpcclient "github.com/cometbft/cometbft/rpc/client"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/server"
	"github.com/ethereum/go-ethereum/common"
	ethrpc "github.com/ethereum/go-ethereum/rpc"

	"github.com/cosmos/evm/rpc"
	"github.com/cosmos/evm/rpc/stream"
	serverconfig "github.com/cosmos/evm/server/config"
	servertypes "github.com/cosmos/evm/server/types"
	evmtypes "github.com/cosmos/evm/x/vm/types"

	svrconfig "github.com/mocachain/moca/v2/server/config"
	srvflags "github.com/mocachain/moca/v2/server/flags"
)

const shutdownTimeout = 200 * time.Millisecond

// AppWithPendingTxStream is implemented by *app.Moca. cosmos/evm's JSON-RPC
// server registers its pending-tx subscription stream on the app here, so that
// newPendingTransactions fires from CheckTx via the ante TxListenerDecorator.
type AppWithPendingTxStream interface {
	RegisterPendingTxListener(listener func(common.Hash))
}

// StartJSONRPC starts the JSON-RPC server
func StartJSONRPC(
	ctx context.Context,
	srvCtx *server.Context,
	clientCtx client.Context,
	g *errgroup.Group,
	config *svrconfig.AppConfig,
	indexer servertypes.EVMTxIndexer,
	app AppWithPendingTxStream,
) (*http.Server, error) {
	logger := srvCtx.Logger.With("module", "geth")

	// cosmos/evm's rpc backend and net namespace source the EVM chain id from
	// evm.evm-chain-id (viper). moca's flag/template default is 0: the keeper
	// maps 0 -> the cosmos/evm default at app construction (app/app.go), but
	// the rpc backend does not — it would run with chain id 0 and reject every
	// eth_sendRawTransaction. Mirror the keeper: when unset, pin viper to the
	// keeper's actual chain config so the RPC layer always matches consensus.
	if srvCtx.Viper.GetUint64(srvflags.EVMChainID) == 0 {
		if ethCfg := evmtypes.GetEthChainConfig(); ethCfg != nil && ethCfg.ChainID != nil {
			srvCtx.Viper.Set(srvflags.EVMChainID, ethCfg.ChainID.Uint64())
		}
	}

	// cosmos/evm's RPC layer is driven by its own server config.Config,
	// populated from the same viper instance moca's AppConfig reads
	// (mapstructure keys align). The backend independently re-reads the EVM
	// chain-id from viper (evm.evm-chain-id), matching the keeper.
	cevmCfg, err := serverconfig.GetConfig(srvCtx.Viper)
	if err != nil {
		return nil, err
	}

	// The in-process CometBFT client (local.New(tmNode)) implements EventsClient.
	// cosmos/evm's stream subscribes to it for newHeads/logs; pending txs arrive
	// via the ante TxListenerDecorator wired through RegisterPendingTxListener.
	evtClient, ok := clientCtx.Client.(rpcclient.EventsClient)
	if !ok {
		return nil, fmt.Errorf("client %T does not implement EventsClient", clientCtx.Client)
	}
	rpcStream := stream.NewRPCStreams(evtClient, logger, clientCtx.TxConfig.TxDecoder())
	app.RegisterPendingTxListener(rpcStream.ListenPendingTx)

	// TODO(cosmos-evm migration): bridge geth library logs into moca's
	// structured logger via an slog.Handler. Until that lands, geth library
	// logs go to geth's default sink instead of merging into moca's output.

	rpcServer := ethrpc.NewServer()
	rpcServer.SetBatchLimits(cevmCfg.JSONRPC.BatchRequestLimit, cevmCfg.JSONRPC.BatchResponseMaxSize)

	allowUnprotectedTxs := cevmCfg.JSONRPC.AllowUnprotectedTxs
	rpcAPIArr := cevmCfg.JSONRPC.API

	// mempool is nil: moca does not run cosmos/evm's experimental EVM mempool.
	// Every backend use of it is nil-guarded; pending nonce still works via
	// CometBFT UnconfirmedTxs.
	apis := rpc.GetRPCAPIs(srvCtx, clientCtx, rpcStream, allowUnprotectedTxs, indexer, rpcAPIArr, nil)

	for _, api := range apis {
		if err := rpcServer.RegisterName(api.Namespace, api.Service); err != nil {
			srvCtx.Logger.Error(
				"failed to register service in JSON RPC namespace",
				"namespace", api.Namespace,
				"service", api.Service,
			)
			return nil, err
		}
	}

	// Override personal_importRawKey / personal_newAccount with fork-typed
	// implementations (see personalForkAPI). go-ethereum's RegisterName
	// replaces same-named methods registered earlier, so this must come after
	// the cosmos/evm services above.
	for _, namespace := range rpcAPIArr {
		if namespace == "personal" {
			if err := rpcServer.RegisterName("personal", newPersonalForkAPI(srvCtx.Logger, clientCtx)); err != nil {
				return nil, err
			}
			break
		}
	}

	r := mux.NewRouter()
	r.HandleFunc("/", rpcServer.ServeHTTP).Methods("POST")

	handlerWithCors := cors.Default()
	if config.API.EnableUnsafeCORS {
		handlerWithCors = cors.AllowAll()
	}

	httpSrv := &http.Server{
		Addr:              config.JSONRPC.Address,
		Handler:           handlerWithCors.Handler(r),
		ReadHeaderTimeout: config.JSONRPC.HTTPTimeout,
		ReadTimeout:       config.JSONRPC.HTTPTimeout,
		WriteTimeout:      config.JSONRPC.HTTPTimeout,
		IdleTimeout:       config.JSONRPC.HTTPIdleTimeout,
	}
	httpSrvDone := make(chan struct{}, 1)

	ln, err := Listen(httpSrv.Addr, config)
	if err != nil {
		return nil, err
	}

	g.Go(func() error {
		srvCtx.Logger.Info("Starting JSON-RPC server", "address", config.JSONRPC.Address)
		errCh := make(chan error, 1)
		go func() {
			errCh <- httpSrv.Serve(ln)
		}()

		// Start a blocking select to wait for an indication to stop the server or that
		// the server failed to start properly.
		select {
		case <-ctx.Done():
			// The calling process canceled or closed the provided context, so we must
			// gracefully stop the JSON-RPC server.
			logger.Info("stopping JSON-RPC server...", "address", config.JSONRPC.Address, "timeout", shutdownTimeout)
			ctxShutdown, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
			defer cancel()
			if err := httpSrv.Shutdown(ctxShutdown); err != nil {
				logger.Error("failed to shutdown JSON-RPC server", "error", err.Error())
			}
			return nil
		case err := <-errCh:
			if err == http.ErrServerClosed {
				close(httpSrvDone)
				return nil
			}

			srvCtx.Logger.Error("failed to start JSON-RPC server", "error", err.Error())
			return err
		}
	})

	srvCtx.Logger.Info("Starting JSON WebSocket server", "address", config.JSONRPC.WsAddress)

	// moca's websockets shim (server/websockets.go): a thin copy of cosmos/evm's
	// WS server whose only behavioral difference is that subscribeNewHeads emits
	// the canonical CometBFT block hash (moca #232), so newHeads "hash" matches
	// eth_getBlockByNumber. It shares rpcStream so the HTTP filter APIs and the WS
	// subscriptions observe the same events.
	wsSrv := NewWebsocketsServer(clientCtx, srvCtx.Logger, rpcStream, &cevmCfg)
	wsSrv.Start()
	return httpSrv, nil
}
