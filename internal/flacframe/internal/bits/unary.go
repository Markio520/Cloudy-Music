package bits

import (
	"io"
	mathbits "math/bits"
)

// ReadUnary decodes and returns an unary coded integer, whose value is
// represented by the number of leading zeros before a one.
//
// Examples of unary coded binary on the left and decoded decimal on the right:
//
//	1       => 0
//	01      => 1
//	001     => 2
//	0001    => 3
//	00001   => 4
//	000001  => 5
//	0000001 => 6
func (br *Reader) ReadUnary() (x uint64, err error) {
	if br.n > 0 {
		if br.x != 0 {
			lz := uint(mathbits.LeadingZeros8(br.x << (8 - br.n)))
			br.n -= lz + 1
			br.x &= (1 << br.n) - 1
			return uint64(lz), nil
		}
		x = uint64(br.n)
		br.n = 0
	}
	for {
		if _, err := io.ReadFull(br.r, br.buf[:1]); err != nil {
			return 0, err
		}
		b := br.buf[0]
		if b == 0 {
			x += 8
			continue
		}
		lz := uint(mathbits.LeadingZeros8(b))
		x += uint64(lz)
		br.n = 7 - lz
		br.x = b & ((1 << br.n) - 1)
		return x, nil
	}
}
