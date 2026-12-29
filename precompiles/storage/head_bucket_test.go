package storage_test

import (
	"encoding/json"
	"math/big"
	"testing"
	"time"

	sdkmath "cosmossdk.io/math"
	"cosmossdk.io/simapp"
	abci "github.com/cometbft/cometbft/abci/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	feemarkettypes "github.com/cosmos/evm/x/feemarket/types"
	evmtypes "github.com/cosmos/evm/x/vm/types"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	ethtypes "github.com/ethereum/go-ethereum/core/types"
	"github.com/stretchr/testify/require"

	"github.com/mocachain/moca/v2/app"
	"github.com/mocachain/moca/v2/internal/sequence"
	"github.com/mocachain/moca/v2/precompiles/storage"
	"github.com/mocachain/moca/v2/testutil"
	utiltx "github.com/mocachain/moca/v2/testutil/tx"
	"github.com/mocachain/moca/v2/utils"
	storagetypes "github.com/mocachain/moca/v2/x/storage/types"
)

const (
	unlimitedBucket = "head-bucket-unlimited"
	limitedBucket   = "head-bucket-limited"
	missingBucket   = "head-bucket-missing"
	bucketRateLimit = 1_000
)

// headBucketEnv is a chain with one bucket that has no flow rate limit and one that has.
type headBucketEnv struct {
	t        *testing.T
	app      *app.Moca
	proposer sdk.ConsAddress
	owner    common.Address
	sign     func(input []byte, nonce uint64) []byte
}

func newHeadBucketEnv(t *testing.T) *headBucketEnv {
	t.Helper()
	mocaApp := app.EthSetup(false, func(a *app.Moca, genesis simapp.GenesisState) simapp.GenesisState {
		feemarket := feemarkettypes.DefaultGenesisState()
		feemarket.Params.NoBaseFee = true
		genesis[feemarkettypes.ModuleName] = a.AppCodec().MustMarshalJSON(feemarket)
		return genesis
	})
	ctx := mocaApp.NewContext(false)

	params := mocaApp.EvmKeeper.GetParams(ctx)
	params.EvmDenom = utils.BaseDenom
	params.ActiveStaticPrecompiles = app.MocaActiveStaticPrecompiles()
	require.NoError(t, mocaApp.EvmKeeper.SetParams(ctx, params))

	validators, err := mocaApp.StakingKeeper.GetAllValidators(ctx)
	require.NoError(t, err)
	proposer, err := validators[0].GetConsAddr()
	require.NoError(t, err)

	owner, key := utiltx.NewAddrKey()
	ownerAcc := sdk.AccAddress(owner.Bytes())
	require.NoError(t, testutil.FundAccountWithBaseDenom(ctx, mocaApp.BankKeeper, ownerAcc, 1_000_000_000_000))

	store := ctx.KVStore(mocaApp.GetKey(storagetypes.StoreKey))
	for i, name := range []string{unlimitedBucket, limitedBucket} {
		id := sdkmath.NewUint(uint64(i + 1))
		mocaApp.StorageKeeper.SetBucketInfo(ctx, &storagetypes.BucketInfo{
			Id: id, Owner: ownerAcc.String(), BucketName: name, PaymentAddress: ownerAcc.String(),
		})
		mocaApp.StorageKeeper.SetInternalBucketInfo(ctx, id, &storagetypes.InternalBucketInfo{})
		store.Set(storagetypes.GetBucketKey(name), sequence.Sequence[sdkmath.Uint]{}.EncodeSequence(id))
	}
	store.Set(storagetypes.GetBucketFlowRateLimitKey(ownerAcc, ownerAcc, limitedBucket),
		mocaApp.AppCodec().MustMarshal(&storagetypes.BucketFlowRateLimit{FlowRateLimit: sdkmath.NewInt(bucketRateLimit)}))

	ecdsaKey, err := key.ToECDSA()
	require.NoError(t, err)
	signer := ethtypes.LatestSignerForChainID(evmtypes.GetEthChainConfig().ChainID)
	sign := func(input []byte, nonce uint64) []byte {
		to := storage.GetAddress()
		ethTx, err := ethtypes.SignNewTx(ecdsaKey, signer, &ethtypes.LegacyTx{
			Nonce: nonce, To: &to, Gas: 200_000, GasPrice: big.NewInt(0), Data: input,
		})
		require.NoError(t, err)
		msg := &evmtypes.MsgEthereumTx{}
		require.NoError(t, msg.FromSignedEthereumTx(ethTx, signer))
		tx, err := msg.BuildTx(mocaApp.GetTxConfig().NewTxBuilder(), utils.BaseDenom)
		require.NoError(t, err)
		bz, err := mocaApp.GetTxConfig().TxEncoder()(tx)
		require.NoError(t, err)
		return bz
	}

	return &headBucketEnv{t: t, app: mocaApp, proposer: proposer, owner: owner, sign: sign}
}

