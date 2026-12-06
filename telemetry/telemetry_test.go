package telemetry

import "testing"

func TestWelfordMADEntropyAliasAndIdentity(t *testing.T) {
	w := NewWelfordCUSUM(10.0, 2.0, 5.0, 0.3)
	obs := w.Observe(10.2)
	if obs.Count != 1 || obs.IsAlarm {
		t.Fatalf("unexpected normal welford observation")
	}
	obs = w.Observe(30.0)
	if !obs.IsAlarm {
		t.Fatalf("expected cusum alarm on spike")
	}
	w.ResetCUSUM()

	// MADDetector deve isolar outlier extremo sem contaminar a mediana
	mad := NewMADDetector(7, 3.5)
	baseline := []float64{20, 21, 19, 20, 22, 20}
	for _, v := range baseline {
		if r := mad.Observe(v); r.IsOutlier {
			t.Fatalf("unexpected outlier on baseline %f", v)
		}
	}
	spike := mad.Observe(500.0)
	if !spike.IsOutlier || spike.Median < 19 || spike.Median > 22 {
		t.Fatalf("expected MAD to flag spike 500 while preserving median ~20, got %+v", spike)
	}
	mad.Reset()

	ent, total := ShannonEntropy(map[rune]int{'a': 4, 'b': 4, 'c': 4, 'd': 4})
	if total != 16 || ent < 1.99 || ent > 2.01 {
		t.Fatalf("expected 2.0 bits entropy, got %f", ent)
	}

	if ok, _, _ := VerifyKinematics(0, 0, 0, 1000, 5, 0, 0, 2000, 10, 2); !ok {
		t.Fatalf("expected valid kinematics")
	}
	if ok, reason, _ := VerifyKinematics(0, 0, 0, 1000, 500, 0, 0, 2000, 10, 2); ok || reason == "" {
		t.Fatalf("expected speed exceeded")
	}

	ig := NewIdentityGraph()
	ig.BanCluster("tok-bad", "fraud")
	_, banned, reason := ig.LinkIdentityCluster([]string{"tok-a", "tok-bad"})
	if !banned || reason != "fraud" {
		t.Fatalf("expected transitive ban propagation")
	}

	sampler := NewAliasTable([]AliasEntry[string]{
		{Item: "core", Weight: 80, Unique: true},
		{Item: "ui", Weight: 20, Unique: true},
	})
	batch := sampler.SampleBatch(2, func() float64 { return 0.1 }, func(n int) int { return 0 })
	if len(batch) == 0 {
		t.Fatalf("expected non-empty sample")
	}

	h := Joaat("MATZ")
	if h != Joaat("matz") || NormalizeSignedJoaat(h) == 0 {
		t.Fatalf("unexpected joaat hash")
	}
}
