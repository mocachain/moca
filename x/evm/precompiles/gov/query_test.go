package gov_test

import (
	"math/big"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	govkeeper "github.com/cosmos/cosmos-sdk/x/gov/keeper"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/stretchr/testify/require"

	"github.com/evmos/evmos/v12/app"
	"github.com/evmos/evmos/v12/x/evm/precompiles/gov"
	"github.com/evmos/evmos/v12/x/evm/statedb"
)

// TestTallyResultKeepsVotes checks that querying the tally of a proposal in its voting period does not delete
// the votes that were cast, also when the call is made from a signed transaction.
func TestTallyResultKeepsVotes(t *testing.T) {
	for _, readonly := range []bool{false, true} {
		a := app.EthSetup(false, nil)
		ctx := a.NewContext(false)

		caller := common.HexToAddress("0x1111111111111111111111111111111111111111")
		voter := sdk.AccAddress(common.HexToAddress("0x2222222222222222222222222222222222222222").Bytes())

		govAddr := authtypes.NewModuleAddress(govtypes.ModuleName)
		msgs := []sdk.Msg{banktypes.NewMsgSend(govAddr, voter, sdk.NewCoins(sdk.NewInt64Coin("amoca", 1)))}
		require.NoError(t, a.GovKeeper.Params.Set(ctx, govv1.DefaultParams()))
		require.NoError(t, a.GovKeeper.ProposalID.Set(ctx, 1))
		proposal, err := a.GovKeeper.SubmitProposal(ctx, msgs, "", "title", "summary", voter, false)
		require.NoError(t, err)
		require.NoError(t, a.GovKeeper.ActivateVotingPeriod(ctx, proposal))
		require.NoError(t, a.GovKeeper.AddVote(ctx, proposal.Id, voter, govv1.NewNonSplitVoteOption(govv1.OptionYes), ""))

		queryServer := govkeeper.NewQueryServer(&a.GovKeeper)
		votes, err := queryServer.Votes(ctx, &govv1.QueryVotesRequest{ProposalId: proposal.Id})
		require.NoError(t, err)
		require.Len(t, votes.Votes, 1)

		evm := &vm.EVM{
			Context:   vm.BlockContext{BlockNumber: big.NewInt(1)},
			TxContext: vm.TxContext{Origin: caller},
			StateDB:   statedb.New(ctx, a.EvmKeeper, statedb.NewEmptyTxConfig(common.Hash{})),
		}
		method := gov.MustMethod(gov.TallyResultMethodName)
		packed, err := method.Inputs.Pack(proposal.Id)
		require.NoError(t, err)
		contract := vm.NewContract(vm.AccountRef(caller), vm.AccountRef(gov.GetAddress()), big.NewInt(0), 10_000_000)
		contract.Input = append(append([]byte{}, method.ID...), packed...)

		precompile := gov.NewPrecompiledContract(ctx, a.GovKeeper, a.AccountKeeper)
		ret, err := precompile.Run(evm, contract, readonly)
		require.NoError(t, err)
		_, err = method.Outputs.Unpack(ret)
		require.NoError(t, err, "the call must return a tally, not a revert")

		votes, err = queryServer.Votes(ctx, &govv1.QueryVotesRequest{ProposalId: proposal.Id})
		require.NoError(t, err)
		require.Len(t, votes.Votes, 1, "readonly=%v", readonly)
	}
}