// runBlock executes and commits a block with the given transactions.
func (e *headBucketEnv) runBlock(txs ...[]byte) []*evmtypes.MsgEthereumTxResponse {
	e.t.Helper()
	res, err := e.app.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height:          e.app.LastBlockHeight() + 1,
		Time:            time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC),
		ProposerAddress: e.proposer,
		Txs:             txs,
	})
	require.NoError(e.t, err)
	require.Len(e.t, res.TxResults, len(txs))

	out := make([]*evmtypes.MsgEthereumTxResponse, len(txs))
	for i, txRes := range res.TxResults {
		require.Zero(e.t, txRes.Code, txRes.Log)
		out[i], err = evmtypes.DecodeTxResponse(txRes.Data)
		require.NoError(e.t, err)
	}
	_, err = e.app.Commit()
	require.NoError(e.t, err)
	return out
}

// ethCall runs input as eth_call does: on the context the node builds for queries.
func (e *headBucketEnv) ethCall(input []byte) *evmtypes.MsgEthereumTxResponse {
	e.t.Helper()
	ctx, err := e.app.CreateQueryContext(0, false)
	require.NoError(e.t, err)
	to := storage.GetAddress()
	args, err := json.Marshal(evmtypes.TransactionArgs{From: &e.owner, To: &to, Input: (*hexutil.Bytes)(&input)})
	require.NoError(e.t, err)
	res, err := e.app.EvmKeeper.EthCall(ctx, &evmtypes.EthCallRequest{Args: args, GasCap: 25_000_000, ProposerAddress: e.proposer})
	require.NoError(e.t, err)
	return res
}

func headBucketInput(t *testing.T, bucketName string) []byte {
	t.Helper()
	method := storage.GetAbiMethod(storage.HeadBucketMethodName)
	packed, err := method.Inputs.Pack(bucketName)
	require.NoError(t, err)
	return append(append([]byte{}, method.ID...), packed...)
}

func requireHeadBucket(t *testing.T, res *evmtypes.MsgEthereumTxResponse, bucketName string, owner common.Address, limit *big.Int) {
	t.Helper()
	require.False(t, res.Failed(), res.VmError)
	method := storage.GetAbiMethod(storage.HeadBucketMethodName)
	values, err := method.Outputs.Unpack(res.Ret)
	require.NoError(t, err)
	require.Len(t, values, 2)

	info := abi.ConvertType(values[0], new(storage.BucketInfo)).(*storage.BucketInfo)
	require.Equal(t, bucketName, info.BucketName)
	require.Equal(t, owner, info.Owner)
	extra := abi.ConvertType(values[1], new(storage.BucketExtraInfo)).(*storage.BucketExtraInfo)
	require.Equal(t, limit.String(), extra.FlowRateLimit.String())
	require.False(t, extra.IsRateLimited)
	require.Zero(t, extra.CurrentFlowRate.Sign())
}

func revertReason(t *testing.T, res *evmtypes.MsgEthereumTxResponse) string {
	t.Helper()
	require.True(t, res.Failed())
	reason, err := abi.UnpackRevert(res.Ret)
	require.NoError(t, err)
	return reason
}

// headBucket answers a query for a bucket without a flow rate limit, with the largest
// uint256 as its limit. In a block it still fails for such a bucket, as in v2.0.0: that
// result is part of consensus, so nodes with and without the query fix must agree on it.
//
// Both run on one chain, because the EVM keeps its coin info in a global that only one
// app per process can set.
func TestHeadBucket(t *testing.T) {
	env := newHeadBucketEnv(t)
	inBlock := env.runBlock(
		env.sign(headBucketInput(t, unlimitedBucket), 0),
		env.sign(headBucketInput(t, limitedBucket), 1),
		env.sign(headBucketInput(t, missingBucket), 2),
	)

	t.Run("block/no limit", func(t *testing.T) {
		require.Equal(t, "abi: negatively-signed value cannot be packed into uint parameter", revertReason(t, inBlock[0]))
	})
	t.Run("block/limit", func(t *testing.T) {
		requireHeadBucket(t, inBlock[1], limitedBucket, env.owner, big.NewInt(bucketRateLimit))
	})
	t.Run("block/missing", func(t *testing.T) {
		require.Contains(t, revertReason(t, inBlock[2]), "No such bucket")
	})
	t.Run("query/no limit", func(t *testing.T) {
		requireHeadBucket(t, env.ethCall(headBucketInput(t, unlimitedBucket)), unlimitedBucket, env.owner, abi.MaxUint256)
	})
	t.Run("query/limit", func(t *testing.T) {
		requireHeadBucket(t, env.ethCall(headBucketInput(t, limitedBucket)), limitedBucket, env.owner, big.NewInt(bucketRateLimit))
	})
	t.Run("query/missing", func(t *testing.T) {
		require.Contains(t, revertReason(t, env.ethCall(headBucketInput(t, missingBucket))), "No such bucket")
	})
}
