package distribution_test

import (
	"testing"
	"time"

	"cosmossdk.io/math"
	"github.com/stretchr/testify/require"

	"github.com/cometbft/cometbft/crypto/tmhash"
	"github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	sdk "github.com/cosmos/cosmos-sdk/types"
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

// TestRewardQueries_ReadOnly calls the reward queries in committed calls and checks
// the validator's rewards period is unchanged after each.
func TestRewardQueries_ReadOnly(t *testing.T) {
	chainID := utils.TestnetChainID + "-1"
	mocaApp := app.EthSetup(false, nil)

	valPriv := ed25519.GenPrivKey()
	header := evmtestutil.NewHeader(1, time.Date(2025, time.January, 10, 0, 0, 0, 0, time.UTC), chainID,
		sdk.ConsAddress(valPriv.PubKey().Address()), tmhash.Sum([]byte("app")), tmhash.Sum([]byte("validators")))
	ctx := mocaApp.NewContext(false).WithBlockHeader(header).WithChainID(chainID)

	zeroDec := math.LegacyZeroDec()
	stakingParams, err := mocaApp.StakingKeeper.GetParams(ctx)
	require.NoError(t, err)
	stakingParams.BondDenom = utils.BaseDenom
	stakingParams.MinCommissionRate = zeroDec
	require.NoError(t, mocaApp.StakingKeeper.SetParams(ctx, stakingParams))

	valAddr, _ := utiltx.NewAccAddressAndKey()
	require.NoError(t, testutil.FundAccountWithBaseDenom(ctx, mocaApp.BankKeeper, valAddr, 1_000_000))
	helper := teststaking.NewHelper(t, ctx, mocaApp.StakingKeeper)
	helper.Commission = stakingtypes.NewCommissionRates(zeroDec, zeroDec, zeroDec)
	helper.Denom = utils.BaseDenom
	helper.CreateValidator(valAddr, valPriv.PubKey(), math.NewInt(500_000), true)
	_, err = mocaApp.StakingKeeper.EndBlocker(ctx)
	require.NoError(t, err)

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

	for name, args := range map[string][]interface{}{
		distribution.ValidatorDistributionInfoMethod: {validator},
		distribution.DelegationRewardsMethod:         {validator, validator},
		distribution.DelegationTotalRewardsMethod:    {validator},
	} {
		t.Run(name, func(t *testing.T) {
			before, err := mocaApp.DistrKeeper.GetValidatorCurrentRewards(ctx, valAddr)
			require.NoError(t, err)

			method := distABI.Methods[name]
			packedArgs, err := method.Inputs.Pack(args...)
			require.NoError(t, err)
			input := append(append([]byte{}, method.ID...), packedArgs...)
			stateDB := statedb.New(ctx, mocaApp.EvmKeeper, statedb.NewEmptyTxConfig())
			res, err := mocaApp.EvmKeeper.CallEVMWithData(ctx, stateDB, caller, &precompileAddr, input, true, false, nil)
			require.NoError(t, err)
			require.False(t, res.Failed(), "evm call reverted: %s", res.VmError)

			after, err := mocaApp.DistrKeeper.GetValidatorCurrentRewards(ctx, valAddr)
			require.NoError(t, err)
			require.Equal(t, before.Period, after.Period)
		})
	}
}
