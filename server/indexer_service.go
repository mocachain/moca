package server

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cometbft/cometbft/libs/service"
	rpcclient "github.com/cometbft/cometbft/rpc/client"
	coretypes "github.com/cometbft/cometbft/rpc/core/types"
	"github.com/cometbft/cometbft/types"

	servertypes "github.com/cosmos/evm/server/types"
)

const (
	ServiceName = "EVMIndexerService"

	NewBlockWaitTimeout = 60 * time.Second

	// stopTimeout bounds how long OnStop waits for the indexing loop to return.
	stopTimeout = 10 * time.Second
)

// EVMIndexerService indexes transactions for json-rpc service.
type EVMIndexerService struct {
	service.BaseService

	txIdxr servertypes.EVMTxIndexer
	client rpcclient.Client

	stop     chan struct{} // closed by Stop
	stopOnce sync.Once
	done     chan struct{} // closed when OnStart returns
}

// NewEVMIndexerService returns a new service instance.
func NewEVMIndexerService(
	txIdxr servertypes.EVMTxIndexer,
	client rpcclient.Client,
) *EVMIndexerService {
	is := &EVMIndexerService{
		txIdxr: txIdxr,
		client: client,
		stop:   make(chan struct{}),
		done:   make(chan struct{}),
	}
	is.BaseService = *service.NewBaseService(nil, ServiceName, is)
	return is
}

// OnStart implements service.Service by subscribing for new blocks
// and indexing them by events, until Stop is called.
func (eis *EVMIndexerService) OnStart() error {
	defer close(eis.done)
	select {
	case <-eis.stop:
		return nil
	default:
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-eis.stop:
			cancel()
		case <-ctx.Done():
		}
	}()

	status, err := eis.client.Status(ctx)
	if err != nil {
		return err
	}
	// latestBlock is written by the new-block subscription goroutine and read
	// by the indexing loop below — keep the access atomic (data race in the
	// pre-fix copy and in upstream cosmos/evm as of v0.6.0).
	var latestBlock atomic.Int64
	latestBlock.Store(status.SyncInfo.LatestBlockHeight)
	newBlockSignal := make(chan struct{}, 1)

	// Use SubscribeUnbuffered here to ensure both subscriptions does not get
	// canceled due to not pulling messages fast enough. Cause this might
	// sometimes happen when there are no other subscribers.
	blockHeadersChan, err := eis.client.Subscribe(
		ctx,
		ServiceName,
		types.QueryForEvent(types.EventNewBlockHeader).String(),
		0)
	if err != nil {
		return err
	}
	defer func() {
		unsubCtx, unsubCancel := context.WithTimeout(context.Background(), time.Second)
		defer unsubCancel()
		if err := eis.client.UnsubscribeAll(unsubCtx, ServiceName); err != nil {
			eis.Logger.Error("failed to unsubscribe from new block headers", "err", err)
		}
	}()

	// Keeps draining after the loop returns: the subscription is unbuffered, so
	// an unread event would block the event bus until the unsubscribe lands.
	go func() {
		for {
			msg, ok := <-blockHeadersChan
			if !ok {
				eis.Logger.Error("new block header subscription closed; the EVM indexer no longer sees new blocks")
				return
			}
			eventDataHeader, ok := msg.Data.(types.EventDataNewBlockHeader)
			if !ok {
				continue
			}
			if eventDataHeader.Header.Height > latestBlock.Load() {
				latestBlock.Store(eventDataHeader.Header.Height)
				// notify
				select {
				case newBlockSignal <- struct{}{}:
				default:
				}
			}
		}
	}()

	lastBlock, err := eis.txIdxr.LastIndexedBlock()
	if err != nil {
		return err
	}
	if lastBlock == -1 {
		lastBlock = latestBlock.Load()
	}

	// blockErr indicates an error fetching an expected block or its results
	var blockErr error

	for ctx.Err() == nil {
		if latestBlock.Load() <= lastBlock || blockErr != nil {
			// two cases to enter this block:
			// 1. nothing to index (indexer is caught up). wait for signal of new block.
			// 2. previous attempt to index errored (failed to fetch the Block or BlockResults).
			//    in this case, wait before retrying the data fetching, rather than infinite looping
			//    a failing fetch. this can occur due to drive latency between the block existing and its
			//    block_results getting saved.
			select {
			case <-newBlockSignal:
			case <-time.After(NewBlockWaitTimeout):
			case <-ctx.Done():
			}
			// Clear the latched fetch error so the loop actually re-attempts
			// the fetch after backing off. Without this (upstream cosmos/evm
			// as of v0.6.0), the first transient Block/BlockResults failure
			// gates the loop forever and indexing stalls until restart.
			blockErr = nil
			continue
		}
		for i := lastBlock + 1; i <= latestBlock.Load() && ctx.Err() == nil; i++ {
			var (
				block       *coretypes.ResultBlock
				blockResult *coretypes.ResultBlockResults
			)

			block, blockErr = eis.client.Block(ctx, &i)
			if blockErr != nil {
				eis.Logger.Error("failed to fetch block", "height", i, "err", blockErr)
				break
			}
			blockResult, blockErr = eis.client.BlockResults(ctx, &i)
			if blockErr != nil {
				eis.Logger.Error("failed to fetch block result", "height", i, "err", blockErr)
				break
			}
			if err := eis.txIdxr.IndexBlock(block.Block, blockResult.TxsResults); err != nil {
				eis.Logger.Error("failed to index block", "height", i, "err", err)
			}
			lastBlock = blockResult.Height
		}
	}
	return nil
}

// Stop ends the indexing loop. It takes effect even when the service has not
// started yet, so a Start that runs after it returns at once.
func (eis *EVMIndexerService) Stop() error {
	eis.stopOnce.Do(func() { close(eis.stop) })
	return eis.BaseService.Stop()
}

// OnStop implements service.Service: it waits for OnStart to return.
func (eis *EVMIndexerService) OnStop() {
	select {
	case <-eis.done:
	case <-time.After(stopTimeout):
		eis.Logger.Error("timed out waiting for the EVM indexer to stop")
	}
}
