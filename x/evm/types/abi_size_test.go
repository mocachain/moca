package types_test

import (
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	ethmath "github.com/ethereum/go-ethereum/common/math"
	"github.com/stretchr/testify/require"

	"github.com/evmos/evmos/v12/x/evm/types"
)

const abiSizeTestJSON = `[{"inputs":[{"internalType":"address","name":"depositor","type":"address"},{"components":[{"internalType":"string","name":"denom","type":"string"},{"internalType":"uint256","name":"amount","type":"uint256"}],"internalType":"struct Coin[]","name":"amount","type":"tuple[]"}],"name":"fundCommunityPool","outputs":[],"stateMutability":"nonpayable","type":"function"},` +
	`{"inputs":[{"internalType":"string","name":"sourcePort","type":"string"},{"internalType":"string","name":"sourceChannel","type":"string"},{"internalType":"string","name":"denom","type":"string"},{"internalType":"uint256","name":"amount","type":"uint256"},{"internalType":"address","name":"sender","type":"address"},{"internalType":"string","name":"receiver","type":"string"},{"components":[{"internalType":"uint64","name":"revisionNumber","type":"uint64"},{"internalType":"uint64","name":"revisionHeight","type":"uint64"}],"internalType":"struct Height","name":"timeoutHeight","type":"tuple"},{"internalType":"uint64","name":"timeoutTimestamp","type":"uint64"},{"internalType":"string","name":"memo","type":"string"}],"name":"transfer","outputs":[],"stateMutability":"nonpayable","type":"function"},` +
	`{"inputs":[{"internalType":"uint256[2]","name":"values","type":"uint256[2]"},{"components":[{"internalType":"uint256","name":"a","type":"uint256"},{"internalType":"uint256[2]","name":"b","type":"uint256[2]"}],"internalType":"struct S","name":"s","type":"tuple"},{"internalType":"string","name":"name","type":"string"},{"internalType":"bytes[]","name":"proofs","type":"bytes[]"}],"name":"fixed","outputs":[],"stateMutability":"nonpayable","type":"function"},` +
	`{"inputs":[{"internalType":"string[][]","name":"values","type":"string[][]"}],"name":"nested","outputs":[],"stateMutability":"nonpayable","type":"function"},` +
	`{"inputs":[{"internalType":"string","name":"name","type":"string"}],"name":"single","outputs":[],"stateMutability":"nonpayable","type":"function"}]`

type singleArgs struct{ Name string }

func (singleArgs) Validate() error { return nil }

type ignoredArgs struct{}

func (ignoredArgs) Validate() error { return nil }

func abiSizeTestInputs(t *testing.T) (aliasedCoins, distinctCoins, aliasedNested []byte) {
	t.Helper()
	word := func(v int64) []byte { return ethmath.U256Bytes(big.NewInt(v)) }
	depositor := common.HexToAddress("0x000000000000000000000000000000000000dEaD")

	const (
		numElements = 1000
		strLength   = 400
		paddedLen   = ((strLength + 31) / 32) * 32
		numOuter    = 200
		numInner    = 200
	)

	// every tuple head references the same tuple, whose string head references one shared tail
	aliasedCoins = append(aliasedCoins, common.LeftPadBytes(depositor.Bytes(), 32)...)
	aliasedCoins = append(aliasedCoins, word(64)...)
	aliasedCoins = append(aliasedCoins, word(numElements)...)
	for i := 0; i < numElements; i++ {
		aliasedCoins = append(aliasedCoins, word(numElements*32)...)
	}
	aliasedCoins = append(aliasedCoins, word(64)...)
	aliasedCoins = append(aliasedCoins, word(1)...)
	aliasedCoins = append(aliasedCoins, word(strLength)...)
	aliasedCoins = append(aliasedCoins, make([]byte, paddedLen)...)

	// the same shape with distinct tails
	distinctCoins = append(distinctCoins, common.LeftPadBytes(depositor.Bytes(), 32)...)
	distinctCoins = append(distinctCoins, word(64)...)
	distinctCoins = append(distinctCoins, word(numElements)...)
	headPos := len(distinctCoins)
	distinctCoins = append(distinctCoins, make([]byte, numElements*32)...)
	for i := 0; i < numElements; i++ {
		copy(distinctCoins[headPos+32*i:], word(int64(len(distinctCoins)-headPos)))
		distinctCoins = append(distinctCoins, word(64)...)
		distinctCoins = append(distinctCoins, word(1)...)
		distinctCoins = append(distinctCoins, word(strLength)...)
		distinctCoins = append(distinctCoins, make([]byte, paddedLen)...)
	}

	// outer string[] offsets all reference one inner array whose offsets all reference one empty string
	aliasedNested = append(aliasedNested, word(32)...)
	aliasedNested = append(aliasedNested, word(numOuter)...)
	for i := 0; i < numOuter; i++ {
		aliasedNested = append(aliasedNested, word(numOuter*32)...)
	}
	aliasedNested = append(aliasedNested, word(numInner)...)
	for i := 0; i < numInner; i++ {
		aliasedNested = append(aliasedNested, word(numInner*32)...)
	}
	aliasedNested = append(aliasedNested, word(0)...)

	return aliasedCoins, distinctCoins, aliasedNested
}

