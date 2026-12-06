package text

import "testing"

func TestPieceTableUTF8AndUndoRedo(t *testing.T) {
	pt := NewPieceTable("Ola Mundo")
	pt.Insert(3, ", Grande")
	if pt.Text() != "Ola, Grande Mundo" {
		t.Fatalf("unexpected insert text: %q", pt.Text())
	}
	// Testa runes multibyte (acentuacao pt-BR/es-ES)
	pt.Insert(pt.LenRunes(), " — Coracao")
	pt.Delete(3, 8) // remove ", Grande"
	if pt.Text() != "Ola Mundo — Coracao" {
		t.Fatalf("unexpected delete text: %q", pt.Text())
	}
	if sub := pt.Slice(4, 9); sub != "Mundo" {
		t.Fatalf("unexpected slice: %q", sub)
	}
	if !pt.CanUndo() || !pt.Undo() || pt.Text() != "Ola, Grande Mundo — Coracao" {
		t.Fatalf("undo 1 failed: %q", pt.Text())
	}
	if !pt.CanRedo() || !pt.Redo() || pt.Text() != "Ola Mundo — Coracao" {
		t.Fatalf("redo failed: %q", pt.Text())
	}
}

func TestMyersDiffMinimalScript(t *testing.T) {
	oldTxt := "alpha\nbeta\ngamma\ndelta"
	newTxt := "alpha\nbeta_v2\ngamma\nepsilon\ndelta"

	edits := MyersDiffLines(oldTxt, newTxt)
	adds, dels, eqs := 0, 0, 0
	for _, e := range edits {
		switch e.Kind {
		case DiffEqual:
			eqs++
		case DiffInsert:
			adds++
		case DiffDelete:
			dels++
		}
	}
	if eqs != 3 || dels != 1 || adds != 2 {
		t.Fatalf("unexpected myers counts: eq=%d del=%d add=%d edits=%v", eqs, dels, adds, edits)
	}

	// Textos identicos devem ser 100% DiffEqual em O(N)
	same := MyersDiffLines("a\nb\nc", "a\nb\nc")
	if len(same) != 3 || same[0].Kind != DiffEqual || same[2].Kind != DiffEqual {
		t.Fatalf("unexpected identical diff: %v", same)
	}
}

func TestRadixTreeAndFuzzyMatcher(t *testing.T) {
	rt := NewRadixTree[int]()
	rt.Insert("workspace.open", 1)
	rt.Insert("workspace.close", 2)
	rt.Insert("workspace.clean", 3)
	rt.Insert("window.maximize", 4)

	if v, ok := rt.Get("workspace.close"); !ok || v != 2 {
		t.Fatalf("expected workspace.close=2")
	}
	pref := rt.PrefixSearch("workspace.cl", 10)
	if len(pref) != 2 || pref[0].Key != "workspace.clean" || pref[1].Key != "workspace.close" {
		t.Fatalf("unexpected prefix search: %v", pref)
	}
	if !rt.Delete("workspace.clean") || rt.Size() != 3 {
		t.Fatalf("delete failed")
	}
	if _, ok := rt.Get("workspace.close"); !ok {
		t.Fatalf("sibling lost after radix merge")
	}

	// FuzzyMatch: CamelCase e fronteiras de palavra devem pontuar acima de letras espalhadas
	cmds := []string{
		"archive_old_logs_module",
		"OpenMatzCommandPalette",
		"random_o_m_c_p_string",
	}
	ranked := FuzzyRank("omcp", cmds, func(s string) string { return s }, 5)
	if len(ranked) < 2 || ranked[0].Item != "OpenMatzCommandPalette" {
		t.Fatalf("expected CamelCase match OpenMatzCommandPalette ranked #1, got %v", ranked)
	}
	if _, ok := FuzzyMatch("zzz", "OpenMatzCommandPalette"); ok {
		t.Fatalf("expected non-matching query to return false")
	}
}

func TestBM25SearchRelevance(t *testing.T) {
	idx := NewBM25Index(1.2, 0.75)
	idx.Upsert("doc-vault", "Cofre criptografico Argon2id AES-256-GCM com chaves locais e TOTP")
	idx.Upsert("doc-http", "Cliente HTTP mTLS com CircuitBreaker, Backoff e inspecao de headers")
	idx.Upsert("doc-term", "Terminal ConPTY com RingBuffer circular e sessoes multiplas")

	hits := idx.Search("circuitbreaker http headers", 3)
	if len(hits) == 0 || hits[0].DocID != "doc-http" {
		t.Fatalf("expected doc-http ranked first, got %v", hits)
	}
	if !idx.Remove("doc-http") || idx.DocCount() != 2 {
		t.Fatalf("expected doc removal")
	}
	if after := idx.Search("circuitbreaker", 3); len(after) != 0 {
		t.Fatalf("expected zero hits after removal")
	}
}
