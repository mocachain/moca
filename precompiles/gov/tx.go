package gov

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/core/vm"

	cmn "github.com/cosmos/evm/precompiles/common"

	"github.com/mocachain/moca/v2/utils"
)

const (
	// SubmitProposalMethod is the ABI name for the SubmitProposal transaction.
	SubmitProposalMethod = "submitProposal"
	// VoteMethod is the ABI name for the Vote transaction.
	VoteMethod = "vote"
	// VoteWeightedMethod is the ABI name for the VoteWeighted transaction.
	VoteWeightedMethod = "voteWeighted"
	// DepositMethod is the ABI name for the Deposit transaction.
	DepositMethod = "deposit0"
	// CancelProposalMethod is the ABI name for the CancelProposal transaction.
	CancelProposalMethod = "cancelProposal"
)

// These errors have fixed text because they become the revert data.
var (
	errInvalidProposalMessages = errors.New("invalid proposal messages")
	errInvalidProposalMessage  = errors.New("invalid proposal message")
)

// SubmitProposal submits a v1 proposal from the caller. Proposal messages are
// decoded through the application codec, so any registered message type is accepted.
// Each message must be in the codec's canonical JSON form.
func (p Precompile) SubmitProposal(ctx sdk.Context, evm *vm.EVM, contract *vm.Contract, method *abi.Method, args []interface{}) ([]byte, error) {
	var input SubmitProposalArgs
	if err := method.Inputs.Copy(&input, args); err != nil {
		return nil, err
	}

	var messages []json.RawMessage
	if err := json.Unmarshal([]byte(input.Messages), &messages); err != nil {
		return nil, errInvalidProposalMessages
	}

	msgs := make([]sdk.Msg, len(messages))
	for i, message := range messages {
		var msg sdk.Msg
		if err := p.cdc.UnmarshalInterfaceJSON(message, &msg); err != nil {
			return nil, errorsmod.Wrapf(errInvalidProposalMessage, "message %d", i)
		}
		if bz, err := p.cdc.MarshalInterfaceJSON(msg); err != nil || !bytes.Equal(bz, message) {
			return nil, errorsmod.Wrapf(errInvalidProposalMessage, "message %d", i)
		}
		msgs[i] = msg
	}

	coins := make(sdk.Coins, 0, len(input.InitialDeposit))
	for _, deposit := range input.InitialDeposit {
		if deposit.Amount.Sign() < 0 {
			return nil, fmt.Errorf("deposit %s amount is negative %s", deposit.Denom, deposit.Amount.String())
		}
		coins = append(coins, sdk.Coin{Denom: deposit.Denom, Amount: math.NewIntFromBigInt(deposit.Amount)})
	}
	amount := sdk.Coins{}.Add(coins.Sort()...)

	msg, err := govv1.NewMsgSubmitProposal(msgs, amount, sdk.AccAddress(contract.Caller().Bytes()).String(), input.Metadata, input.Title, input.Summary, input.Expedited)
	if err != nil {
		return nil, fmt.Errorf("invalid message: %w", err)
	}

	res, err := p.govMsgServer.SubmitProposal(ctx, msg)
	if err != nil {
		return nil, err
	}

	if err = p.EmitSubmitProposalEvent(evm, contract.Caller(), res.ProposalId); err != nil {
		return nil, err
	}

	return method.Outputs.Pack(res.ProposalId)
}

// Vote casts the caller's vote on a proposal.
func (p Precompile) Vote(ctx sdk.Context, evm *vm.EVM, contract *vm.Contract, method *abi.Method, args []interface{}) ([]byte, error) {
	var input VoteArgs
	if err := method.Inputs.Copy(&input, args); err != nil {
		return nil, err
	}

	msg := &govv1.MsgVote{
		ProposalId: input.ProposalID,
		Voter:      sdk.AccAddress(contract.Caller().Bytes()).String(),
		Option:     govv1.VoteOption(input.Option),
		Metadata:   input.Metadata,
	}

	if _, err := p.govMsgServer.Vote(ctx, msg); err != nil {
		return nil, err
	}

	if err := p.EmitVoteEvent(evm, contract.Caller(), input.ProposalID, input.Option); err != nil {
		return nil, err
	}

	return method.Outputs.Pack(true)
}

// VoteWeighted casts the caller's weighted vote on a proposal.
func (p Precompile) VoteWeighted(ctx sdk.Context, evm *vm.EVM, contract *vm.Contract, method *abi.Method, args []interface{}) ([]byte, error) {
	var input VoteWeightedArgs
	if err := method.Inputs.Copy(&input, args); err != nil {
		return nil, err
	}

	options := make([]*govv1.WeightedVoteOption, 0, len(input.Options))
	for _, option := range input.Options {
		options = append(options, &govv1.WeightedVoteOption{
			Option: govv1.VoteOption(option.Option),
			Weight: option.Weight,
		})
	}

	msg := &govv1.MsgVoteWeighted{
		ProposalId: input.ProposalID,
		Voter:      sdk.AccAddress(contract.Caller().Bytes()).String(),
		Options:    options,
		Metadata:   input.Metadata,
	}

	if _, err := p.govMsgServer.VoteWeighted(ctx, msg); err != nil {
		return nil, err
	}

	if err := p.EmitVoteWeightedEvent(evm, contract.Caller(), input.ProposalID); err != nil {
		return nil, err
	}

	return method.Outputs.Pack(true)
}

// Deposit adds a deposit from the caller to a proposal.
func (p Precompile) Deposit(ctx sdk.Context, evm *vm.EVM, contract *vm.Contract, method *abi.Method, args []interface{}) ([]byte, error) {
	var input DepositArgs
	if err := method.Inputs.Copy(&input, args); err != nil {
		return nil, err
	}

	var amount sdk.Coins
	amount = amount.Add(sdk.Coin{Denom: utils.BaseDenom, Amount: math.NewIntFromBigInt(input.Amount)})

	msg := &govv1.MsgDeposit{
		ProposalId: input.ProposalID,
		Depositor:  sdk.AccAddress(contract.Caller().Bytes()).String(),
		Amount:     amount,
	}

	if _, err := p.govMsgServer.Deposit(ctx, msg); err != nil {
		return nil, err
	}

	if err := p.EmitDepositEvent(evm, contract.Caller(), input.ProposalID); err != nil {
		return nil, err
	}

	return method.Outputs.Pack(true)
}

// CancelProposal cancels a proposal submitted by the caller.
func (p Precompile) CancelProposal(ctx sdk.Context, evm *vm.EVM, contract *vm.Contract, method *abi.Method, args []interface{}) ([]byte, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf(cmn.ErrInvalidNumberOfArgs, 1, len(args))
	}
	proposalID, ok := args[0].(uint64)
	if !ok {
		return nil, fmt.Errorf("invalid proposal id: %v", args[0])
	}

	msg := &govv1.MsgCancelProposal{
		ProposalId: proposalID,
		Proposer:   sdk.AccAddress(contract.Caller().Bytes()).String(),
	}

	if _, err := p.govMsgServer.CancelProposal(ctx, msg); err != nil {
		return nil, err
	}

	if err := p.EmitCancelProposalEvent(evm, contract.Caller(), proposalID); err != nil {
		return nil, err
	}

	return method.Outputs.Pack(true)
}
