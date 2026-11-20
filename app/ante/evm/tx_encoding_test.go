package evm_test

import (
	"math/big"
	"testing"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	txtypes "github.com/cosmos/cosmos-sdk/types/tx"
	authtx "github.com/cosmos/cosmos-sdk/x/auth/tx"
	"github.com/cosmos/gogoproto/proto"
	"github.com/ethereum/go-ethereum/common"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"

	"github.com/evmos/evmos/v12/app"
	"github.com/evmos/evmos/v12/app/ante/evm"
	"github.com/evmos/evmos/v12/encoding"
	evmtypes "github.com/evmos/evmos/v12/x/evm/types"
)

func TestValidateTxEncoding(t *testing.T) {
	const denom = "amoca"
	txConfig := encoding.MakeConfig().TxConfig
	to := common.HexToAddress("0x2222222222222222222222222222222222222222")

	newMsg := func(nonce uint64, gasPrice int64) *evmtypes.MsgEthereumTx {
		return evmtypes.NewTx(&evmtypes.EvmTxArgs{
			ChainID:  big.NewInt(1),
			Nonce:    nonce,
			GasLimit: 21_000,
			GasPrice: big.NewInt(gasPrice),
			To:       &to,
			Amount:   big.NewInt(1),
		})
	}
	// build wraps messages the way MsgEthereumTx.BuildTx does for one message
	build := func(msgs ...*evmtypes.MsgEthereumTx) ([]sdk.Msg, []byte) {
		builder, ok := txConfig.NewTxBuilder().(authtx.ExtensionOptionsTxBuilder)
		require.True(t, ok)
		option, err := codectypes.NewAnyWithValue(&evmtypes.ExtensionOptionsEthereumTx{})
		require.NoError(t, err)
		builder.SetExtensionOptions(option)

		fee, gas := new(big.Int), uint64(0)
		sdkMsgs := make([]sdk.Msg, len(msgs))
		for i, msg := range msgs {
			msg.From = ""
			sdkMsgs[i] = msg
			txData, err := evmtypes.UnpackTxData(msg.Data)
			require.NoError(t, err)
			fee.Add(fee, txData.Fee())
			gas += msg.GetGas()
		}
		require.NoError(t, builder.SetMsgs(sdkMsgs...))
		fees := sdk.NewCoins()
		if fee.Sign() > 0 {
			fees = sdk.NewCoins(sdk.NewCoin(denom, sdk.NewIntFromBigInt(fee)))
		}
		builder.SetFeeAmount(fees)
		builder.SetGasLimit(gas)

		bz, err := txConfig.TxEncoder()(builder.GetTx())
		require.NoError(t, err)
		return sdkMsgs, bz
	}
	// edit decodes the envelope, applies f and encodes it again
	edit := func(bz []byte, f func(*txtypes.Tx)) []byte {
		var envelope txtypes.Tx
		require.NoError(t, proto.Unmarshal(bz, &envelope))
		f(&envelope)
		out, err := proto.Marshal(&envelope)
		require.NoError(t, err)
		return out
	}

	paidMsgs, paid := build(newMsg(0, 7))
	// the envelope that MsgEthereumTx.BuildTx itself produces
	buildTxBytes := func(msg *evmtypes.MsgEthereumTx) []byte {
		built, err := msg.BuildTx(txConfig.NewTxBuilder(), denom)
		require.NoError(t, err)
		bz, err := txConfig.TxEncoder()(built)
		require.NoError(t, err)
		return bz
	}
	builtMsg, freeBuiltMsg := newMsg(3, 7), newMsg(3, 0)
	builtBz, freeBuiltBz := buildTxBytes(builtMsg), buildTxBytes(freeBuiltMsg)
	freeMsgs, free := build(newMsg(0, 0))
	twoMsgs, two := build(newMsg(0, 7), newMsg(1, 9))

	// a field the body does not define, which the tx decoder tolerates
	padding := protowire.AppendBytes(protowire.AppendTag(nil, 1024, protowire.BytesType), make([]byte, 1000))
	var raw txtypes.TxRaw
	require.NoError(t, proto.Unmarshal(paid, &raw))
	raw.BodyBytes = append(raw.BodyBytes, padding...)
	paddedBody, err := proto.Marshal(&raw)
	require.NoError(t, err)

	testCases := []struct {
		name   string
		msgs   []sdk.Msg
		bz     []byte
		expErr string
	}{
		{"canonical envelope", paidMsgs, paid, ""},
		{"envelope built by BuildTx", []sdk.Msg{builtMsg}, builtBz, ""},
		{"envelope built by BuildTx for a zero fee", []sdk.Msg{freeBuiltMsg}, freeBuiltBz, ""},
		{"canonical envelope with a zero fee", freeMsgs, free, ""},
		{"canonical envelope with two messages", twoMsgs, two, ""},
		{"padding in the tx body", paidMsgs, paddedBody, "not canonically encoded"},
		{"tip set", paidMsgs, edit(paid, func(tx *txtypes.Tx) { tx.AuthInfo.Tip = &txtypes.Tip{} }), "not canonically encoded"},
		{"memo set", paidMsgs, edit(paid, func(tx *txtypes.Tx) { tx.Body.Memo = "x" }), "not canonically encoded"},
		{"timeout height set", paidMsgs, edit(paid, func(tx *txtypes.Tx) { tx.Body.TimeoutHeight = 10 }), "not canonically encoded"},
		{"extra fee coin", paidMsgs, edit(paid, func(tx *txtypes.Tx) {
			tx.AuthInfo.Fee.Amount = tx.AuthInfo.Fee.Amount.Add(sdk.NewInt64Coin("other", 1))
		}), "not canonically encoded"},
		{"signer info set", paidMsgs, edit(paid, func(tx *txtypes.Tx) { tx.AuthInfo.SignerInfos = []*txtypes.SignerInfo{{}} }), "not canonically encoded"},
		{"signature set", paidMsgs, edit(paid, func(tx *txtypes.Tx) { tx.Signatures = [][]byte{{1}} }), "not canonically encoded"},
		{"message with a size set", paidMsgs, edit(paid, func(tx *txtypes.Tx) {
			msg := &evmtypes.MsgEthereumTx{}
			require.NoError(t, proto.Unmarshal(tx.Body.Messages[0].Value, msg))
			msg.Size_ = 1
			any, err := codectypes.NewAnyWithValue(msg)
			require.NoError(t, err)
			tx.Body.Messages[0] = any
		}), "not canonically encoded"},
		{"empty bytes", paidMsgs, nil, "not canonically encoded"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := evm.ValidateTxEncoding(tc.msgs, denom, tc.bz)
			if tc.expErr == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, tc.expErr)
		})
	}
}

