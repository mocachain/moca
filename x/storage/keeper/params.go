package keeper

import (
	"fmt"

	"cosmossdk.io/store/prefix"
	sdk "github.com/cosmos/cosmos-sdk/types"

	gnfderrors "github.com/mocachain/moca/v2/types/errors"
	"github.com/mocachain/moca/v2/x/storage/types"
)

func (k Keeper) MaxBucketsPerAccount(ctx sdk.Context) (res uint32) {
	params := k.GetParams(ctx)
	return params.MaxBucketsPerAccount
}

func (k Keeper) GetExpectSecondarySPNumForECObject(ctx sdk.Context, createTime int64) (res uint32) {
	versionParams, err := k.GetVersionedParamsWithTS(ctx, createTime)
	if err != nil {
		panic(fmt.Sprintf("get expect secondary sp num error, msg: %s", err))
	}
	return versionParams.RedundantParityChunkNum + versionParams.RedundantDataChunkNum
}

// checkChecksumCount checks that checksums holds one checksum for the primary storage provider
// and one for each secondary of an object created or updated at the given time.
func (k Keeper) checkChecksumCount(ctx sdk.Context, checksums [][]byte, timestamp int64) error {
	expect := int(1 + k.GetExpectSecondarySPNumForECObject(ctx, timestamp))
	if len(checksums) != expect {
		return gnfderrors.ErrInvalidChecksum.Wrapf("number of checksums, expect: %d, actual: %d", expect, len(checksums))
	}
	return nil
}

func (k Keeper) MaxPayloadSize(ctx sdk.Context) (res uint64) {
	params := k.GetParams(ctx)
	return params.MaxPayloadSize
}

func (k Keeper) DiscontinueCountingWindow(ctx sdk.Context) (res uint64) {
	params := k.GetParams(ctx)
	return params.DiscontinueCountingWindow
}

func (k Keeper) DiscontinueObjectMax(ctx sdk.Context) (res uint64) {
	params := k.GetParams(ctx)
	return params.DiscontinueObjectMax
}

func (k Keeper) DiscontinueBucketMax(ctx sdk.Context) (res uint64) {
	params := k.GetParams(ctx)
	return params.DiscontinueBucketMax
}

func (k Keeper) DiscontinueConfirmPeriod(ctx sdk.Context) (res int64) {
	params := k.GetParams(ctx)
	return params.DiscontinueConfirmPeriod
}

func (k Keeper) DiscontinueDeletionMax(ctx sdk.Context) (res uint64) {
	params := k.GetParams(ctx)
	return params.DiscontinueDeletionMax
}

func (k Keeper) MaxSegmentSize(ctx sdk.Context, timestamp int64) (res uint64, err error) {
	params, err := k.GetVersionedParamsWithTS(ctx, timestamp)
	if err != nil {
		return 0, err
	}
	return params.MaxSegmentSize, err
}

func (k Keeper) RedundantDataChunkNum(ctx sdk.Context) (res uint32) {
	p := k.GetParams(ctx)
	params := p.GetVersionedParams()
	return params.RedundantDataChunkNum
}

func (k Keeper) RedundantParityChunkNum(ctx sdk.Context) (res uint32) {
	p := k.GetParams(ctx)
	params := p.GetVersionedParams()
	return params.RedundantParityChunkNum
}

func (k Keeper) MinChargeSize(ctx sdk.Context) (res uint64) {
	p := k.GetParams(ctx)
	params := p.GetVersionedParams()
	return params.MinChargeSize
}

func (k Keeper) StalePolicyCleanupMax(ctx sdk.Context) (res uint64) {
	params := k.GetParams(ctx)
	return params.StalePolicyCleanupMax
}

// GetParams returns the current storage module parameters.
func (k Keeper) GetParams(ctx sdk.Context) (p types.Params) {
	store := ctx.KVStore(k.storeKey)
	bz := store.Get(types.ParamsKey)
	if bz == nil {
		return p
	}

	k.cdc.MustUnmarshal(bz, &p)
	return p
}

// SetParams sets the params of storage module
func (k Keeper) SetParams(ctx sdk.Context, params types.Params) error {
	if err := params.Validate(); err != nil {
		return err
	}

	store := ctx.KVStore(k.storeKey)
	bz := k.cdc.MustMarshal(&params)
	store.Set(types.ParamsKey, bz)

	// store another kv with timestamp
	err := k.SetVersionedParamsWithTS(ctx, params.VersionedParams)
	if err != nil {
		return err
	}

	return nil
}

// SetVersionedParamsWithTS set a specific params in the store from its index
func (k Keeper) SetVersionedParamsWithTS(ctx sdk.Context, verParams types.VersionedParams) error {
	store := prefix.NewStore(ctx.KVStore(k.storeKey), types.VersionedParamsKeyPrefix)
	key := types.GetParamsKeyWithTimestamp(ctx.BlockTime().Unix())

	b := k.cdc.MustMarshal(&verParams)
	store.Set(key, b)

	return nil
}

// GetVersionedParamsWithTS find the latest params before and equal than the specific timestamp
func (k Keeper) GetVersionedParamsWithTS(ctx sdk.Context, ts int64) (verParams types.VersionedParams, err error) {
	store := prefix.NewStore(ctx.KVStore(k.storeKey), types.VersionedParamsKeyPrefix)

	// params are updated in the endblock, so we do not need to make the ts to be included
	// for example, if the params is updated in 100 timestamp: the txs that are executed in 100 timestamp
	// will use the old parameter, after 100 timestamp, when we passing 100 to query, we should still get
	// the old parameter.
	startKey := types.GetParamsKeyWithTimestamp(ts)
	iterator := store.ReverseIterator(nil, startKey)
	defer iterator.Close()
	if !iterator.Valid() {
		return verParams, fmt.Errorf("no versioned params found, ts:%d", uint64(ts))
	}

	k.cdc.MustUnmarshal(iterator.Value(), &verParams)

	return verParams, nil
}

func (k Keeper) MaxLocalVirtualGroupNumPerBucket(ctx sdk.Context) (res uint32) {
	params := k.GetParams(ctx)
	return params.MaxLocalVirtualGroupNumPerBucket
}
