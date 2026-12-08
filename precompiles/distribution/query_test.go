package distribution_test

import (
	"testing"
	"time"

	"cosmossdk.io/math"
	"github.com/stretchr/testify/require"

	"github.com/cometbft/cometbft/crypto/tmhash"
	"github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	sdk "github.com/cosmos/cosmos-sdk/types"
	distrkeeper "github.com/cosmos/cosmos-sdk/x/distribution/keeper"
	distrtypes "github.com/cosmos/cosmos-sdk/x/distribution/types"
	teststaking "github.com/cosmos/cosmos-sdk/x/staking/testutil"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	evmtestutil "github.com/cosmos/evm/testutil"
	"github.com/cosmos/evm/x/vm/statedb"
	"github.com/ethereum/go-ethereum/common"

	"github.com/mocachain/moca/v2/app"
	"github.com/mocachain/moca/v2/precompiles/distribution"
	"github.com/mocachain/moca/v2/testutil"
	utiltx "github.com/mocachain/moca/v2/testutil/tx"
	"github.com/mocachain/moca/v2/utils"
)

// TestRewardQueries_ReadOnly calls the reward queries in committed calls and checks each
// returns what the SDK query returns and leaves the validator's rewards period unchanged.
func TestRewardQueries_ReadOnly(t *testing.T) {
	chainID := utils.TestnetChainID + "-1"
	mocaApp := app.EthSetup(false, nil)

	valPriv := ed25519.GenPrivKey()
	header := evmtestutil.NewHeader(1, time.Date(2025, time.January, 10, 0, 0, 0, 0, time.UTC), chainID,
		sdk.ConsAddress(valPriv.PubKey().Address()), tmhash.Sum([]byte("app")), tmhash.Sum([]byte("validators")))
	ctx := mocaApp.NewContext(false).WithBlockHeader(header).WithChainID(chainID)

	stakingParams, err := mocaApp.StakingKeeper.GetParams(ctx)
	require.NoError(t, err)
	stakingParams.BondDenom = utils.BaseDenom
	stakingParams.MinCommissionRate = math.LegacyZeroDec()
	require.NoError(t, mocaApp.StakingKeeper.SetParams(ctx, stakingParams))

	valAddr, _ := utiltx.NewAccAddressAndKey()
	require.NoError(t, testutil.FundAccountWithBaseDenom(ctx, mocaApp.BankKeeper, valAddr, 1_000_000))
	helper := teststaking.NewHelper(t, ctx, mocaApp.StakingKeeper)
	helper.Commission = stakingtypes.NewCommissionRates(math.LegacyNewDecWithPrec(1, 1), math.LegacyNewDecWithPrec(2, 1), math.LegacyNewDecWithPrec(1, 2))
	helper.Denom = utils.BaseDenom
	helper.CreateValidator(valAddr, valPriv.PubKey(), math.NewInt(500_000), true)
	_, err = mocaApp.StakingKeeper.EndBlocker(ctx)
	require.NoError(t, err)

	// rewards for the queries to return: 10% commission, the rest to the self-delegation
	val, err := mocaApp.StakingKeeper.Validator(ctx, valAddr)
	require.NoError(t, err)
	require.NoError(t, mocaApp.DistrKeeper.AllocateTokensToValidator(ctx, val, sdk.NewDecCoins(sdk.NewInt64DecCoin(utils.BaseDenom, 1_000))))

	evmParams := mocaApp.EvmKeeper.GetParams(ctx)
	evmParams.EvmDenom = utils.BaseDenom
	evmParams.ActiveStaticPrecompiles = app.MocaActiveStaticPrecompiles()
	require.NoError(t, mocaApp.EvmKeeper.SetParams(ctx, evmParams))

	caller := common.HexToAddress("0x1111111111111111111111111111111111111111")
	require.NoError(t, testutil.FundAccountWithBaseDenom(ctx, mocaApp.BankKeeper, sdk.AccAddress(caller.Bytes()), 1_000_000_000_000))

	distABI, err := distribution.IDistributionMetaData.GetAbi()
	require.NoError(t, err)
	precompileAddr := distribution.GetAddress()
	validator := common.BytesToAddress(valAddr.Bytes())
	querier := distrkeeper.NewQuerier(mocaApp.DistrKeeper)

	decCoins := func(coins sdk.DecCoins) []distribution.DecCoin {
		out := make([]distribution.DecCoin, 0, len(coins))
		for _, c := range coins {
			out = append(out, distribution.DecCoin{Denom: c.Denom, Amount: c.Amount.BigInt(), Precision: math.LegacyPrecision})
		}
		return out
	}

	testCases := []struct {
		method string
		args   []interface{}
		// want runs the SDK query and returns the values the precompile should pack
		want func(t *testing.T, queryCtx sdk.Context) []interface{}
	}{
		{
			distribution.ValidatorDistributionInfoMethod,
			[]interface{}{validator},
			func(t *testing.T, queryCtx sdk.Context) []interface{} {
				res, err := querier.ValidatorDistributionInfo(queryCtx, &distrtypes.QueryValidatorDistributionInfoRequest{ValidatorAddress: validator.String()})
				require.NoError(t, err)
				require.False(t, res.SelfBondRewards.IsZero())
				require.False(t, res.Commission.IsZero())
				return []interface{}{validator, decCoins(res.SelfBondRewards), decCoins(res.Commission)}
			},
		},
		{
			distribution.DelegationRewardsMethod,
			[]interface{}{validator, validator},
			func(t *testing.T, queryCtx sdk.Context) []interface{} {
				res, err := querier.DelegationRewards(queryCtx, &distrtypes.QueryDelegationRewardsRequest{DelegatorAddress: validator.String(), ValidatorAddress: validator.String()})
				require.NoError(t, err)
				require.False(t, res.Rewards.IsZero())
				return []interface{}{decCoins(res.Rewards)}
			},
		},
		{
			distribution.DelegationTotalRewardsMethod,
			[]interface{}{validator},
			func(t *testing.T, queryCtx sdk.Context) []interface{} {
				res, err := querier.DelegationTotalRewards(queryCtx, &distrtypes.QueryDelegationTotalRewardsRequest{DelegatorAddress: validator.String()})
				require.NoError(t, err)
				require.Len(t, res.Rewards, 1)
				require.False(t, res.Total.IsZero())
				rewards := []distribution.DelegationDelegatorReward{{ValidatorAddress: validator, Rewards: decCoins(res.Rewards[0].Reward)}}
				return []interface{}{rewards, decCoins(res.Total)}
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.method, func(t *testing.T) {
			before, err := mocaApp.DistrKeeper.GetValidatorCurrentRewards(ctx, valAddr)
			require.NoError(t, err)

			method := distABI.Methods[tc.method]
			queryCtx, _ := ctx.CacheContext()
			want, err := method.Outputs.Pack(tc.want(t, queryCtx)...)
			require.NoError(t, err)

			packedArgs, err := method.Inputs.Pack(tc.args...)
			require.NoError(t, err)
			input := append(append([]byte{}, method.ID...), packedArgs...)
			stateDB := statedb.New(ctx, mocaApp.EvmKeeper, statedb.NewEmptyTxConfig())
			res, err := mocaApp.EvmKeeper.CallEVMWithData(ctx, stateDB, caller, &precompileAddr, input, true, false, nil)
			require.NoError(t, err)
			require.False(t, res.Failed(), "evm call reverted: %s", res.VmError)
			require.Equal(t, want, res.Ret)

			after, err := mocaApp.DistrKeeper.GetValidatorCurrentRewards(ctx, valAddr)
			require.NoError(t, err)
			require.Equal(t, before.Period, after.Period)
		})
	}
}
