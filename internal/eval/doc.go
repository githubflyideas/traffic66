// Package eval is traffic66's own labelled evaluation set for the
// detection rules. It holds no code of its own: the set lives in the
// tests, which build a day of the simulated network, mix in labelled
// attacks and look-alikes at several strengths, run the detector over it
// at three sampling rates, and score what it found against the labels.
//
//	go test ./internal/eval                                # check against the baseline
//	T66_EVAL_OUT=dir go test ./internal/eval               # also write scorecard.md and .json
//	T66_EVAL_UPDATE=1 go test ./internal/eval              # record a better result as the baseline
package eval
