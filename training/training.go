// Package training embeds the training car and its missions (SPEC M8): a
// synthetic definition, ROM and log written by tools/fixturegen, and the
// missions as YAML. Nothing here describes a real ECU.
package training

import "embed"

// Files holds car/ (training.xdf, training.bin, training-log.csv) and
// missions/*.yaml.
//
//go:embed car/training.xdf car/training.bin car/training-log.csv missions/*.yaml
var Files embed.FS

// Car file names, under car/.
const (
	XDF = "car/training.xdf"
	Bin = "car/training.bin"
	Log = "car/training-log.csv"
)
