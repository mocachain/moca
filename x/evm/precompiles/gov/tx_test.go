package gov

import (
	"encoding/json"
	"strings"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	gashubtypes "github.com/cosmos/cosmos-sdk/x/gashub/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	"github.com/stretchr/testify/require"
)

func TestDecodeProposalMessagesRequiresCanonicalJSON(t *testing.T) {
	codec := newProposalMessageCodec()
	govAddr := authtypes.NewModuleAddress(govtypes.ModuleName)

	setGasParams := &gashubtypes.MsgSetMsgGasParams{
		Authority: govAddr.String(),
		UpdateSet: []*gashubtypes.MsgGasParams{{
			MsgTypeUrl: "/cosmos.bank.v1beta1.MsgSend",
			GasParams: &gashubtypes.MsgGasParams_FixedType{
				FixedType: &gashubtypes.MsgGasParams_FixedGasParams{FixedGas: 1000},
			},
		}},
	}
	canonicalGasParams, err := codec.MarshalInterfaceJSON(setGasParams)
	require.NoError(t, err)
	gasParams := string(canonicalGasParams)
	fixedMember := `"fixed_type":{"fixed_gas":"1000"}`
	require.Contains(t, gasParams, fixedMember)

	send := banktypes.NewMsgSend(govAddr, sdk.AccAddress(make([]byte, 20)), sdk.NewCoins(sdk.NewInt64Coin("amoca", 1)))
	canonicalSend, err := codec.MarshalInterfaceJSON(send)
	require.NoError(t, err)

	decode := func(msg string) error {
		_, err := decodeProposalMessages([]json.RawMessage{json.RawMessage(msg)})
		return err
	}

	require.NoError(t, decode(gasParams))
	require.NoError(t, decode(string(canonicalSend)))

	nonCanonical := map[string]string{
		"two members of one oneof":   strings.Replace(gasParams, fixedMember, fixedMember+`,"grant_type":{"fixed_gas":"1000","gas_per_item":"10"}`, 1),
		"member under its json name": strings.Replace(gasParams, `"fixed_type"`, `"fixedType"`, 1),
		"null member":                strings.Replace(gasParams, fixedMember, fixedMember+`,"grant_type":null`, 1),
		"extra whitespace":           strings.Replace(gasParams, `"@type":`, `"@type": `, 1),
		"not a message":              `{"@type":"/cosmos.not.registered.Msg"}`,
	}
	for name, msg := range nonCanonical {
		t.Run(name, func(t *testing.T) {
			first := decode(msg)
			require.ErrorIs(t, first, errInvalidProposalMessage)
			// the error must not depend on decoder internals that can vary between validators
			for i := 0; i < 32; i++ {
				require.EqualError(t, decode(msg), first.Error())
			}
		})
	}
}
