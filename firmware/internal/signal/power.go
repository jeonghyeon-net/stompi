package signal

import "math"

// Exp2 returns 2 to the power of x, to 0.0005%, cheaply enough for every
// frame: the exponent goes in the bits and a polynomial does the rest.
func Exp2(x float32) float32 {
	x = min(max(x, -126), 126)
	// the nearest whole power, so that the polynomial only has to span ±0.5
	whole := int32(x + 0.5)
	if float32(whole) > x+0.5 {
		whole--
	}
	part := x - float32(whole)
	power := 1 + part*(0.6931472+part*(0.2402265+part*(0.05550411+part*(0.009618129+part*0.001333355))))
	return math.Float32frombits(uint32(whole+127)<<23) * power
}

// Log2 returns the logarithm to base 2 of x, to 0.00001, or of the smallest
// normal number for anything smaller.
func Log2(x float32) float32 {
	bits := math.Float32bits(max(x, 1.2e-38))
	exponent := float32(int32(bits>>23) - 127)
	mantissa := math.Float32frombits(bits&0x7fffff | 127<<23)
	// the series of the inverse hyperbolic tangent, from ln m = 2 atanh((m-1)/(m+1)),
	// with s at most 1/3
	s := (mantissa - 1) / (mantissa + 1)
	s2 := s * s
	return exponent + 2.8853901*s*(1+s2*(1.0/3+s2*(1.0/5+s2*(1.0/7+s2*(1.0/9)))))
}
