package workbench

func winner(scores []float64) (int, float64) {
	best := 0
	for i, s := range scores {
		if s > scores[best] {
			best = i
		}
	}
	runner := 0.0
	for i, s := range scores {
		if i != best {
			runner = max(runner, s)
		}
	}
	return best, (scores[best] - runner) / (scores[best] + .025)
}
