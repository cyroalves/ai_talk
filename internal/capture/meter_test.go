package capture

import (
	"math"
	"testing"
)

func TestNivelParaGlyph(t *testing.T) {
	casos := []struct {
		n    float64
		want rune
	}{
		{-0.5, '▁'}, // clamp abaixo de 0
		{0, '▁'},
		{0.5, '▅'},
		{0.99, '█'},
		{1.0, '█'},
		{2.0, '█'}, // clamp acima de 1
	}
	for _, c := range casos {
		if got := nivelParaGlyph(c.n); got != c.want {
			t.Errorf("nivelParaGlyph(%v) = %q, quero %q", c.n, got, c.want)
		}
	}
}

func TestRmsParaNivel(t *testing.T) {
	if v := rmsParaNivel(0); v != 0 {
		t.Errorf("silêncio deveria dar 0, got %v", v)
	}
	if v := rmsParaNivel(200); v != 0 {
		t.Errorf("abaixo do piso deveria dar 0, got %v", v)
	}
	if v := rmsParaNivel(50000); v != 1 {
		t.Errorf("acima do teto deveria saturar em 1, got %v", v)
	}
	// Monotônico crescente entre piso e teto.
	anterior := -1.0
	for rms := 300.0; rms <= 8000; rms += 500 {
		v := rmsParaNivel(rms)
		if v < 0 || v > 1 {
			t.Fatalf("nível fora de [0,1]: rmsParaNivel(%v)=%v", rms, v)
		}
		if v < anterior {
			t.Fatalf("não-monotônico em rms=%v (%v < %v)", rms, v, anterior)
		}
		anterior = v
	}
}

func TestSparkline(t *testing.T) {
	// Menos níveis que a largura: preenche à esquerda com espaço, dado à direita.
	got := sparkline([]float64{1.0, 0.0}, 5)
	if got != "   █▁" {
		t.Errorf("padding: got %q, quero %q", got, "   █▁")
	}
	// Mais níveis que a largura: mantém só os últimos.
	got = sparkline([]float64{0, 0, 0, 1.0, 0.0}, 2)
	if got != "█▁" {
		t.Errorf("truncagem: got %q, quero %q", got, "█▁")
	}
	// Largura sempre respeitada.
	if n := len([]rune(sparkline([]float64{0.5}, 10))); n != 10 {
		t.Errorf("largura = %d, quero 10", n)
	}
	if s := sparkline(nil, 0); s != "" {
		t.Errorf("largura 0 deveria dar vazio, got %q", s)
	}
}

// Sanidade: RMS de um bloco de amostras conhecidas bate com o cálculo direto.
func TestRmsDeBloco(t *testing.T) {
	// Meia escala constante -> RMS = 16384.
	const amp = 16384.0
	var soma float64
	for i := 0; i < 400; i++ {
		soma += amp * amp
	}
	rms := math.Sqrt(soma / 400)
	if math.Abs(rms-amp) > 1 {
		t.Errorf("RMS = %v, quero ~%v", rms, amp)
	}
	if nivel := rmsParaNivel(rms); nivel != 1 {
		t.Errorf("meia escala deveria saturar o medidor, got %v", nivel)
	}
}
