package types

import (
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/accounts/abi"
)

const abiWordLength = 32

var errABIInputSize = errors.New("abi: cumulative decoded size exceeds encoded input size")

// abiWord reads the offset or length word at pos, rejecting values that point outside of input.
func abiWord(input []byte, pos int) (int, error) {
	if pos < 0 || pos+abiWordLength > len(input) {
		return 0, errors.New("abi: input too short for ABI word")
	}
	v := new(big.Int).SetBytes(input[pos : pos+abiWordLength])
	if !v.IsInt64() || v.Int64() > int64(len(input)) {
		return 0, errors.New("abi: ABI word exceeds input length")
	}
	return int(v.Int64()), nil
}

// abiTypeIsDynamic reports whether the type is encoded behind an offset word instead of inline.
func abiTypeIsDynamic(t abi.Type) bool {
	switch t.T {
	case abi.StringTy, abi.BytesTy, abi.SliceTy:
		return true
	case abi.ArrayTy:
		return abiTypeIsDynamic(*t.Elem)
	case abi.TupleTy:
		for _, elem := range t.TupleElems {
			if abiTypeIsDynamic(*elem) {
				return true
			}
		}
		return false
	default:
		return false
	}
}

// abiHeadSize returns the bytes the type occupies in the head area of its enclosing tuple, array or slice.
func abiHeadSize(t abi.Type) int {
	if abiTypeIsDynamic(t) {
		return abiWordLength
	}
	switch t.T {
	case abi.ArrayTy:
		return t.Size * abiHeadSize(*t.Elem)
	case abi.TupleTy:
		size := 0
		for _, elem := range t.TupleElems {
			size += abiHeadSize(*elem)
		}
		return size
	default:
		return abiWordLength
	}
}

// abiCharge adds n bytes to the running decode budget, which cannot exceed len(input) for a canonical encoding.
func abiCharge(input []byte, total *int, n int) error {
	if n < 0 || n > len(input)-*total {
		return errABIInputSize
	}
	*total += n
	return nil
}

// abiElemsCheckSize charges the head of a tuple (or of the top-level arguments) starting at start, then
// descends into its dynamic fields.
func abiElemsCheckSize(elems []abi.Type, start int, input []byte, total *int) error {
	headSize := 0
	for _, elem := range elems {
		headSize += abiHeadSize(elem)
	}
	if err := abiCharge(input, total, headSize); err != nil {
		return err
	}
	fieldStart := start
	for _, elem := range elems {
		if abiTypeIsDynamic(elem) {
			offset, err := abiWord(input, fieldStart)
			if err != nil {
				return err
			}
			if err := abiValueCheckSize(elem, start+offset, input, total); err != nil {
				return err
			}
		}
		fieldStart += abiHeadSize(elem)
	}
	return nil
}

// abiArrayCheckSize charges the heads of size elements of type elem starting at start, then descends into
// every dynamic element.
func abiArrayCheckSize(elem abi.Type, size, start int, input []byte, total *int) error {
	elemSize := max(abiHeadSize(elem), abiWordLength)
	if size > (len(input)-*total)/elemSize {
		return errABIInputSize
	}
	if err := abiCharge(input, total, size*elemSize); err != nil {
		return err
	}
	if start+size*elemSize > len(input) {
		return errors.New("abi: array exceeds input length")
	}
	if !abiTypeIsDynamic(elem) {
		return nil
	}
	for i := 0; i < size; i++ {
		offset, err := abiWord(input, start+i*abiWordLength)
		if err != nil {
			return err
		}
		if err := abiValueCheckSize(elem, start+offset, input, total); err != nil {
			return err
		}
	}
	return nil
}

// abiValueCheckSize charges every length word, element head and content of the dynamic value of type t
// starting at start, once per reference.
func abiValueCheckSize(t abi.Type, start int, input []byte, total *int) error {
	switch t.T {
	case abi.StringTy, abi.BytesTy:
		length, err := abiWord(input, start)
		if err != nil {
			return err
		}
		if start+abiWordLength+length > len(input) {
			return errors.New("abi: dynamic content exceeds input length")
		}
		return abiCharge(input, total, abiWordLength+length)

	case abi.SliceTy:
		size, err := abiWord(input, start)
		if err != nil {
			return err
		}
		if err := abiCharge(input, total, abiWordLength); err != nil {
			return err
		}
		return abiArrayCheckSize(*t.Elem, size, start+abiWordLength, input, total)

	case abi.ArrayTy:
		return abiArrayCheckSize(*t.Elem, t.Size, start, input, total)

	case abi.TupleTy:
		elems := make([]abi.Type, len(t.TupleElems))
		for i, elem := range t.TupleElems {
			elems[i] = *elem
		}
		return abiElemsCheckSize(elems, start, input, total)

	default:
		return nil
	}
}

// CheckABIInputSize rejects ABI-encoded arguments whose decoded representation would be larger than the
// encoding itself, before they are unpacked.
func CheckABIInputSize(args abi.Arguments, input []byte) error {
	total := 0
	elems := make([]abi.Type, len(args))
	for i, arg := range args {
		elems[i] = arg.Type
	}
	return abiElemsCheckSize(elems, 0, input, &total)
}
