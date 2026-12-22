package neural_amp_modeler

// tanh puts the hyperbolic tangent of n numbers in their place, a multiple of
// 4, to the last bits, for the models that were made to play with it. It is
// the rational function of Eigen.
// https://gitlab.com/libeigen/eigen/-/blob/3.4/Eigen/src/Core/MathFunctionsImpl.h
//
//go:noescape
func tanh(x *float32, n int)