func TestCheckABIInputSize(t *testing.T) {
	testABI, err := abi.JSON(strings.NewReader(abiSizeTestJSON))
	require.NoError(t, err)

	pack := func(method string, args ...interface{}) []byte {
		packed, err := testABI.Methods[method].Inputs.Pack(args...)
		require.NoError(t, err)
		return packed
	}

	type coin struct {
		Denom  string
		Amount *big.Int
	}
	depositor := common.HexToAddress("0x000000000000000000000000000000000000dEaD")
	oneEther, ok := new(big.Int).SetString("1000000000000000000", 10)
	require.True(t, ok)
	aliasedCoins, distinctCoins, aliasedNested := abiSizeTestInputs(t)

	testCases := []struct {
		name   string
		method string
		input  []byte
		expErr string
	}{
		{"canonical tuple array", "fundCommunityPool", pack("fundCommunityPool", depositor, []coin{{Denom: strings.Repeat("a", 100), Amount: big.NewInt(1)}}), ""},
		{"static tuple fields larger than the input", "fundCommunityPool", pack("fundCommunityPool", depositor, []coin{{Denom: "stake", Amount: big.NewInt(1000)}, {Denom: "aatom", Amount: oneEther}}), ""},
		{"tuple array heads aliasing one tail", "fundCommunityPool", aliasedCoins, "cumulative decoded size exceeds encoded input size"},
		{"tuple array heads with distinct tails", "fundCommunityPool", distinctCoins, ""},
		{
			"static tuple before dynamic arguments", "transfer",
			pack("transfer", "transfer", "channel-0", "aatom", oneEther, depositor, "cosmos1receiver",
				struct {
					RevisionNumber uint64
					RevisionHeight uint64
				}{RevisionNumber: 1, RevisionHeight: 1_000_000},
				uint64(1_700_000_000_000_000_000), "memo"),
			"",
		},
		{
			"fixed arrays before dynamic arguments", "fixed",
			pack("fixed", [2]*big.Int{oneEther, oneEther},
				struct {
					A *big.Int
					B [2]*big.Int
				}{A: oneEther, B: [2]*big.Int{oneEther, oneEther}},
				"name", [][]byte{[]byte("proof-a"), []byte("proof-b")}),
			"",
		},
		{"canonical nested string arrays", "nested", pack("nested", [][]string{{"a", ""}, {}, {"b"}}), ""},
		{"nested string arrays aliasing one inner array", "nested", aliasedNested, "cumulative decoded size exceeds encoded input size"},
		{"input shorter than the head", "single", []byte{1, 2, 3}, "cumulative decoded size exceeds encoded input size"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			method := testABI.Methods[tc.method]
			err := types.CheckABIInputSize(method.Inputs, tc.input)
			if tc.expErr != "" {
				require.ErrorContains(t, err, tc.expErr)
				return
			}
			require.NoError(t, err)
			// whatever the check accepts must still be decodable
			_, err = method.Inputs.Unpack(tc.input)
			require.NoError(t, err)
		})
	}
}

func TestParseMethodArgsInputSize(t *testing.T) {
	testABI, err := abi.JSON(strings.NewReader(abiSizeTestJSON))
	require.NoError(t, err)

	aliasedCoins, _, _ := abiSizeTestInputs(t)
	err = types.ParseMethodArgs(testABI.Methods["fundCommunityPool"], &ignoredArgs{}, aliasedCoins)
	require.ErrorContains(t, err, "cumulative decoded size exceeds encoded input size")

	packed, err := testABI.Methods["single"].Inputs.Pack("moca")
	require.NoError(t, err)
	var args singleArgs
	require.NoError(t, types.ParseMethodArgs(testABI.Methods["single"], &args, packed))
	require.Equal(t, "moca", args.Name)
}
