package algorithms

import "github.com/marcelomatz/matz-core/telemetry"

type WelfordCUSUMObservation = telemetry.WelfordCUSUMObservation
type WelfordCUSUM = telemetry.WelfordCUSUM
type MADObservation = telemetry.MADObservation
type MADDetector = telemetry.MADDetector
type IdentityGraph = telemetry.IdentityGraph

func NewWelfordCUSUM(targetMean, slackK, thresholdH, ewmaAlpha float64) *WelfordCUSUM {
	return telemetry.NewWelfordCUSUM(targetMean, slackK, thresholdH, ewmaAlpha)
}

func NewMADDetector(windowSize int, thresholdZ float64) *MADDetector {
	return telemetry.NewMADDetector(windowSize, thresholdZ)
}

func ShannonEntropy[K comparable](counts map[K]int) (entropyBits float64, totalSamples int) {
	return telemetry.ShannonEntropy(counts)
}

func VerifyKinematics(x1, y1, z1 float64, t1Ms int64, x2, y2, z2 float64, t2Ms int64, maxAllowedSpeedMps, jitterAllowanceMeters float64) (valid bool, reason string, measuredSpeedMps float64) {
	return telemetry.VerifyKinematics(x1, y1, z1, t1Ms, x2, y2, z2, t2Ms, maxAllowedSpeedMps, jitterAllowanceMeters)
}

func NewIdentityGraph() *IdentityGraph {
	return telemetry.NewIdentityGraph()
}
