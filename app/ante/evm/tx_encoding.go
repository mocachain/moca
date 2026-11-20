package evm

import (
	"bytes"
	"math/big"

	errorsmod "cosmossdk.io/errors"
	sdkmath "cosmossdk.io/math"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	errortypes "github.com/cosmos/cosmos-sdk/types/errors"
	txtypes "github.com/cosmos/cosmos-sdk/types/tx"
	"github.com/cosmos/gogoproto/proto"

	evmtypes "github.com/evmos/evmos/v12/x/evm/types"
)

// ValidateTxEncoding requires txBytes to be the envelope that MsgEthereumTx.BuildTx produces for msgs: nothing
// outside of the signed messages may differ.
func ValidateTxEncoding(msgs []sdk.Msg, evmDenom string, txBytes []byte) error {
	canonical, err := canonicalEnvelope(msgs, evmDenom)
	if err != nil {
		return errorsmod.Wrap(err, "failed to encode the tx envelope")
	}

	if !bytes.Equal(txBytes, canonical) {
		return errorsmod.Wrap(errortypes.ErrInvalidRequest, "ethereum tx envelope is not canonically encoded")
	}

	return nil
}

// canonicalEnvelope encodes the Cosmos tx that carries msgs with every other field derived from them.
func canonicalEnvelope(msgs []sdk.Msg, evmDenom string) ([]byte, error) {
	anys := make([]*codectypes.Any, len(msgs))
	fee := new(big.Int)
	gas := uint64(0)
	for i, msg := range msgs {
		ethMsg, ok := msg.(*evmtypes.MsgEthereumTx)
		if !ok {
			return nil, errorsmod.Wrapf(errortypes.ErrUnknownRequest, "invalid message type %T", msg)
		}
		ethTx := ethMsg.AsTransaction()
		if ethTx == nil {
			return nil, errorsmod.Wrap(errortypes.ErrInvalidRequest, "failed to unpack MsgEthereumTx Data")
		}

		canonicalMsg := &evmtypes.MsgEthereumTx{}
		if err := canonicalMsg.FromEthereumTx(ethTx); err != nil {
			return nil, err
		}
		any, err := codectypes.NewAnyWithValue(canonicalMsg)
		if err != nil {
			return nil, err
		}
		anys[i] = any

		txData, err := evmtypes.UnpackTxData(canonicalMsg.Data)
		if err != nil {
			return nil, err
		}
		fee.Add(fee, txData.Fee())
		gas += canonicalMsg.GetGas()
	}

	// no coin can carry an amount wider than an sdkmath.Int, which NewIntFromBigInt panics on
	if fee.BitLen() > sdkmath.MaxBitLen {
		return nil, errorsmod.Wrapf(errortypes.ErrInvalidRequest, "fee %s exceeds the maximum coin amount", fee)
	}

	option, err := codectypes.NewAnyWithValue(&evmtypes.ExtensionOptionsEthereumTx{})
	if err != nil {
		return nil, err
	}

	// as BuildTx does, a zero fee carries no coin
	fees := sdk.NewCoins()
	if feeAmt := sdkmath.NewIntFromBigInt(fee); feeAmt.Sign() > 0 {
		fees = sdk.NewCoins(sdk.NewCoin(evmDenom, feeAmt))
	}

	envelope := &txtypes.Tx{
		Body:     &txtypes.TxBody{Messages: anys, ExtensionOptions: []*codectypes.Any{option}},
		AuthInfo: &txtypes.AuthInfo{Fee: &txtypes.Fee{Amount: fees, GasLimit: gas}},
	}
	return proto.Marshal(envelope)
}