func TestEthValidateBasicChecksEncodingOnAdmission(t *testing.T) {
	a := app.EthSetup(false, nil)
	ctx := a.NewContext(false)
	require.NoError(t, a.EvmKeeper.SetParams(ctx, evmtypes.DefaultParams()))
	denom := a.EvmKeeper.GetParams(ctx).EvmDenom

	txConfig := encoding.MakeConfig().TxConfig
	to := common.HexToAddress("0x2222222222222222222222222222222222222222")
	msg := evmtypes.NewTx(&evmtypes.EvmTxArgs{ChainID: big.NewInt(1), GasLimit: 21_000, GasPrice: big.NewInt(7), To: &to, Amount: big.NewInt(1)})
	built, err := msg.BuildTx(txConfig.NewTxBuilder(), denom)
	require.NoError(t, err)
	canonical, err := txConfig.TxEncoder()(built)
	require.NoError(t, err)

	var raw txtypes.TxRaw
	require.NoError(t, proto.Unmarshal(canonical, &raw))
	raw.BodyBytes = append(raw.BodyBytes, protowire.AppendBytes(protowire.AppendTag(nil, 1024, protowire.BytesType), make([]byte, 1000))...)
	padded, err := proto.Marshal(&raw)
	require.NoError(t, err)

	dec := evm.NewEthValidateBasicDecorator(a.EvmKeeper)
	next := func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) { return ctx, nil }

	// admission: the canonical envelope passes and the padded one is refused, also when simulating is off
	checkCtx := ctx.WithIsCheckTx(true)
	_, err = dec.AnteHandle(checkCtx.WithTxBytes(canonical), built, false, next)
	require.NoError(t, err)
	_, err = dec.AnteHandle(checkCtx.WithTxBytes(padded), built, false, next)
	require.ErrorContains(t, err, "not canonically encoded")

	// block execution is unchanged
	_, err = dec.AnteHandle(ctx.WithIsCheckTx(false).WithTxBytes(padded), built, false, next)
	require.NoError(t, err)
	// and so is a simulation
	_, err = dec.AnteHandle(checkCtx.WithTxBytes(padded), built, true, next)
	require.NoError(t, err)
}
