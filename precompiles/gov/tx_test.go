package gov_test

import (
	"bytes"
	"math/big"
	"testing"
	"time"

	"cosmossdk.io/collections"
	"cosmossdk.io/math"
	"github.com/stretchr/testify/suite"

	"github.com/cometbft/cometbft/crypto/tmhash"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	evmtestutil "github.com/cosmos/evm/testutil"
	"github.com/cosmos/evm/x/vm/statedb"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/mocachain/moca/v2/app"
	"github.com/mocachain/moca/v2/precompiles/gov"
	"github.com/mocachain/moca/v2/testutil"
	utiltx "github.com/mocachain/moca/v2/testutil/tx"
	"github.com/mocachain/moca/v2/utils"
)

type PrecompileTestSuite struct {
	suite.Suite
	ctx     sdk.Context
	app     *app.Moca
	address common.Address
	abi     *abi.ABI
}

func TestPrecompileTestSuite(t *testing.T) {
	suite.Run(t, new(PrecompileTestSuite))
}

func (s *PrecompileTestSuite) SetupTest() {
	checkTx := false
	chainID := utils.TestnetChainID + "-1"

	s.app = app.EthSetup(checkTx, nil)
	s.ctx = s.app.NewContext(checkTx)
	s.address = common.HexToAddress("0x1111111111111111111111111111111111111111")

	var err error
	s.abi, err = gov.IGovMetaData.GetAbi()
	s.Require().NoError(err)

	valConsAddr, privkey := utiltx.NewAddrKey()
	pkAny, err := codectypes.NewAnyWithValue(privkey.PubKey())
	s.Require().NoError(err)
	validator := stakingtypes.Validator{
		OperatorAddress: sdk.AccAddress(s.address.Bytes()).String(),
		ConsensusPubkey: pkAny,
	}
	s.Require().NoError(s.app.StakingKeeper.SetValidator(s.ctx, validator))
	s.Require().NoError(s.app.StakingKeeper.SetValidatorByConsAddr(s.ctx, validator))

	safeTime := time.Date(2025, time.January, 10, 0, 0, 0, 0, time.UTC)
	header := evmtestutil.NewHeader(1, safeTime, chainID, sdk.ConsAddress(valConsAddr.Bytes()), tmhash.Sum([]byte("app")), tmhash.Sum([]byte("validators")))
	s.ctx = s.ctx.WithBlockHeader(header).WithChainID(chainID)

	s.Require().NoError(testutil.FundAccountWithBaseDenom(s.ctx, s.app.BankKeeper, sdk.AccAddress(s.address.Bytes()), 1_000_000_000_000))

	evmParams := s.app.EvmKeeper.GetParams(s.ctx)
	evmParams.EvmDenom = utils.BaseDenom
	evmParams.ActiveStaticPrecompiles = app.MocaActiveStaticPrecompiles()
	s.Require().NoError(s.app.EvmKeeper.SetParams(s.ctx, evmParams))

	// the default gov genesis denominates deposits in "stake"; moca deposits in the base denom
	govParams, err := s.app.GovKeeper.Params.Get(s.ctx)
	s.Require().NoError(err)
	govParams.MinDeposit = sdk.NewCoins(sdk.NewInt64Coin(utils.BaseDenom, 10_000_000))
	govParams.ExpeditedMinDeposit = sdk.NewCoins(sdk.NewInt64Coin(utils.BaseDenom, 50_000_000))
	s.Require().NoError(s.app.GovKeeper.Params.Set(s.ctx, govParams))
}

// TestSubmitProposal_CreatesProposal drives submitProposal (v1) end-to-end through the
// EVM keeper and checks the stored proposal: proposer, deposit, title and summary.
func (s *PrecompileTestSuite) TestSubmitProposal_CreatesProposal() {
	deposit := big.NewInt(10_000_000)
	method := s.abi.Methods[gov.SubmitProposalMethod]
	packedArgs, err := method.Inputs.Pack("[]", []gov.Coin{{Denom: utils.BaseDenom, Amount: deposit}}, "metadata", "title", "summary", false)
	s.Require().NoError(err)
	input := append(append([]byte{}, method.ID...), packedArgs...)

	precompileAddr := gov.GetAddress()
	stateDB := statedb.New(s.ctx, s.app.EvmKeeper, statedb.NewEmptyTxConfig())
	res, err := s.app.EvmKeeper.CallEVMWithData(s.ctx, stateDB, s.address, &precompileAddr, input, true, false, nil)
	s.Require().NoError(err)
	s.Require().False(res.Failed(), "evm call reverted: %s", res.VmError)

	out, err := method.Outputs.Unpack(res.Ret)
	s.Require().NoError(err)
	s.Require().Len(out, 1)
	proposalID, ok := out[0].(uint64)
	s.Require().True(ok)

	proposal, err := s.app.GovKeeper.Proposals.Get(s.ctx, proposalID)
	s.Require().NoError(err)
	s.Require().Equal(sdk.AccAddress(s.address.Bytes()).String(), proposal.Proposer)
	s.Require().Equal(sdk.NewCoins(sdk.NewCoin(utils.BaseDenom, math.NewIntFromBigInt(deposit))), sdk.Coins(proposal.TotalDeposit))
	s.Require().Equal("title", proposal.Title)
	s.Require().Equal("summary", proposal.Summary)
	s.Require().Empty(proposal.Messages)
}

// TestSubmitProposal_MessagesMustBeCanonical submits a message in the codec's own JSON
// form, then inputs that are not in that form: the first is accepted and the others
// revert with a fixed reason.
func (s *PrecompileTestSuite) TestSubmitProposal_MessagesMustBeCanonical() {
	msg := &banktypes.MsgSend{
		FromAddress: authtypes.NewModuleAddress(govtypes.ModuleName).String(),
		ToAddress:   sdk.AccAddress(s.address.Bytes()).String(),
		Amount:      sdk.NewCoins(sdk.NewInt64Coin(utils.BaseDenom, 1)),
	}
	canonical, err := s.app.AppCodec().MarshalInterfaceJSON(msg)
	s.Require().NoError(err)
	reformatted := bytes.Replace(canonical, []byte(`{"@type":`), []byte(`{ "@type":`), 1)
	s.Require().NotEqual(canonical, reformatted)
	noAmount, err := s.app.AppCodec().MarshalInterfaceJSON(&banktypes.MsgSend{FromAddress: msg.FromAddress, ToAddress: msg.ToAddress})
	s.Require().NoError(err)
	omittedDefault := bytes.Replace(noAmount, []byte(`,"amount":[]`), nil, 1)
	s.Require().NotEqual(noAmount, omittedDefault)

	method := s.abi.Methods[gov.SubmitProposalMethod]
	precompileAddr := gov.GetAddress()
	submit := func(messages string) ([]byte, error) {
		packedArgs, err := method.Inputs.Pack(messages, []gov.Coin{{Denom: utils.BaseDenom, Amount: big.NewInt(10_000_000)}}, "metadata", "title", "summary", false)
		s.Require().NoError(err)
		input := append(append([]byte{}, method.ID...), packedArgs...)
		stateDB := statedb.New(s.ctx, s.app.EvmKeeper, statedb.NewEmptyTxConfig())
		res, err := s.app.EvmKeeper.CallEVMWithData(s.ctx, stateDB, s.address, &precompileAddr, input, true, false, nil)
		s.Require().NotNil(res)
		return res.Ret, err
	}

	ret, err := submit("[" + string(canonical) + "]")
	s.Require().NoError(err)
	out, err := method.Outputs.Unpack(ret)
	s.Require().NoError(err)
	proposal, err := s.app.GovKeeper.Proposals.Get(s.ctx, out[0].(uint64))
	s.Require().NoError(err)
	s.Require().Len(proposal.Messages, 1)

	const messageReason = "message 0: invalid proposal message"
	for name, tc := range map[string]struct{ messages, reason string }{
		"reformatted":     {"[" + string(reformatted) + "]", messageReason},
		"malformed":       {`[{"@type":"/cosmos.bank.v1beta1.MsgSend","from_address":1}]`, messageReason},
		"omitted default": {"[" + string(omittedDefault) + "]", messageReason},
		"not an array":    {string(canonical), "invalid proposal messages"},
		"broken array":    {`[1,2 j]`, "invalid proposal messages"},
	} {
		s.Run(name, func() {
			s.SetupTest()
			ret, err := submit(tc.messages)
			s.Require().Error(err)
			reason, uErr := abi.UnpackRevert(ret)
			s.Require().NoError(uErr)
			s.Require().Equal(tc.reason, reason)
		})
	}
}

// TestLegacySubmitProposal_Removed pins the removal of the v1beta1 path: the ABI has
// neither the method nor its event, and a call to the old selector reverts as an
// unknown method instead of reaching a handler.
func (s *PrecompileTestSuite) TestLegacySubmitProposal_Removed() {
	_, hasMethod := s.abi.Methods["legacySubmitProposal"]
	s.Require().False(hasMethod)
	_, hasEvent := s.abi.Events["LegacySubmitProposal"]
	s.Require().False(hasEvent)

	selector := crypto.Keccak256([]byte("legacySubmitProposal(string,string,(string,uint256)[])"))[:4]
	precompileAddr := gov.GetAddress()
	stateDB := statedb.New(s.ctx, s.app.EvmKeeper, statedb.NewEmptyTxConfig())
	res, err := s.app.EvmKeeper.CallEVMWithData(s.ctx, stateDB, s.address, &precompileAddr, selector, true, false, nil)
	s.Require().Error(err)
	s.Require().NotNil(res)
	s.Require().True(res.Failed())
	s.Require().Contains(err.Error(), "execution reverted")
	reason, uErr := abi.UnpackRevert(res.Ret)
	s.Require().NoError(uErr)
	s.Require().Contains(reason, "no method with id")
}

// TestTallyResult_ReadOnly votes on a proposal in its voting period, calls
// tallyResult in a committed call and checks the stored vote is unchanged.
func (s *PrecompileTestSuite) TestTallyResult_ReadOnly() {
	voter := sdk.AccAddress(s.address.Bytes())
	proposal, err := s.app.GovKeeper.SubmitProposal(s.ctx, nil, "", "title", "summary", voter, false)
	s.Require().NoError(err)
	s.Require().NoError(s.app.GovKeeper.ActivateVotingPeriod(s.ctx, proposal))

	precompileAddr := gov.GetAddress()
	call := func(name string, args ...interface{}) {
		method := s.abi.Methods[name]
		packedArgs, err := method.Inputs.Pack(args...)
		s.Require().NoError(err)
		input := append(append([]byte{}, method.ID...), packedArgs...)
		stateDB := statedb.New(s.ctx, s.app.EvmKeeper, statedb.NewEmptyTxConfig())
		res, err := s.app.EvmKeeper.CallEVMWithData(s.ctx, stateDB, s.address, &precompileAddr, input, true, false, nil)
		s.Require().NoError(err, name)
		s.Require().False(res.Failed(), "%s reverted: %s", name, res.VmError)
	}

	call(gov.VoteMethod, proposal.Id, uint8(1), "")
	call(gov.TallyResultMethod, proposal.Id)

	vote, err := s.app.GovKeeper.Votes.Get(s.ctx, collections.Join(proposal.Id, voter))
	s.Require().NoError(err)
	s.Require().Equal(voter.String(), vote.Voter)
}
